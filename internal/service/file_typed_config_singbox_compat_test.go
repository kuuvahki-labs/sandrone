//go:build probe_singbox

package service_test

import (
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/service"
)

func TestServiceSingBoxWebDefaultIsAcceptedByLockedCore(t *testing.T) {
	ctx := t.Context()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "default",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: singBoxWebDefaultSpec(t, []any{"$nodes"})})
	require.NoError(t, err)

	boxContext := include.Context(ctx)
	var options option.Options
	require.NoError(t, options.UnmarshalJSONContext(boxContext, result.Content))
	require.Len(t, options.HTTPClients, 1)
	require.Equal(t, "rule-set-direct", options.HTTPClients[0].Tag)
	require.Empty(t, options.HTTPClients[0].Options().Detour)
	require.NotNil(t, options.Route)
	require.Equal(t, "rule-set-direct", options.Route.DefaultHTTPClient)
	var document map[string]any
	require.NoError(t, json.Unmarshal(result.Content, &document))
	routeRules := document["route"].(map[string]any)["rules"].([]any)
	require.Equal(t, []any{
		map[string]any{
			"type": "logical", "mode": "and", "action": "reject",
			"rules": []any{
				map[string]any{"inbound": []any{"mixed-in"}},
				map[string]any{
					"source_ip_cidr": []any{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"},
					"invert":         true,
				},
			},
		},
		map[string]any{"action": "sniff"},
		map[string]any{
			"type": "logical", "mode": "or", "action": "resolve", "server": "dns-local", "strategy": "ipv4_only",
			"rules": []any{
				map[string]any{"domain_regex": []any{"^[^.]+$"}},
				map[string]any{"domain_suffix": []any{
					"lan", "localdomain", "localhost", "local", "home.arpa", "internal", "example", "invalid", "test",
				}},
			},
		},
		map[string]any{
			"type": "logical", "mode": "or", "action": "hijack-dns",
			"rules": []any{map[string]any{"protocol": "dns"}, map[string]any{"port": float64(53)}},
		},
		map[string]any{"ip_is_private": true, "outbound": "direct"},
		map[string]any{
			"domain_suffix": []any{"push.apple.com", "akadns.net"},
			"outbound":      "direct",
		},
		map[string]any{"clash_mode": "direct", "outbound": "direct"},
		map[string]any{"clash_mode": "global", "outbound": "Proxy"},
	}, routeRules[:8])
	instance, err := box.New(box.Options{Context: boxContext, Options: options})
	require.NoError(t, err)
	require.NoError(t, instance.Close())

	require.NotNil(t, options.DNS)
	require.Equal(t, "ipv4_only", options.DNS.Strategy.String())
	dnsCNIndex := slices.IndexFunc(options.DNS.Servers, func(server option.DNSServerOptions) bool {
		return server.Tag == "dns-cn"
	})
	require.NotEqual(t, -1, dnsCNIndex)
	directIndex := slices.IndexFunc(options.Outbounds, func(outbound option.Outbound) bool {
		return outbound.Tag == "direct"
	})
	require.NotEqual(t, -1, directIndex)

	// Start only the generated DNS/direct pair so the test exercises dialer
	// initialization without downloading remote rule sets.
	startOptions := option.Options{
		DNS: new(option.DNSOptions{
			Servers: []option.DNSServerOptions{options.DNS.Servers[dnsCNIndex]},
		}),
		HTTPClients: options.HTTPClients,
		Outbounds:   []option.Outbound{options.Outbounds[directIndex]},
		Route: new(option.RouteOptions{
			DefaultHTTPClient: options.Route.DefaultHTTPClient,
		}),
	}
	instance, err = box.New(box.Options{Context: boxContext, Options: startOptions})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	require.NoError(t, instance.Close())
}

func TestServiceSingBoxWebDefaultRejectsEmptyURLTest(t *testing.T) {
	spec := singBoxWebDefaultSpec(t, []any{})
	spec.Config.Subscriptions = nil

	result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: spec})
	require.NoError(t, err)

	boxContext := include.Context(t.Context())
	var options option.Options
	require.NoError(t, options.UnmarshalJSONContext(boxContext, result.Content))
	_, err = box.New(box.Options{Context: boxContext, Options: options})
	require.ErrorContains(t, err, "missing tags")
}

func TestServiceSingBoxWebDefaultTunAutoRoutePreservesDNSAndLANReturnPath(t *testing.T) {
	ctx := t.Context()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "default",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: singBoxWebDefaultSpec(t, []any{"$nodes"})})
	require.NoError(t, err)

	boxContext := include.Context(ctx)
	var options option.Options
	require.NoError(t, options.UnmarshalJSONContext(boxContext, result.Content))

	tunIndex := slices.IndexFunc(options.Inbounds, func(inbound option.Inbound) bool {
		return inbound.Type == C.TypeTun
	})
	require.NotEqual(t, -1, tunIndex)
	tunOpts, ok := options.Inbounds[tunIndex].Options.(*option.TunInboundOptions)
	require.True(t, ok)
	require.True(t, tunOpts.AutoRoute)
	require.True(t, tunOpts.StrictRoute)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("172.19.0.1/30")}, []netip.Prefix(tunOpts.Address))

	tunSubnet := tunOpts.Address[0].Masked()
	tunIP := tunOpts.Address[0].Addr()
	tunDNS := tunIP.Next()
	require.Equal(t, netip.MustParseAddr("172.19.0.2"), tunDNS)

	var inet4Exclude, inet6Exclude []netip.Prefix
	for _, prefix := range tunOpts.RouteExcludeAddress {
		require.Equal(t, prefix.Masked(), prefix, "route_exclude_address must use canonical masked CIDRs")
		if prefix.Addr().Is4() {
			inet4Exclude = append(inet4Exclude, prefix)
		} else {
			inet6Exclude = append(inet6Exclude, prefix)
		}
	}
	require.NotEmpty(t, inet4Exclude)

	// BuildAutoRouteRanges in sing-tun subtracts route_exclude_address from 0.0.0.0/0,
	// splitting table 2022 into prefixlen > 0 routes that match Linux rule 9001
	// (lookup 2022 suppress_prefixlength 0) ahead of main table connected subnets.
	table2022 := subtractIPv4Prefixes([]netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}, inet4Exclude)
	require.NotEmpty(t, table2022)
	for _, route := range table2022 {
		require.Positive(t, route.Bits(), "non-empty exclusions split 0.0.0.0/0 into prefixlen > 0 routes")
	}

	mainRoutes := []linuxSimRoute{
		{prefix: netip.MustParsePrefix("10.37.129.0/24"), dev: "enp0s6"},
		{prefix: netip.MustParsePrefix("10.211.55.0/24"), dev: "enp0s5"},
		{prefix: netip.MustParsePrefix("0.0.0.0/0"), dev: "enp0s5"},
	}

	// TUN interface IP, TUN DNS hijack IP, FakeIP range, and public DNS/Internet must enter tun0.
	for _, tc := range []struct {
		name  string
		src   string
		dst   string
		dport uint16
	}{
		{name: "systemd-resolved query to TUN DNS", src: "0.0.0.0", dst: "172.19.0.2", dport: 53},
		{name: "TUN interface address", src: "0.0.0.0", dst: "172.19.0.1", dport: 53},
		{name: "public DNS hijack", src: "0.0.0.0", dst: "8.8.8.8", dport: 53},
		{name: "FakeIP destination", src: "0.0.0.0", dst: "198.18.0.2", dport: 443},
		{name: "public internet destination", src: "0.0.0.0", dst: "93.184.216.34", dport: 443},
	} {
		dev := simulateLinuxSingTunRoute(tunSubnet, table2022, mainRoutes, netip.MustParseAddr(tc.src), netip.MustParseAddr(tc.dst), tc.dport)
		require.Equal(t, "tun0", dev, tc.name)
	}

	// Return packets and direct LAN/Host-only/mDNS traffic must stay on physical NICs, never tun0.
	for _, tc := range []struct {
		name    string
		src     string
		dst     string
		dport   uint16
		wantDev string
	}{
		{name: "Parallels Host-only ICMP echo reply VM -> Mac", src: "10.37.129.3", dst: "10.37.129.2", dport: 0, wantDev: "enp0s6"},
		{name: "Parallels Host-only SSH SYN-ACK VM -> Mac", src: "10.37.129.3", dst: "10.37.129.2", dport: 54321, wantDev: "enp0s6"},
		{name: "Parallels Host-only outbound SSH VM -> Mac", src: "0.0.0.0", dst: "10.37.129.2", dport: 22, wantDev: "enp0s6"},
		{name: "Parallels Host-only unicast QU mDNS reply VM:5353 -> Mac:5353", src: "10.37.129.3", dst: "10.37.129.2", dport: 5353, wantDev: "enp0s6"},
		{name: "Parallels Shared NAT gateway traffic", src: "10.211.55.3", dst: "10.211.55.2", dport: 22, wantDev: "enp0s5"},
		{name: "mDNS IPv4 multicast", src: "10.37.129.3", dst: "224.0.0.251", dport: 5353, wantDev: "enp0s5"},
	} {
		dev := simulateLinuxSingTunRoute(tunSubnet, table2022, mainRoutes, netip.MustParseAddr(tc.src), netip.MustParseAddr(tc.dst), tc.dport)
		require.Equal(t, tc.wantDev, dev, tc.name)
	}

	for _, bypassed := range []string{
		"10.0.0.1", "10.37.129.2", "10.37.129.3", "10.255.255.254",
		"172.16.0.1", "172.18.255.254", "172.19.0.4", "172.19.1.1", "172.31.255.254",
		"192.168.0.1", "192.168.1.1", "192.168.255.254",
		"169.254.1.1", "17.249.0.1", "224.0.0.251",
	} {
		addr := netip.MustParseAddr(bypassed)
		require.False(t, prefixesContainAddr(table2022, addr), "table 2022 must not capture %s", bypassed)
	}

	for _, bypassed6 := range []string{"fc00::1", "fd00::1", "fe80::1", "ff02::fb", "2620:149:a44::1"} {
		addr6 := netip.MustParseAddr(bypassed6)
		require.True(t, prefixesContainAddr(inet6Exclude, addr6), "IPv6 exclusions must cover %s", bypassed6)
	}
}

func TestServiceSingBoxWebDefaultRuntimeDNSAndPrivateRouting(t *testing.T) {
	ctx := t.Context()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "default",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: singBoxWebDefaultSpec(t, []any{"$nodes"})})
	require.NoError(t, err)

	var (
		upstreamMu      sync.Mutex
		upstreamDomains []string
	)
	dnsUpstreamConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = dnsUpstreamConn.Close() })
	go serveStubDNS(dnsUpstreamConn, func(name string) {
		upstreamMu.Lock()
		upstreamDomains = append(upstreamDomains, name)
		upstreamMu.Unlock()
	}, netip.MustParseAddr("93.184.216.34"))
	snapshotUpstreamDomains := func() []string {
		upstreamMu.Lock()
		defer upstreamMu.Unlock()
		return slices.Clone(upstreamDomains)
	}
	dnsUpstreamAddr := dnsUpstreamConn.(*net.UDPConn).LocalAddr().(*net.UDPAddr)

	mixedPort := reserveLocalTCPPort(t)

	var document map[string]any
	require.NoError(t, json.Unmarshal(result.Content, &document))
	delete(document, "experimental")

	dnsObj := document["dns"].(map[string]any)
	servers := dnsObj["servers"].([]any)
	for i, raw := range servers {
		srv := raw.(map[string]any)
		if srv["tag"] == "dns-cn" || srv["tag"] == "dns-remote" {
			servers[i] = map[string]any{
				"type":        "udp",
				"tag":         srv["tag"],
				"server":      "127.0.0.1",
				"server_port": float64(dnsUpstreamAddr.Port),
			}
		}
	}

	inbounds := document["inbounds"].([]any)
	var runtimeInbounds []any
	for _, raw := range inbounds {
		inb := raw.(map[string]any)
		if inb["tag"] == "mixed-in" {
			inb["listen"] = "127.0.0.1"
			inb["listen_port"] = float64(mixedPort)
			runtimeInbounds = append(runtimeInbounds, inb)
		}
	}
	document["inbounds"] = runtimeInbounds

	routeObj := document["route"].(map[string]any)
	routeObj["auto_detect_interface"] = false
	var inlineRuleSets []any
	for _, raw := range routeObj["rule_set"].([]any) {
		rs := raw.(map[string]any)
		tag := rs["tag"].(string)
		placeholderRule := map[string]any{"domain": []any{"rule-set-placeholder.invalid"}}
		if strings.HasSuffix(tag, "-ip") {
			placeholderRule = map[string]any{"ip_cidr": []any{"198.51.100.254/32"}}
		}
		inlineRuleSets = append(inlineRuleSets, map[string]any{
			"type":  "inline",
			"tag":   tag,
			"rules": []any{placeholderRule},
		})
	}
	routeObj["rule_set"] = inlineRuleSets

	patchedContent, err := json.Marshal(document)
	require.NoError(t, err)

	boxContext := include.Context(ctx)
	var options option.Options
	require.NoError(t, options.UnmarshalJSONContext(boxContext, patchedContent))
	instance, err := box.New(box.Options{Context: boxContext, Options: options})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	t.Cleanup(func() { require.NoError(t, instance.Close()) })

	router := instance.Router()

	// 1. Port 53 and sniffed non-53 plaintext DNS packets are hijacked before ip_is_private -> direct.
	dnsQueryExample := buildDNSQueryPacket(0x1234, "example.com")
	preMatch53 := router.PreMatch(adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     N.NetworkUDP,
		Source:      M.ParseSocksaddrHostPort("10.37.129.3", 53000),
		Destination: M.ParseSocksaddrHostPort("172.19.0.2", 53),
	}, dnsQueryExample)
	require.Equal(t, adapter.PreMatchHijackDNS, preMatch53.Action)

	preMatchSniffDNS := router.PreMatch(adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     N.NetworkUDP,
		Source:      M.ParseSocksaddrHostPort("10.37.129.3", 53001),
		Destination: M.ParseSocksaddrHostPort("8.8.8.8", 5300),
	}, dnsQueryExample)
	require.Equal(t, adapter.PreMatchHijackDNS, preMatchSniffDNS.Action)

	// 2. Hijacked public domain A query receives a FakeIP from 198.18.0.0/15 without querying public DNS.
	fakeIPRange := netip.MustParsePrefix("198.18.0.0/15")
	fakeAddrs := hijackDNSQuery(t, ctx, router, "public-site.org", 2*time.Second)
	require.Len(t, fakeAddrs, 1)
	require.True(t, fakeIPRange.Contains(fakeAddrs[0]), "expected FakeIP in 198.18.0.0/15, got %s", fakeAddrs[0])
	require.NotContains(t, snapshotUpstreamDomains(), "public-site.org")

	// 3. Local & mDNS names (.local, .lan, localhost) route to dns-local before dns-fakeip:
	// localhost resolves to real loopback IP (never FakeIP), and .local/.lan never allocate FakeIP or leak upstream.
	localhostAddrs := hijackDNSQuery(t, ctx, router, "localhost", 2*time.Second)
	require.Contains(t, localhostAddrs, netip.MustParseAddr("127.0.0.1"))
	for _, addr := range localhostAddrs {
		require.False(t, fakeIPRange.Contains(addr), "localhost must not receive FakeIP: %s", addr)
	}

	for _, localDomain := range []string{"nonexistent-sandrone-mdns-check.local", "nonexistent-sandrone-lan-check.lan"} {
		addrs := hijackDNSQueryAllowTimeout(ctx, router, localDomain, 250*time.Millisecond)
		for _, addr := range addrs {
			require.False(t, fakeIPRange.Contains(addr), "%s must not receive FakeIP: %s", localDomain, addr)
		}
	}
	queriedUpstream := snapshotUpstreamDomains()
	require.NotContains(t, queriedUpstream, "localhost")
	require.NotContains(t, queriedUpstream, "nonexistent-sandrone-mdns-check.local")
	require.NotContains(t, queriedUpstream, "nonexistent-sandrone-lan-check.lan")

	// 4. Private IP flows inside sing-box router match direct ahead of clash_mode global,
	// and mixed-in rejects non-LAN sources while forwarding private/local SSH-banner TCP directly.
	preMatchPrivateICMP := router.PreMatch(adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     N.NetworkICMP,
		Source:      M.SocksaddrFrom(netip.MustParseAddr("172.19.0.1"), 0),
		Destination: M.SocksaddrFrom(netip.MustParseAddr("10.37.129.2"), 0),
	}, nil)
	require.Equal(t, adapter.PreMatchFlow, preMatchPrivateICMP.Action)
	require.NotNil(t, preMatchPrivateICMP.Outbound)
	require.Equal(t, "direct", preMatchPrivateICMP.Outbound.Tag())

	preMatchExternalMixed := router.PreMatch(adapter.InboundContext{
		Inbound:     "mixed-in",
		InboundType: C.TypeMixed,
		Network:     N.NetworkTCP,
		Source:      M.ParseSocksaddrHostPort("203.0.113.9", 40000),
		Destination: M.ParseSocksaddrHostPort("10.37.129.3", 22),
	}, nil)
	require.Equal(t, adapter.PreMatchReject, preMatchExternalMixed.Action)

	sshListener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = sshListener.Close() })
	go func() {
		conn, acceptErr := sshListener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "SSH-2.0-SandroneTest\r\n")
	}()

	banner := dialSOCKS5AndReadLine(t, net.JoinHostPort("127.0.0.1", itoaPort(mixedPort)), sshListener.Addr().(*net.TCPAddr))
	require.Equal(t, "SSH-2.0-SandroneTest", banner)
}

func singBoxWebDefaultSpec(t *testing.T, autoMembers []any) *domain.FileSpec {
	t.Helper()
	return &domain.FileSpec{
		Name: "default.json",
		Kind: domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{
  "log": { "level": "info" },
  "http_clients": [
    { "tag": "rule-set-direct" }
  ],
  "dns": {
    "servers": [
      { "type": "local", "tag": "dns-local", "neighbor_domain": [".", ".lan"] },
      { "type": "https", "tag": "dns-cn", "server": "223.5.5.5" },
      { "type": "https", "tag": "dns-remote", "server": "1.1.1.1", "detour": "Proxy" },
      {
        "type": "fakeip",
        "tag": "dns-fakeip",
        "inet4_range": "198.18.0.0/15"
      }
    ],
    "rules": [
      {
        "preferred_by": ["dns-local"],
        "action": "route",
        "server": "dns-local"
      },
      {
        "domain_regex": ["^[^.]+$"],
        "domain_suffix": [
          "lan",
          "localdomain",
          "localhost",
          "local",
          "home.arpa",
          "internal",
          "example",
          "invalid",
          "test"
        ],
        "action": "route",
        "server": "dns-local"
      },
      {
        "domain_suffix": ["push.apple.com", "akadns.net"],
        "action": "route",
        "server": "dns-local"
      },
      {
        "domain": [
          "Mijia Cloud",
          "dlg.io.mi.com",
          "localhost.ptlogin2.qq.com",
          "localhost.sec.qq.com"
        ],
        "domain_suffix": ["market.xiaomi.com", "pool.ntp.org"],
        "domain_regex": [
          "^[^.]+\\.icloud\\.com$",
          "^localhost\\.[^.]+\\.weixin\\.qq\\.com$",
          "^time\\.[^.]+\\.com$",
          "^ntp\\.[^.]+\\.com$",
          "^stun\\.[^.]+\\.[^.]+$",
          "^stun\\.[^.]+\\.[^.]+\\.[^.]+$"
        ],
        "action": "route",
        "server": "dns-remote"
      },
      { "query_type": ["A", "AAAA"], "action": "route", "server": "dns-fakeip" },
      { "rule_set": ["cn"], "action": "route", "server": "dns-cn" }
    ],
    "final": "dns-remote",
    "strategy": "ipv4_only"
  },
  "inbounds": [
    { "type": "mixed", "tag": "mixed-in", "listen": "0.0.0.0", "listen_port": 2080 },
    {
      "type": "tun",
      "tag": "tun-in",
      "address": ["172.19.0.1/30"],
      "auto_route": true,
      "strict_route": true,
      "route_exclude_address": [
        "10.0.0.0/8",
        "172.16.0.0/15", "172.18.0.0/16",
        "172.19.0.4/30", "172.19.0.8/29", "172.19.0.16/28", "172.19.0.32/27",
        "172.19.0.64/26", "172.19.0.128/25", "172.19.1.0/24", "172.19.2.0/23",
        "172.19.4.0/22", "172.19.8.0/21", "172.19.16.0/20", "172.19.32.0/19",
        "172.19.64.0/18", "172.19.128.0/17", "172.20.0.0/14", "172.24.0.0/13",
        "192.168.0.0/16", "169.254.0.0/16",
        "17.249.0.0/16", "17.252.0.0/16", "17.57.144.0/22", "17.188.128.0/18",
        "17.188.20.0/23", "fe80::/10", "fc00::/7", "2620:149:a44::/48",
        "2403:300:a42::/48", "2403:300:a51::/48", "2a01:b740:a42::/48",
        "224.0.0.251/32", "ff02::fb/128"
      ]
    }
  ],
  "outbounds": [],
  "route": {
    "auto_detect_interface": true,
    "default_domain_resolver": "dns-cn",
    "default_http_client": "rule-set-direct",
    "rule_set": [],
    "rules": [
      {
        "type": "logical",
        "mode": "and",
        "rules": [
          { "inbound": ["mixed-in"] },
          {
            "source_ip_cidr": ["127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"],
            "invert": true
          }
        ],
        "action": "reject"
      },
      { "action": "sniff" },
      {
        "type": "logical",
        "mode": "or",
        "rules": [
          { "domain_regex": ["^[^.]+$"] },
          {
            "domain_suffix": [
              "lan",
              "localdomain",
              "localhost",
              "local",
              "home.arpa",
              "internal",
              "example",
              "invalid",
              "test"
            ]
          }
        ],
        "action": "resolve",
        "server": "dns-local",
        "strategy": "ipv4_only"
      },
      {
        "type": "logical",
        "mode": "or",
        "rules": [{ "protocol": "dns" }, { "port": 53 }],
        "action": "hijack-dns"
      },
      { "ip_is_private": true, "outbound": "direct" },
      {
        "domain_suffix": ["push.apple.com", "akadns.net"],
        "outbound": "direct"
      },
      { "clash_mode": "direct", "outbound": "direct" },
      { "clash_mode": "global", "outbound": "Proxy" }
    ]
  },
  "experimental": { "cache_file": { "enabled": true, "store_fakeip": true } }
}`},
		Config: &domain.FileConfig{
			Subscriptions: []string{"default"},
			Settings: completeTypedSettings(t, map[string]any{
				"groups": []map[string]any{
					{"type": "selector", "tag": "Proxy", "outbounds": []any{"Auto", "$nodes", "direct", "block"}},
					{
						"type": "urltest", "tag": "Auto", "outbounds": autoMembers,
						"url": "https://cp.cloudflare.com", "interval": "5m", "tolerance": 50,
					},
					{"type": "selector", "tag": "Ad Block", "outbounds": []any{"block", "direct", "Proxy"}},
					{"type": "selector", "tag": "Private", "outbounds": []any{"direct", "Proxy", "Auto", "block"}},
					{"type": "selector", "tag": "China", "outbounds": []any{"direct", "Proxy", "Auto", "block"}},
					{"type": "selector", "tag": "Global", "outbounds": []any{"Proxy", "Auto", "direct", "block"}},
					{"type": "selector", "tag": "Final", "outbounds": []any{"Proxy", "Auto", "direct", "block"}},
				},
				"rule_sets": []map[string]any{
					singBoxRemoteRuleSet("category-ads-all", "geosite", "category-ads-all"),
					singBoxRemoteRuleSet("private", "geosite", "private"),
					singBoxRemoteRuleSet("private-ip", "geoip", "private"),
					singBoxRemoteRuleSet("category-doh", "geosite", "category-doh"),
					singBoxRemoteRuleSet("cn", "geosite", "cn"),
					singBoxRemoteRuleSet("cn-ip", "geoip", "cn"),
					singBoxRemoteRuleSet("geolocation-!cn", "geosite", "geolocation-!cn"),
				},
				"rules": []map[string]any{
					{"port": 853, "outbound": "Proxy"},
					{"rule_set": []any{"category-ads-all"}, "outbound": "Ad Block"},
					{"rule_set": []any{"private"}, "outbound": "Private"},
					{"rule_set": []any{"category-doh"}, "outbound": "Proxy"},
					{"rule_set": []any{"cn"}, "outbound": "China"},
					{"rule_set": []any{"geolocation-!cn"}, "outbound": "Global"},
					{"action": "resolve"},
					{"rule_set": []any{"private-ip"}, "outbound": "Private"},
					{"rule_set": []any{"cn-ip"}, "outbound": "China"},
					{"outbound": "Final"},
				},
			}),
		},
		Processors: []domain.ProcessorSpec{
			singBoxOutboundAdapterProcessor(t, map[string]any{"default_outbound": "Proxy"}),
		},
	}
}

func singBoxRemoteRuleSet(tag, directory, file string) map[string]any {
	return map[string]any{
		"type":            "remote",
		"tag":             tag,
		"format":          "binary",
		"update_interval": "1d",
		"url":             "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/sing/geo/" + directory + "/" + file + ".srs",
	}
}

type linuxSimRoute struct {
	prefix netip.Prefix
	dev    string
}

// simulateLinuxSingTunRoute models sing-tun tun_linux.go policy routing rules (9000..9003, 32766)
// for a locally originated or kernel reply packet (iif == "lo") without SO_BINDTODEVICE.
func simulateLinuxSingTunRoute(
	tunSubnet netip.Prefix,
	table2022 []netip.Prefix,
	mainTable []linuxSimRoute,
	src, dst netip.Addr,
	dport uint16,
) string {
	// Priority 9000: to <tunSubnet> lookup 2022
	if tunSubnet.Contains(dst) {
		if _, ok := longestPrefixMatch2022(table2022, dst, -1); ok {
			return "tun0"
		}
	}
	// Priority 9001: from all lookup 2022 suppress_prefixlength 0
	if _, ok := longestPrefixMatch2022(table2022, dst, 0); ok {
		return "tun0"
	}
	// Priority 9002: not dport 53 lookup main suppress_prefixlength 0
	if dport != 53 {
		if dev, ok := longestPrefixMatchMain(mainTable, dst, 0); ok {
			return dev
		}
	}
	// Priority 9003: from 0.0.0.0/32 iif lo lookup 2022; from <tunSubnet> iif lo lookup 2022
	if src.IsUnspecified() || tunSubnet.Contains(src) {
		if _, ok := longestPrefixMatch2022(table2022, dst, -1); ok {
			return "tun0"
		}
	}
	// Priority 32766: from all lookup main
	if dev, ok := longestPrefixMatchMain(mainTable, dst, -1); ok {
		return dev
	}
	return ""
}

func longestPrefixMatch2022(routes []netip.Prefix, dst netip.Addr, suppressPrefixlen int) (netip.Prefix, bool) {
	bestBits := -1
	var best netip.Prefix
	for _, route := range routes {
		if route.Bits() <= suppressPrefixlen || !route.Contains(dst) {
			continue
		}
		if route.Bits() > bestBits {
			bestBits = route.Bits()
			best = route
		}
	}
	return best, bestBits >= 0
}

func longestPrefixMatchMain(routes []linuxSimRoute, dst netip.Addr, suppressPrefixlen int) (string, bool) {
	bestBits := -1
	var bestDev string
	for _, route := range routes {
		if route.prefix.Bits() <= suppressPrefixlen || !route.prefix.Contains(dst) {
			continue
		}
		if route.prefix.Bits() > bestBits {
			bestBits = route.prefix.Bits()
			bestDev = route.dev
		}
	}
	return bestDev, bestBits >= 0
}

func prefixesContainAddr(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func subtractIPv4Prefixes(base, excluded []netip.Prefix) []netip.Prefix {
	current := slices.Clone(base)
	for _, ex := range excluded {
		var next []netip.Prefix
		for _, p := range current {
			next = append(next, subtractSingleIPv4Prefix(p, ex)...)
		}
		current = next
	}
	return current
}

func subtractSingleIPv4Prefix(p, ex netip.Prefix) []netip.Prefix {
	p = p.Masked()
	ex = ex.Masked()
	if !p.Overlaps(ex) {
		return []netip.Prefix{p}
	}
	if ex.Bits() <= p.Bits() && ex.Contains(p.Addr()) {
		return nil
	}
	left, right := splitIPv4Prefix(p)
	return append(subtractSingleIPv4Prefix(left, ex), subtractSingleIPv4Prefix(right, ex)...)
}

func splitIPv4Prefix(p netip.Prefix) (netip.Prefix, netip.Prefix) {
	bits := p.Bits() + 1
	raw := binary.BigEndian.Uint32(p.Addr().AsSlice())
	half := uint32(1) << (32 - bits)
	var bLeft, bRight [4]byte
	binary.BigEndian.PutUint32(bLeft[:], raw)
	binary.BigEndian.PutUint32(bRight[:], raw|half)
	return netip.PrefixFrom(netip.AddrFrom4(bLeft), bits), netip.PrefixFrom(netip.AddrFrom4(bRight), bits)
}

type capturePacketWriter struct {
	ch chan []byte
}

func (w *capturePacketWriter) WritePacket(buffer *buf.Buffer, _ M.Socksaddr) error {
	defer buffer.Release()
	cp := slices.Clone(buffer.Bytes())
	select {
	case w.ch <- cp:
	default:
	}
	return nil
}

func hijackDNSQuery(t *testing.T, ctx context.Context, router adapter.Router, domainName string, timeout time.Duration) []netip.Addr {
	t.Helper()
	writer := &capturePacketWriter{ch: make(chan []byte, 1)}
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	router.HijackDNSPacket(queryCtx, buildDNSQueryPacket(0x4242, domainName), writer, adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     N.NetworkUDP,
		Protocol:    C.ProtocolDNS,
		Source:      M.ParseSocksaddrHostPort("10.37.129.3", 53100),
		Destination: M.ParseSocksaddrHostPort("172.19.0.2", 53),
	})
	select {
	case resp := <-writer.ch:
		return parseDNSAnswerIPv4s(t, resp)
	case <-queryCtx.Done():
		require.FailNow(t, "timed out waiting for hijacked DNS response", "domain=%s", domainName)
		return nil
	}
}

func hijackDNSQueryAllowTimeout(ctx context.Context, router adapter.Router, domainName string, timeout time.Duration) []netip.Addr {
	writer := &capturePacketWriter{ch: make(chan []byte, 1)}
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	router.HijackDNSPacket(queryCtx, buildDNSQueryPacket(0x4343, domainName), writer, adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     N.NetworkUDP,
		Protocol:    C.ProtocolDNS,
		Source:      M.ParseSocksaddrHostPort("10.37.129.3", 53101),
		Destination: M.ParseSocksaddrHostPort("172.19.0.2", 53),
	})
	select {
	case resp := <-writer.ch:
		return parseDNSAnswerIPv4sNoFail(resp)
	case <-queryCtx.Done():
		return nil
	}
}

func buildDNSQueryPacket(id uint16, domainName string) []byte {
	var pkt []byte
	var hdr [12]byte
	binary.BigEndian.PutUint16(hdr[0:2], id)
	binary.BigEndian.PutUint16(hdr[2:4], 0x0100) // RD=1
	binary.BigEndian.PutUint16(hdr[4:6], 1)      // QDCOUNT=1
	pkt = append(pkt, hdr[:]...)
	for label := range strings.SplitSeq(strings.TrimSuffix(domainName, "."), ".") {
		pkt = append(pkt, byte(len(label)))
		pkt = append(pkt, label...)
	}
	pkt = append(pkt, 0x00)
	pkt = append(pkt, 0x00, 0x01, 0x00, 0x01) // QTYPE=A, QCLASS=IN
	return pkt
}

func parseDNSAnswerIPv4s(t *testing.T, msg []byte) []netip.Addr {
	t.Helper()
	require.GreaterOrEqual(t, len(msg), 12)
	return parseDNSAnswerIPv4sNoFail(msg)
}

func parseDNSAnswerIPv4sNoFail(msg []byte) []netip.Addr {
	if len(msg) < 12 {
		return nil
	}
	qdCount := int(binary.BigEndian.Uint16(msg[4:6]))
	anCount := int(binary.BigEndian.Uint16(msg[6:8]))
	off := 12
	for range qdCount {
		off = skipDNSName(msg, off)
		if off < 0 || off+4 > len(msg) {
			return nil
		}
		off += 4
	}
	var addrs []netip.Addr
	for range anCount {
		off = skipDNSName(msg, off)
		if off < 0 || off+10 > len(msg) {
			return addrs
		}
		rrType := binary.BigEndian.Uint16(msg[off : off+2])
		rdLen := int(binary.BigEndian.Uint16(msg[off+8 : off+10]))
		off += 10
		if off+rdLen > len(msg) {
			return addrs
		}
		if rrType == 1 && rdLen == 4 {
			addrs = append(addrs, netip.AddrFrom4([4]byte(msg[off:off+4])))
		}
		off += rdLen
	}
	return addrs
}

func skipDNSName(msg []byte, off int) int {
	for off < len(msg) {
		l := int(msg[off])
		if l == 0 {
			return off + 1
		}
		if l&0xC0 == 0xC0 {
			if off+2 > len(msg) {
				return -1
			}
			return off + 2
		}
		off += 1 + l
	}
	return -1
}

func serveStubDNS(conn net.PacketConn, onQuery func(string), answer netip.Addr) {
	buf := make([]byte, 512)
	for {
		n, peer, err := conn.ReadFrom(buf)
		if err != nil {
			return
		}
		if n < 12 {
			continue
		}
		req := slices.Clone(buf[:n])
		qName, qEnd := readDNSName(req, 12)
		if qEnd < 0 || qEnd+4 > len(req) {
			continue
		}
		if onQuery != nil {
			onQuery(strings.TrimSuffix(strings.ToLower(qName), "."))
		}
		qEnd += 4
		resp := make([]byte, 0, qEnd+16)
		resp = append(resp, req[:qEnd]...)
		binary.BigEndian.PutUint16(resp[2:4], 0x8180)
		binary.BigEndian.PutUint16(resp[6:8], 1)
		binary.BigEndian.PutUint16(resp[8:10], 0)
		binary.BigEndian.PutUint16(resp[10:12], 0)
		resp = append(resp, 0xC0, 0x0C)             // pointer to question name
		resp = append(resp, 0x00, 0x01, 0x00, 0x01) // TYPE=A, CLASS=IN
		resp = append(resp, 0x00, 0x00, 0x00, 0x3C) // TTL=60
		resp = append(resp, 0x00, 0x04)             // RDLENGTH=4
		raw4 := answer.As4()
		resp = append(resp, raw4[:]...)
		_, _ = conn.WriteTo(resp, peer)
	}
}

func readDNSName(msg []byte, off int) (string, int) {
	var labels []string
	for off < len(msg) {
		l := int(msg[off])
		if l == 0 {
			return strings.Join(labels, "."), off + 1
		}
		if l&0xC0 == 0xC0 {
			if off+2 > len(msg) {
				return "", -1
			}
			return strings.Join(labels, "."), off + 2
		}
		if off+1+l > len(msg) {
			return "", -1
		}
		labels = append(labels, string(msg[off+1:off+1+l]))
		off += 1 + l
	}
	return "", -1
}

func reserveLocalTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

func itoaPort(port int) string {
	return netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), uint16(port)).String()[len("127.0.0.1:"):]
}

func dialSOCKS5AndReadLine(t *testing.T, proxyAddr string, target *net.TCPAddr) string {
	t.Helper()
	conn, err := net.DialTimeout("tcp", proxyAddr, 2*time.Second)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(2*time.Second)))

	_, err = conn.Write([]byte{0x05, 0x01, 0x00})
	require.NoError(t, err)
	var greet [2]byte
	_, err = io.ReadFull(conn, greet[:])
	require.NoError(t, err)
	require.Equal(t, [2]byte{0x05, 0x00}, greet)

	ip4 := target.IP.To4()
	req := []byte{0x05, 0x01, 0x00, 0x01, ip4[0], ip4[1], ip4[2], ip4[3], byte(target.Port >> 8), byte(target.Port)}
	_, err = conn.Write(req)
	require.NoError(t, err)

	var replyHdr [4]byte
	_, err = io.ReadFull(conn, replyHdr[:])
	require.NoError(t, err)
	require.Equal(t, byte(0x00), replyHdr[1], "SOCKS5 connect should succeed")
	switch replyHdr[3] {
	case 0x01:
		var discard [6]byte
		_, err = io.ReadFull(conn, discard[:])
	case 0x04:
		var discard [18]byte
		_, err = io.ReadFull(conn, discard[:])
	}
	require.NoError(t, err)

	var line []byte
	var one [1]byte
	for {
		_, err = io.ReadFull(conn, one[:])
		require.NoError(t, err)
		if one[0] == '\n' {
			break
		}
		line = append(line, one[0])
	}
	return strings.TrimRight(string(line), "\r")
}
