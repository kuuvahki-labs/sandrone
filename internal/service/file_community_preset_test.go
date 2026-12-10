package service_test

import (
	"context"
	"encoding/json/v2"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/inidoc"
	"github.com/kuuvahki-labs/sandrone/internal/service"
)

func TestServiceCommunityPresetMihomoOrderedScenariosUseExactRawAsset(t *testing.T) {
	script := communityPresetRawScript(t, "insert-mihomo-rules.js")
	spec := domain.FileSpec{
		Name:   "mihomo-scenarios.yaml",
		Kind:   domain.FileKindMihomo,
		Source: domain.FileSource{Type: "inline", Content: "{}\n"},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rules": []string{
				"RULE-SET,private,DIRECT",
				"MATCH,Proxy",
			},
		})},
		Processors: []domain.ProcessorSpec{
			orderedRuleProcessor(t, script, "quic-fallback", "QUIC Fallback", `[
				"AND,((NETWORK,UDP),(DST-PORT,443)),REJECT"
			]`),
		},
	}

	result, err := service.New().GetFile(context.Background(), domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	doc := decodeMihomoCommunityPresetResult(t, result.Content)
	require.Equal(t, []any{
		"AND,((NETWORK,UDP),(DST-PORT,443)),REJECT",
		"RULE-SET,private,DIRECT",
		"MATCH,Proxy",
	}, doc["rules"])
	require.NotEqual(t, "off", doc["find-process-mode"])
	require.False(t, hasCaseInsensitiveKeyFragment(doc, "keepalive"))
}

func TestServiceExampleScriptTailscaleNativeMihomoGeneratesFullFile(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "native-node",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:example-password@example.com:8388#Native-Node",
	}))
	script := exampleScriptRaw(t, "tailscale-native.js")
	spec := domain.FileSpec{
		Name: "mihomo-tailscale-native-example.yaml",
		Kind: domain.FileKindMihomo,
		Source: domain.FileSource{Type: "inline", Content: `dns:
  fake-ip-filter:
    - base.example
    - +.ts.net
    - +.ts.net
  nameserver-policy:
    existing.example: system
tun:
  route-exclude-address:
    - 192.0.2.0/24
    - 100.64.0.0/10
    - fd7a:115c:a1e0::/48
    - 100.64.0.0/10
`},
		Config: &domain.FileConfig{
			Subscriptions: []string{"native-node"},
			Settings: completeTypedSettings(t, map[string]any{
				"rules": []string{
					"DOMAIN,user.example,DIRECT",
					"RULE-SET,private,DIRECT",
					"MATCH,LockedFinal",
				},
			}),
		},
		Processors: []domain.ProcessorSpec{
			tailscaleNativeExampleProcessor(t, script, "tskey-auth-test"),
			tailscaleNativeExampleProcessor(t, script, "tskey-auth-test"),
		},
	}

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	doc := decodeMihomoCommunityPresetResult(t, result.Content)
	proxies := requireAnySlice(t, doc["proxies"])
	require.Len(t, proxies, 2)
	require.Equal(t, "Native-Node", requireStringMap(t, proxies[0])["name"])
	require.Equal(t, map[string]any{
		"name":          "TAILSCALE",
		"type":          "tailscale",
		"auth-key":      "tskey-auth-test",
		"ephemeral":     false,
		"udp":           true,
		"accept-routes": false,
	}, requireStringMap(t, proxies[1]))
	require.Equal(t, []any{
		"DOMAIN,user.example,DIRECT",
		"DOMAIN-SUFFIX,ts.net,TAILSCALE",
		"IP-CIDR,100.64.0.0/10,TAILSCALE,no-resolve",
		"IP-CIDR6,fd7a:115c:a1e0::/48,TAILSCALE,no-resolve",
		"RULE-SET,private,DIRECT",
		"MATCH,LockedFinal",
	}, doc["rules"])
	dns := requireStringMap(t, doc["dns"])
	require.Equal(t, []any{"base.example", "+.ts.net"}, dns["fake-ip-filter"])
	require.Equal(t, map[string]any{
		"existing.example": "system",
		"+.ts.net":         "100.100.100.100",
	}, dns["nameserver-policy"])
	tun := requireStringMap(t, doc["tun"])
	require.Equal(t, []any{"192.0.2.0/24"}, tun["route-exclude-address"])
	require.NotContains(t, strings.ToLower(string(result.Content)), "exit-node")
}

func TestServiceCommunityPresetMihomoTailscaleExternalGeneratesDistinctFullFile(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "external-node",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:example-password@example.com:8388#External-Node",
	}))
	spec := domain.FileSpec{
		Name: "mihomo-tailscale-external.yaml",
		Kind: domain.FileKindMihomo,
		Source: domain.FileSource{Type: "inline", Content: `dns:
  fake-ip-filter:
    - base.example
tun:
  route-exclude-address:
    - 192.0.2.0/24
`},
		Config: &domain.FileConfig{
			Subscriptions: []string{"external-node"},
			Settings: completeTypedSettings(t, map[string]any{
				"rules": []string{
					"DOMAIN,user.example,DIRECT",
					"RULE-SET,private,DIRECT",
					"MATCH,LockedFinal",
				},
			}),
		},
		Processors: []domain.ProcessorSpec{mihomoMergeProcessor(t, "Tailscale 共存", `# sandrone:mihomo-preset=tailscale
dns:
  fake-ip-filter+:
    - "+.ts.net"
    - "+.tailscale.com"
  nameserver-policy:
    "<+.ts.net>": 100.100.100.100
tun:
  route-exclude-address+:
    - 100.64.0.0/10
    - fd7a:115c:a1e0::/48
+rules:
  - "DOMAIN-SUFFIX,tailscale.com,DIRECT"
  - "IP-CIDR,100.64.0.0/10,DIRECT,no-resolve"
  - "IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve"`)},
	}

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	doc := decodeMihomoCommunityPresetResult(t, result.Content)
	proxies := requireAnySlice(t, doc["proxies"])
	require.Len(t, proxies, 1)
	require.Equal(t, "External-Node", requireStringMap(t, proxies[0])["name"])
	require.NotEqual(t, "tailscale", requireStringMap(t, proxies[0])["type"])
	require.Equal(t, []any{
		"DOMAIN-SUFFIX,tailscale.com,DIRECT",
		"IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
		"IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve",
		"DOMAIN,user.example,DIRECT",
		"RULE-SET,private,DIRECT",
		"MATCH,LockedFinal",
	}, doc["rules"])
	dns := requireStringMap(t, doc["dns"])
	require.Equal(t, []any{"base.example", "+.ts.net", "+.tailscale.com"}, dns["fake-ip-filter"])
	require.Equal(t, "100.100.100.100", requireStringMap(t, dns["nameserver-policy"])["+.ts.net"])
	tun := requireStringMap(t, doc["tun"])
	require.Equal(t, []any{"192.0.2.0/24", "100.64.0.0/10", "fd7a:115c:a1e0::/48"}, tun["route-exclude-address"])
	assertNoTailscaleSecretsOrExitNode(t, doc, result.Content)
}

func TestServiceExampleScriptTailscaleNativeMihomoRejectsIncompatibleNamedProxy(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "incompatible-node",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:example-password@example.com:8388#TAILSCALE",
	}))
	spec := domain.FileSpec{
		Name:   "mihomo-tailscale-incompatible.yaml",
		Kind:   domain.FileKindMihomo,
		Source: domain.FileSource{Type: "inline", Content: "dns: {}\ntun: {}\n"},
		Config: &domain.FileConfig{
			Subscriptions: []string{"incompatible-node"},
			Settings: completeTypedSettings(t, map[string]any{
				"rules": []string{"MATCH,LockedFinal"},
			}),
		},
		Processors: []domain.ProcessorSpec{
			tailscaleNativeExampleProcessor(t, exampleScriptRaw(t, "tailscale-native.js")),
		},
	}

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &spec})

	require.Nil(t, result)
	require.Error(t, err)
	require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
	require.Contains(t, err.Error(), "tailscale-native.js Mihomo found incompatible proxy named TAILSCALE")
}

func TestServiceExampleScriptTailscaleNativeMihomoRejectsCoexistenceRules(t *testing.T) {
	spec := domain.FileSpec{
		Name:   "mihomo-tailscale-conflict.yaml",
		Kind:   domain.FileKindMihomo,
		Source: domain.FileSource{Type: "inline", Content: "dns: {}\ntun: {}\n"},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rules": []string{
				"IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
				"MATCH,LockedFinal",
			},
		})},
		Processors: []domain.ProcessorSpec{
			tailscaleNativeExampleProcessor(t, exampleScriptRaw(t, "tailscale-native.js")),
		},
	}

	result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})

	require.Nil(t, result)
	require.Error(t, err)
	require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
	require.Contains(t, err.Error(), "requires removing the Tailscale coexistence processor first")
}

func TestServiceCommunityPresetSingBoxOrderedScenariosUseExactRawAsset(t *testing.T) {
	script := communityPresetRawScript(t, "insert-sing-box-rules.js")
	spec := domain.FileSpec{
		Name: "sing-box-ordered-scenarios.json",
		Kind: domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{
			"route": {
				"final": "LockedRouteFinal",
				"rules": []
			}
		}`},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rules": []map[string]any{
				{"domain_suffix": []string{"user.example"}, "outbound": "direct"},
				{"rule_set": []string{"private"}, "outbound": "direct"},
				{"outbound": "LockedFinal"},
			},
		})},
		Processors: []domain.ProcessorSpec{
			orderedRuleProcessor(t, script, "quic-fallback", "QUIC Fallback", `[{"protocol":"quic","action":"reject"}]`),
		},
	}

	result, err := service.New().GetFile(context.Background(), domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	doc := decodeSingBoxCommunityPresetResult(t, result.Content)
	route := requireStringMap(t, doc["route"])
	require.Equal(t, "LockedRouteFinal", route["final"])
	require.Equal(t, []any{
		map[string]any{"domain_suffix": []any{"user.example"}, "outbound": "direct"},
		map[string]any{"protocol": "quic", "action": "reject"},
		map[string]any{"rule_set": []any{"private"}, "outbound": "direct"},
		map[string]any{"outbound": "LockedFinal"},
	}, route["rules"])
}

func TestServiceExampleScriptTailscaleNativeSingBoxGeneratesFullFile(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "sing-box-native-node",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:example-password@example.com:8388#Native-Node",
	}))
	script := exampleScriptRaw(t, "tailscale-native.js")
	processor := tailscaleNativeExampleProcessor(t, script, "tskey-auth-test")
	spec := domain.FileSpec{
		Name: "sing-box-tailscale-native-example.json",
		Kind: domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{
			"dns": {
				"servers": [{"type":"local","tag":"dns-local"}],
				"rules": [{"domain_suffix":["user-dns.example"],"server":"dns-local"}],
				"final": "LockedDNSFinal"
			},
			"inbounds": [{
				"type":"tun",
				"tag":"tun-in",
				"address":["172.19.0.1/30","fdfe:dcba:9876::1/126"],
				"route_exclude_address":["192.0.2.0/24","100.64.0.0/10","fd7a:115c:a1e0::/48","100.64.0.0/10"]
			}],
			"outbounds": [],
			"endpoints": [],
			"route": {"final":"LockedRouteFinal","rule_set":[],"rules":[]}
		}`},
		Config: &domain.FileConfig{
			Subscriptions: []string{"sing-box-native-node"},
			Settings: completeTypedSettings(t, map[string]any{
				"rules": []map[string]any{
					{"domain_suffix": []string{"user.example"}, "outbound": "direct"},
					{"rule_set": []string{"private"}, "outbound": "direct"},
					{"outbound": "LockedFinal"},
				},
			}),
		},
		Processors: []domain.ProcessorSpec{processor, processor},
	}

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	doc := decodeSingBoxCommunityPresetResult(t, result.Content)
	outbounds := requireAnySlice(t, doc["outbounds"])
	node := requireStringMapWithField(t, outbounds, "tag", "Native-Node")
	require.Equal(t, "shadowsocks", node["type"])
	require.Equal(t, []any{
		map[string]any{
			"type":          "tailscale",
			"tag":           "ts-ep",
			"auth_key":      "tskey-auth-test",
			"ephemeral":     false,
			"accept_routes": false,
		},
	}, doc["endpoints"])
	dns := requireStringMap(t, doc["dns"])
	require.Equal(t, "LockedDNSFinal", dns["final"])
	require.Equal(t, []any{
		map[string]any{"type": "local", "tag": "dns-local"},
		map[string]any{
			"type":                     "tailscale",
			"tag":                      "ts-dns",
			"endpoint":                 "ts-ep",
			"accept_default_resolvers": false,
			"accept_search_domain":     true,
		},
	}, dns["servers"])
	require.Equal(t, []any{
		map[string]any{"domain_suffix": []any{"user-dns.example"}, "server": "dns-local"},
		map[string]any{"preferred_by": "ts-dns", "action": "route", "server": "ts-dns"},
	}, dns["rules"])
	inbounds := requireAnySlice(t, doc["inbounds"])
	require.Equal(t, []any{"192.0.2.0/24"}, requireStringMap(t, inbounds[0])["route_exclude_address"])
	require.NotContains(t, requireStringMap(t, inbounds[0]), "route_address")
	route := requireStringMap(t, doc["route"])
	require.Equal(t, "LockedRouteFinal", route["final"])
	require.Equal(t, []any{
		map[string]any{"domain_suffix": []any{"user.example"}, "outbound": "direct"},
		map[string]any{
			"preferred_by": []any{"ts-ep"},
			"action":       "route",
			"outbound":     "ts-ep",
		},
		map[string]any{"rule_set": []any{"private"}, "outbound": "direct"},
		map[string]any{"outbound": "LockedFinal"},
	}, route["rules"])
	require.NotContains(t, strings.ToLower(string(result.Content)), "exit_node")
}

func TestServiceExampleScriptTailscaleNativeSingBoxShortNamesAndDNSUpgrade(t *testing.T) {
	script := exampleScriptRaw(t, "tailscale-native.js")
	for _, tc := range []struct {
		name         string
		acceptSearch any
		subnets      []string
	}{
		{name: "legacy DNS"},
		{name: "legacy DNS with subnet", subnets: []string{"192.0.2.0/24"}},
		{name: "disabled search", acceptSearch: false},
		{name: "enabled search", acceptSearch: true},
		{name: "invalid search type", acceptSearch: "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nativeDNS := map[string]any{
				"type": "tailscale", "tag": "ts-dns", "endpoint": "ts-ep", "accept_default_resolvers": false,
			}
			if tc.acceptSearch != nil {
				nativeDNS["accept_search_domain"] = tc.acceptSearch
			}
			processor := tailscaleNativeExampleProcessor(t, script)
			processor.Params = setParam(processor.Params, "args", params(t, map[string]any{
				"args": map[string]any{"tailscale": "1", "subnets": tc.subnets},
			}).Values()["args"])
			spec := domain.FileSpec{
				Name: "native-shortnames.json",
				Kind: domain.FileKindSingBox,
				Source: domain.FileSource{Type: "inline", Content: string(raw(t, map[string]any{
					"inbounds": []any{map[string]any{"type": "tun", "tag": "tun-in"}},
					"dns": map[string]any{
						"servers": []any{
							map[string]any{"type": "local", "tag": "custom-hosts"},
							map[string]any{"type": "local", "tag": "dns-local"},
							map[string]any{"type": "fakeip", "tag": "dns-fakeip", "inet4_range": "198.18.0.0/15"},
							nativeDNS,
						},
						"rules": []any{
							map[string]any{"domain": []string{"known.example"}, "action": "route", "server": "custom-hosts"},
							map[string]any{"preferred_by": []string{"dns-local"}, "action": "route", "server": "dns-local"},
							map[string]any{"domain_regex": []string{"^[^.]+$"}, "action": "route", "server": "dns-local"},
							map[string]any{"query_type": []string{"A"}, "action": "route", "server": "dns-fakeip"},
						},
					},
					"route": map[string]any{"rules": []any{
						map[string]any{"inbound": []string{"mixed-in"}, "source_ip_cidr": []string{"203.0.113.0/24"}, "action": "reject"},
						map[string]any{"action": "sniff"},
						map[string]any{"domain_regex": []string{"^[^.]+$"}, "action": "resolve", "server": "dns-local"},
						map[string]any{"protocol": "dns", "action": "hijack-dns"},
					}},
				}))},
				Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
					"rules": []map[string]any{{"rule_set": []string{"private"}, "outbound": "direct"}},
				})},
				Processors: []domain.ProcessorSpec{processor},
			}
			svc := service.New(service.WithFS(afero.NewMemMapFs()))
			result, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			if tc.name == "invalid search type" {
				require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
				require.Contains(t, err.Error(), "incompatible DNS server tag ts-dns")
				return
			}
			require.NoError(t, err)
			spec.Processors = append(spec.Processors, processor)
			repeated, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.NoError(t, err)
			require.JSONEq(t, string(result.Content), string(repeated.Content))

			doc := decodeSingBoxCommunityPresetResult(t, result.Content)
			dns := requireStringMap(t, doc["dns"])
			servers := requireAnySlice(t, dns["servers"])
			require.Equal(t, true, requireStringMapWithField(t, servers, "tag", "ts-dns")["accept_search_domain"])
			require.Len(t, servers, 4, "legacy ts-dns must be replaced, not retained alongside its upgrade")
			dnsRules := requireAnySlice(t, dns["rules"])
			require.Equal(t, "custom-hosts", requireStringMap(t, dnsRules[0])["server"])
			require.Equal(t, []any{"dns-local"}, requireStringMap(t, dnsRules[1])["preferred_by"])
			require.Equal(t, "ts-dns", requireStringMap(t, dnsRules[2])["server"], "Tailnet short names must precede the local single-label and FakeIP catch-alls")
			require.Equal(t, []any{"^[^.]+$"}, requireStringMap(t, dnsRules[3])["domain_regex"])

			rules := requireAnySlice(t, requireStringMap(t, doc["route"])["rules"])
			require.Equal(t, "reject", requireStringMap(t, rules[0])["action"], "retain inbound access control")
			require.Equal(t, "sniff", requireStringMap(t, rules[1])["action"])
			require.Equal(t, "ts-ep", requireStringMap(t, rules[2])["outbound"], "mixed-in Tailnet short names must route before local resolve")
			require.Equal(t, "resolve", requireStringMap(t, rules[3])["action"])
			if len(tc.subnets) > 0 {
				require.Equal(t, []any{"192.0.2.0/24"}, requireStringMap(t, rules[4])["ip_cidr"])
				require.Equal(t, "hijack-dns", requireStringMap(t, rules[5])["action"])
			} else {
				require.Equal(t, "hijack-dns", requireStringMap(t, rules[4])["action"])
			}
		})
	}
}

func TestServiceExampleScriptTailscaleNativeSingBoxRejectsCoexistenceRules(t *testing.T) {
	spec := domain.FileSpec{
		Name:   "sing-box-tailscale-conflict.json",
		Kind:   domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{"dns":{},"inbounds":[{"type":"tun","tag":"tun-in"}],"route":{"rules":[]}}`},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rules": []map[string]any{
				{"ip_cidr": []string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"}, "outbound": "direct"},
				{"outbound": "LockedFinal"},
			},
		})},
		Processors: []domain.ProcessorSpec{
			tailscaleNativeExampleProcessor(t, exampleScriptRaw(t, "tailscale-native.js")),
		},
	}

	result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})

	require.Nil(t, result)
	require.Error(t, err)
	require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
	require.Contains(t, err.Error(), "sing-box requires removing the Tailscale coexistence processor first")
}

func TestServiceExampleScriptTailscaleNativeSingBoxSubnets(t *testing.T) {
	script := exampleScriptRaw(t, "tailscale-native.js")
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	render := func(t *testing.T, subnets any, repeat bool, included ...string) (*domain.FileResult, error) {
		t.Helper()
		processor := tailscaleNativeExampleProcessor(t, script)
		processor.Params = setParam(processor.Params, "args", params(t, map[string]any{"args": map[string]any{"tailscale": "1", "subnets": subnets}}).Values()["args"])
		tun := map[string]any{
			"type": "tun", "tag": "tun-in", "auto_route": true,
			"route_exclude_address": []string{"192.168.0.0/16", "fd00::/8"},
		}
		if len(included) > 0 {
			tun["route_address"] = included
		}
		spec := domain.FileSpec{
			Name: "subnets.json",
			Kind: domain.FileKindSingBox,
			Source: domain.FileSource{Type: "inline", Content: string(raw(t, map[string]any{
				"inbounds": []any{tun},
				"route": map[string]any{"rules": []map[string]any{
					{"clash_mode": "global", "outbound": "proxy"},
				}},
			}))},
			Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
				"rules": []map[string]any{{"ip_is_private": true, "outbound": "direct"}},
			})},
			Processors: []domain.ProcessorSpec{processor},
		}
		if repeat {
			spec.Processors = append(spec.Processors, processor)
		}
		return svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
	}

	t.Run("dual stack", func(t *testing.T) {
		targets := []string{"192.168.10.0/24", "192.168.20.1/32", "fd12::1/128"}
		included := []string{"198.51.100.0/24", "2001:db8:1::/64"}
		first, err := render(t, targets, false, included...)
		require.NoError(t, err)
		repeated, err := render(t, targets, true, included...)
		require.NoError(t, err)
		require.JSONEq(t, string(first.Content), string(repeated.Content))

		var doc struct {
			Endpoints []struct {
				Tag          string `json:"tag"`
				AcceptRoutes bool   `json:"accept_routes"`
			} `json:"endpoints"`
			Inbounds []struct {
				Included []netip.Prefix `json:"route_address"`
				Excluded []netip.Prefix `json:"route_exclude_address"`
			} `json:"inbounds"`
			Route struct {
				Rules []struct {
					Outbound  string   `json:"outbound"`
					CIDRs     []string `json:"ip_cidr"`
					ClashMode string   `json:"clash_mode"`
					Private   bool     `json:"ip_is_private"`
				} `json:"rules"`
			} `json:"route"`
		}
		require.NoError(t, json.Unmarshal(first.Content, &doc))
		require.Len(t, doc.Endpoints, 1)
		require.Equal(t, "ts-ep", doc.Endpoints[0].Tag)
		require.True(t, doc.Endpoints[0].AcceptRoutes)
		var routed []string
		for _, rule := range doc.Route.Rules {
			if rule.ClashMode != "" || rule.Private {
				require.ElementsMatch(t, targets, routed, "target routes must precede generic policies")
			}
			if rule.Outbound == "ts-ep" {
				routed = append(routed, rule.CIDRs...)
			}
		}
		require.ElementsMatch(t, targets, routed)
		require.Len(t, doc.Inbounds, 1)
		tun := doc.Inbounds[0]
		contains := func(prefixes []netip.Prefix, address string) bool {
			addr := netip.MustParseAddr(address)
			return slices.ContainsFunc(prefixes, func(prefix netip.Prefix) bool { return prefix.Contains(addr) })
		}
		for _, address := range []string{"192.168.10.0", "192.168.10.255", "192.168.20.1", "fd12::1"} {
			require.True(t, contains(tun.Included, address), "include %s", address)
			require.False(t, contains(tun.Excluded, address), "unexclude %s", address)
		}
		for _, address := range []string{"192.168.9.255", "192.168.11.0", "192.168.20.0", "192.168.20.2", "fd12::", "fd12::2"} {
			require.True(t, contains(tun.Excluded, address), "preserve exclusion for %s", address)
		}
		require.True(t, contains(tun.Included, "198.51.100.1"))
		require.True(t, contains(tun.Included, "2001:db8:1::1"))
		require.False(t, contains(tun.Included, "203.0.113.1"))
	})

	t.Run("single CIDR", func(t *testing.T) {
		scalar, err := render(t, "192.168.10.0/24", false)
		require.NoError(t, err)
		array, err := render(t, []string{"192.168.10.0/24"}, false)
		require.NoError(t, err)
		require.JSONEq(t, string(array.Content), string(scalar.Content))
		doc := decodeSingBoxCommunityPresetResult(t, scalar.Content)
		tun := requireStringMapWithField(t, requireAnySlice(t, doc["inbounds"]), "tag", "tun-in")
		require.ElementsMatch(t, []any{"0.0.0.0/0", "192.168.10.0/24"}, tun["route_address"])
	})

	t.Run("invalid CIDR or type", func(t *testing.T) {
		for _, subnets := range []any{"192.168.10.0/33", []string{"192.168.10.0/24", "fd12::/129"}, 8} {
			result, err := render(t, subnets, false)
			require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "subnets=%v: %v", subnets, err)
			require.Nil(t, result)
		}
	})
}

func TestServiceExampleScriptTailscaleNativeSwitch(t *testing.T) {
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	script := exampleScriptRaw(t, "tailscale-native.js")
	base := domain.FileSpec{
		Name:   "tailscale-switch.json",
		Kind:   domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{"dns":{"servers":[{"type":"local","tag":"system-local"}],"rules":[{"domain_regex":["^[^.]+$"],"action":"route","server":"system-local"}]},"inbounds":[{"type":"tun","tag":"custom-tun","auto_route":true}],"route":{"rules":[{"domain_regex":["^[^.]+$"],"action":"resolve","server":"system-local"}]}}`},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rules": []map[string]any{{"ip_is_private": true, "outbound": "direct"}},
		})},
	}
	original, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &base})
	require.NoError(t, err)

	t.Run("share enables subnet routing by default", func(t *testing.T) {
		spec := base
		processor := tailscaleNativeExampleProcessor(t, script)
		processor.Params = withoutParam(processor.Params, "args")
		spec.Processors = []domain.ProcessorSpec{processor}
		require.NoError(t, svc.PutFile(t.Context(), spec))
		share, err := svc.CreateShare(t.Context(), domain.ShareCreateRequest{
			TargetKind: "file", TargetName: spec.Name,
			Args: domain.Parameters[string]{{Key: "tailscale", Value: "1", Enabled: true}, {Key: "subnets", Value: "192.168.10.0/24", Enabled: true}},
		})
		require.NoError(t, err)
		bare, err := svc.RenderShare(t.Context(), domain.ShareRenderRequest{ID: share.ID})
		require.NoError(t, err)
		doc := decodeSingBoxCommunityPresetResult(t, bare.Body)
		endpoint := requireStringMapWithField(t, requireAnySlice(t, doc["endpoints"]), "tag", "ts-ep")
		require.Equal(t, true, endpoint["accept_routes"])
		route := requireStringMap(t, doc["route"])
		require.Contains(t, requireAnySlice(t, route["rules"]), map[string]any{
			"action": "route", "outbound": "ts-ep", "ip_cidr": []any{"192.168.10.0/24"},
		})

		_, err = svc.UpdateShareArgs(t.Context(), share.ID, domain.Parameters[string]{{Key: "tailscale", Value: "1", Enabled: false}, {Key: "subnets", Value: "192.168.10.0/24", Enabled: true}})
		require.NoError(t, err)
		disabled, err := svc.RenderShare(t.Context(), domain.ShareRenderRequest{ID: share.ID})
		require.NoError(t, err)
		require.JSONEq(t, string(original.Content), string(disabled.Body))
	})

	for _, tc := range []struct {
		name    string
		saved   any
		request string
		enabled bool
	}{
		{name: "missing"},
		{name: "string zero", saved: "0"},
		{name: "numeric one", saved: 1},
		{name: "request enables", saved: "0", request: "1", enabled: true},
		{name: "request disables", saved: "1", request: "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := map[string]any{"subnets": "192.168.10.0/24"}
			if tc.saved != nil {
				args["tailscale"] = tc.saved
			}
			if !tc.enabled {
				args["subnets"] = "invalid CIDR"
				args["auth_key"] = 42
			}
			processor := tailscaleNativeExampleProcessor(t, script)
			processor.Params = setParam(processor.Params, "args", params(t, map[string]any{"args": args}).Values()["args"])
			spec := base
			spec.Processors = []domain.ProcessorSpec{processor}
			req := domain.FileRequest{Spec: &spec}
			if tc.request != "" {
				req.Request.Args = map[string]string{"tailscale": tc.request}
			}
			result, err := svc.GetFile(t.Context(), req)
			require.NoError(t, err)
			if !tc.enabled {
				require.JSONEq(t, string(original.Content), string(result.Content))
				return
			}
			doc := decodeSingBoxCommunityPresetResult(t, result.Content)
			endpoint := requireStringMapWithField(t, requireAnySlice(t, doc["endpoints"]), "tag", "ts-ep")
			require.Equal(t, true, endpoint["accept_routes"])
		})
	}
}

func TestServiceCommunityPresetSingBoxTailscaleExternalGeneratesDistinctFullFile(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "sing-box-external-node",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:example-password@example.com:8388#External-Node",
	}))
	processor := singBoxManagedScriptProcessor(t, "tailscale-external", "Tailscale 共存", "sing-box-tailscale-external.js", nil)
	spec := domain.FileSpec{
		Name: "sing-box-tailscale-external.json",
		Kind: domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{
			"dns": {
				"servers": [{"type":"local","tag":"dns-local"}],
				"rules": [{"domain_suffix":["user-dns.example"],"server":"dns-local"}],
				"final": "LockedDNSFinal"
			},
			"inbounds": [{
				"type":"tun",
				"tag":"tun-in",
				"address":["172.19.0.1/30","fdfe:dcba:9876::1/126"],
				"route_exclude_address":["192.0.2.0/24","100.64.0.0/10","100.64.0.0/10"]
			}],
			"outbounds": [],
			"endpoints": [],
			"route": {"final":"LockedRouteFinal","rule_set":[],"rules":[]}
		}`},
		Config: &domain.FileConfig{
			Subscriptions: []string{"sing-box-external-node"},
			Settings: completeTypedSettings(t, map[string]any{
				"rules": []map[string]any{
					{"domain_suffix": []string{"user.example"}, "outbound": "direct"},
					{"rule_set": []string{"private"}, "outbound": "direct"},
					{"outbound": "LockedFinal"},
				},
			}),
		},
		Processors: []domain.ProcessorSpec{processor, processor},
	}

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	doc := decodeSingBoxCommunityPresetResult(t, result.Content)
	outbounds := requireAnySlice(t, doc["outbounds"])
	node := requireStringMapWithField(t, outbounds, "tag", "External-Node")
	require.Equal(t, "shadowsocks", node["type"])
	require.Empty(t, requireAnySlice(t, doc["endpoints"]))
	dns := requireStringMap(t, doc["dns"])
	require.Equal(t, "LockedDNSFinal", dns["final"])
	require.Equal(t, []any{
		map[string]any{"type": "local", "tag": "dns-local"},
		map[string]any{"type": "udp", "tag": "ts-dns", "server": "100.100.100.100"},
	}, dns["servers"])
	require.Equal(t, []any{
		map[string]any{
			"domain_suffix": []any{"ts.net"},
			"action":        "route",
			"server":        "ts-dns",
		},
		map[string]any{"domain_suffix": []any{"user-dns.example"}, "server": "dns-local"},
	}, dns["rules"])
	inbounds := requireAnySlice(t, doc["inbounds"])
	require.Equal(t, []any{
		"192.0.2.0/24",
		"100.64.0.0/10",
		"fd7a:115c:a1e0::/48",
	}, requireStringMap(t, inbounds[0])["route_exclude_address"])
	route := requireStringMap(t, doc["route"])
	require.Equal(t, "LockedRouteFinal", route["final"])
	require.Equal(t, []any{
		map[string]any{"domain_suffix": []any{"user.example"}, "outbound": "direct"},
		map[string]any{"domain_suffix": []any{"tailscale.com"}, "outbound": "direct"},
		map[string]any{"ip_cidr": []any{"100.64.0.0/10", "fd7a:115c:a1e0::/48"}, "outbound": "direct"},
		map[string]any{"rule_set": []any{"private"}, "outbound": "direct"},
		map[string]any{"outbound": "LockedFinal"},
	}, route["rules"])
	assertNoTailscaleSecretsOrExitNode(t, doc, result.Content)
}

func TestServiceCommunityPresetSingBoxFakeIPCompatUsesExactRawAsset(t *testing.T) {
	spec := domain.FileSpec{
		Name: "sing-box-fakeip-compat.json",
		Kind: domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{
			"dns": {
				"servers": [
					{"type":"https","tag":"dns-remote","server":"1.1.1.1"},
					{"type":"fakeip","tag":"dns-fakeip"}
				],
				"rules": [
					{"domain_suffix":["before.example"],"server":"dns-remote"},
					{"query_type":["A","AAAA"],"action":"route","server":"dns-fakeip"}
				],
				"final": "dns-remote"
			},
			"inbounds": [],
			"outbounds": [],
			"route": {"rule_set":[],"rules":[]}
		}`},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rules": []map[string]any{{"outbound": "Proxy"}},
		})},
		Processors: []domain.ProcessorSpec{
			singBoxManagedScriptProcessor(t, "fakeip-compat", "Fake-IP 兼容规则", "sing-box-fakeip-compat.js", map[string]any{
				"domain":        []string{"exact.example"},
				"domain_suffix": []string{"suffix.example"},
				"domain_regex":  []string{"^[^.]+\\.wild\\.example$"},
				"server":        "",
			}),
		},
	}

	result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	doc := decodeSingBoxCommunityPresetResult(t, result.Content)
	dnsRules := requireAnySlice(t, requireStringMap(t, doc["dns"])["rules"])
	require.Len(t, dnsRules, 3)
	require.Equal(t, map[string]any{
		"rule_set": []any{"sandrone-fakeip-compat"},
		"action":   "route",
		"server":   "dns-remote",
	}, requireStringMap(t, dnsRules[1]))
	ruleSets := requireAnySlice(t, requireStringMap(t, doc["route"])["rule_set"])
	compat := requireStringMapWithField(t, ruleSets, "tag", "sandrone-fakeip-compat")
	require.Equal(t, "inline", compat["type"])
	require.Equal(t, []any{map[string]any{
		"domain":        []any{"exact.example"},
		"domain_suffix": []any{"suffix.example"},
		"domain_regex":  []any{"^[^.]+\\.wild\\.example$"},
	}}, compat["rules"])
}

func TestServiceCommunityPresetSingBoxFakeIPRuleSetGeodataUsesExactRawAsset(t *testing.T) {
	spec := domain.FileSpec{
		Name: "sing-box-fakeip-ruleset-geodata.json",
		Kind: domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{
			"http_clients": [{"tag":"rule-set-direct"}],
			"dns": {
				"servers": [
					{"type":"https","tag":"dns-remote","server":"1.1.1.1"},
					{"type":"fakeip","tag":"dns-fakeip"}
				],
				"rules": [
					{"domain_suffix":["before.example"],"server":"dns-remote"},
					{"query_type":["A","AAAA"],"action":"route","server":"dns-fakeip"}
				],
				"final": "dns-remote"
			},
			"inbounds": [],
			"outbounds": [],
			"route": {
				"default_http_client":"rule-set-direct",
				"rule_set":[],
				"rules":[]
			}
		}`},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rules": []map[string]any{{"outbound": "Proxy"}},
		})},
		Processors: []domain.ProcessorSpec{
			singBoxManagedScriptProcessor(
				t,
				"fakeip-ruleset-geodata",
				"DustinWin Fake-IP 规则",
				"sing-box-fakeip-ruleset-geodata.js",
				map[string]any{"server": ""},
			),
		},
	}

	result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	doc := decodeSingBoxCommunityPresetResult(t, result.Content)
	dnsRules := requireAnySlice(t, requireStringMap(t, doc["dns"])["rules"])
	require.Len(t, dnsRules, 3)
	require.Equal(t, map[string]any{
		"rule_set": []any{"sandrone-fakeip-ruleset-geodata"},
		"action":   "route",
		"server":   "dns-remote",
	}, requireStringMap(t, dnsRules[1]))
	ruleSets := requireAnySlice(t, requireStringMap(t, doc["route"])["rule_set"])
	upstream := requireStringMapWithField(t, ruleSets, "tag", "sandrone-fakeip-ruleset-geodata")
	require.Equal(t, map[string]any{
		"type":            "remote",
		"tag":             "sandrone-fakeip-ruleset-geodata",
		"format":          "binary",
		"url":             "https://cdn.jsdelivr.net/gh/DustinWin/ruleset_geodata@sing-box-ruleset/fakeip-filter.srs",
		"http_client":     "rule-set-direct",
		"update_interval": "1d",
	}, upstream)
}

func TestServiceCommunityPresetSingBoxManagedRequestOverrideFailsWithoutResult(t *testing.T) {
	spec := domain.FileSpec{
		Name:   "sing-box-managed-override.json",
		Kind:   domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{"inbounds":[],"outbounds":[],"route":{"rule_set":[],"rules":[]}}`},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rules": []map[string]any{{"outbound": "Proxy"}},
		})},
		Processors: []domain.ProcessorSpec{
			singBoxManagedScriptProcessor(t, "tailscale-external", "Tailscale 共存", "sing-box-tailscale-external.js", nil),
		},
	}

	result, err := service.New().GetFile(t.Context(), domain.FileRequest{
		Spec:    &spec,
		Request: domain.RequestInfo{Args: map[string]string{"preset_id": "request-controlled"}},
	})

	require.Nil(t, result)
	require.Error(t, err)
	require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
	require.Contains(t, err.Error(), "Sandrone preset arguments cannot be overridden by request args")
}

func TestServiceCommunityPresetShadowrocketTailscaleNativeGeneratesConfigOnlyFile(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	script := communityPresetRawScript(t, "insert-shadowrocket-rules.js")
	processor := orderedRuleProcessor(t, script, "tailscale-native", "Tailscale 原生接管", `[
		"DOMAIN-SUFFIX,ts.net,TAILSCALE",
		"IP-CIDR,100.64.0.0/10,TAILSCALE,no-resolve",
		"IP-CIDR,fd7a:115c:a1e0::/48,TAILSCALE,no-resolve"
	]`)
	spec := domain.FileSpec{
		Name:   "shadowrocket-tailscale-native.conf",
		Kind:   domain.FileKindShadowrocket,
		Source: domain.FileSource{Type: "inline", Content: "[General]\nprofile = keep\n"},
		Config: &domain.FileConfig{
			Settings: completeTypedSettings(t, map[string]any{
				"groups": []map[string]any{
					{"name": "Proxy", "type": "select", "proxies": []string{"PROXY", "DIRECT"}},
				},
				"rules": []string{
					"DOMAIN,user.example,DIRECT",
					"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
					"FINAL,Proxy",
				},
			}),
		},
		Processors: []domain.ProcessorSpec{processor, processor},
	}

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	model, err := inidoc.ParseModel(result.Content)
	require.NoError(t, err)
	require.Empty(t, modelSectionLines(t, model, "Proxy"))
	require.Equal(t, []string{
		"DOMAIN-SUFFIX,ts.net,TAILSCALE",
		"IP-CIDR,100.64.0.0/10,TAILSCALE,no-resolve",
		"IP-CIDR,fd7a:115c:a1e0::/48,TAILSCALE,no-resolve",
		"DOMAIN,user.example,DIRECT",
		"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
		"FINAL,Proxy",
	}, modelSectionLines(t, model, "Rule"))
	require.NotContains(t, strings.ToLower(string(result.Content)), "module")
	assertNoTailscaleSecretsOrExitNode(t, map[string]any{}, result.Content)
}

func TestServiceCommunityPresetShadowrocketTailscaleExternalGeneratesFullFile(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	script := communityPresetRawScript(t, "shadowrocket-tailscale-external.js")
	processor := domain.ProcessorSpec{
		Name:  "Tailscale 共存",
		Type:  "script",
		Stage: domain.StageFile,
		Params: params(t, map[string]any{
			"source": inlineScriptSource(script),
		}),
	}
	spec := domain.FileSpec{
		Name: "shadowrocket-tailscale-external.conf",
		Kind: domain.FileKindShadowrocket,
		Source: domain.FileSource{Type: "inline", Content: "[General]\n" +
			"profile = keep\n" +
			"skip-proxy = 192.168.0.0/16,100.64.0.0/10\n" +
			"tun-excluded-routes = 192.168.0.0/16\n\n" +
			"[Host]\nexample.com = 192.0.2.1\n"},
		Config: &domain.FileConfig{
			Settings: completeTypedSettings(t, map[string]any{
				"groups": []map[string]any{
					{"name": "Proxy", "type": "select", "proxies": []string{"PROXY", "DIRECT"}},
				},
				"rules": []string{
					"DOMAIN,user.example,DIRECT",
					"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
					"FINAL,Proxy",
				},
			}),
		},
		Processors: []domain.ProcessorSpec{processor, processor},
	}

	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &spec})

	require.NoError(t, err)
	require.NotNil(t, result)
	model, err := inidoc.ParseModel(result.Content)
	require.NoError(t, err)
	require.Empty(t, modelSectionLines(t, model, "Proxy"))
	require.Equal(t, []string{
		"profile = keep",
		"skip-proxy = 192.168.0.0/16,100.64.0.0/10,fd7a:115c:a1e0::/48",
		"tun-excluded-routes = 192.168.0.0/16,100.64.0.0/10,fd7a:115c:a1e0::/48",
		"",
	}, modelSectionLines(t, model, "General"))
	require.Equal(t, []string{
		"example.com = 192.0.2.1",
	}, modelSectionLines(t, model, "Host"))
	require.Equal(t, []string{
		"DOMAIN-SUFFIX,tailscale.com,DIRECT",
		"DOMAIN-SUFFIX,ts.net,DIRECT",
		"IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
		"IP-CIDR,fd7a:115c:a1e0::/48,DIRECT,no-resolve",
		"DOMAIN,user.example,DIRECT",
		"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
		"FINAL,Proxy",
	}, modelSectionLines(t, model, "Rule"))
	require.Contains(t, modelSectionLines(t, model, "General")[2], "100.64.0.0/10")
	assertNoTailscaleSecretsOrExitNode(t, map[string]any{}, result.Content)
}

func TestServiceCommunityPresetOrderedRulesRejectNoSafeAnchorWithoutPartial(t *testing.T) {
	tests := []struct {
		name      string
		asset     string
		kind      domain.FileKind
		filename  string
		rulesJSON string
		settings  map[string]any
		errorKind string
	}{
		{
			name:      "Mihomo",
			asset:     "insert-mihomo-rules.js",
			kind:      domain.FileKindMihomo,
			filename:  "no-anchor.yaml",
			rulesJSON: `["AND,((NETWORK,UDP),(DST-PORT,443)),REJECT"]`,
			settings:  map[string]any{"rules": []string{"DOMAIN,service.example,DIRECT"}},
			errorKind: "mihomo",
		},
		{
			name:      "SingBox",
			asset:     "insert-sing-box-rules.js",
			kind:      domain.FileKindSingBox,
			filename:  "no-anchor.json",
			rulesJSON: `[{"protocol":"quic","action":"reject"}]`,
			settings: map[string]any{"rules": []map[string]any{
				{"domain_suffix": []string{"service.example"}, "outbound": "direct"},
			}},
			errorKind: "sing-box",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := domain.FileSpec{
				Name:   test.filename,
				Kind:   test.kind,
				Config: &domain.FileConfig{Settings: completeTypedSettings(t, test.settings)},
				Processors: []domain.ProcessorSpec{orderedRuleProcessor(
					t,
					communityPresetRawScript(t, test.asset),
					"quic-fallback",
					"QUIC Fallback",
					test.rulesJSON,
				)},
			}

			result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})

			require.Nil(t, result)
			require.Error(t, err)
			require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
			require.Contains(t, err.Error(), "Sandrone preset quic-fallback cannot find a safe "+test.errorKind+" rule anchor")
		})
	}
}

func TestServiceCommunityPresetOrderedRulesRejectManagedRequestArgOverrides(t *testing.T) {
	tests := []struct {
		name          string
		asset         string
		kind          domain.FileKind
		filename      string
		presetID      string
		processorName string
		rulesJSON     string
		settings      map[string]any
	}{
		{
			name:          "Mihomo",
			asset:         "insert-mihomo-rules.js",
			kind:          domain.FileKindMihomo,
			filename:      "managed-args.yaml",
			presetID:      "quic-fallback",
			processorName: "QUIC Fallback",
			rulesJSON:     `["AND,((NETWORK,UDP),(DST-PORT,443)),REJECT"]`,
			settings: map[string]any{"rules": []string{
				"RULE-SET,private,DIRECT",
				"MATCH,Proxy",
			}},
		},
		{
			name:          "SingBox",
			asset:         "insert-sing-box-rules.js",
			kind:          domain.FileKindSingBox,
			filename:      "managed-args.json",
			presetID:      "quic-fallback",
			processorName: "QUIC Fallback",
			rulesJSON:     `[{"protocol":"quic","action":"reject"}]`,
			settings: map[string]any{"rules": []map[string]any{
				{"rule_set": []string{"private"}, "outbound": "direct"},
				{"outbound": "Proxy"},
			}},
		},
		{
			name:          "Shadowrocket",
			asset:         "insert-shadowrocket-rules.js",
			kind:          domain.FileKindShadowrocket,
			filename:      "managed-args.conf",
			presetID:      "tailscale-native",
			processorName: "Tailscale 原生接管",
			rulesJSON: `[
				"DOMAIN-SUFFIX,ts.net,TAILSCALE",
				"IP-CIDR,100.64.0.0/10,TAILSCALE,no-resolve",
				"IP-CIDR,fd7a:115c:a1e0::/48,TAILSCALE,no-resolve"
			]`,
			settings: map[string]any{
				"groups": []map[string]any{{"name": "Proxy", "type": "select", "proxies": []string{"DIRECT"}}},
				"rules": []string{
					"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
					"FINAL,Proxy",
				},
			},
		},
	}
	overrides := []struct {
		name  string
		key   string
		value string
	}{
		{name: "rules_json", key: "rules_json", value: `[]`},
		{name: "preset_id", key: "preset_id", value: "request-controlled"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, override := range overrides {
				t.Run(override.name, func(t *testing.T) {
					spec := domain.FileSpec{
						Name:   test.filename,
						Kind:   test.kind,
						Config: &domain.FileConfig{Settings: completeTypedSettings(t, test.settings)},
						Processors: []domain.ProcessorSpec{orderedRuleProcessor(
							t,
							communityPresetRawScript(t, test.asset),
							test.presetID,
							test.processorName,
							test.rulesJSON,
						)},
					}

					result, err := service.New().GetFile(t.Context(), domain.FileRequest{
						Spec: &spec,
						Request: domain.RequestInfo{Args: map[string]string{
							override.key: override.value,
						}},
					})

					require.Error(t, err)
					require.Nil(t, result)
					require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
					require.Contains(t, err.Error(), "Sandrone preset arguments cannot be overridden by request args")
				})
			}
		})
	}
}

func orderedRuleProcessor(t *testing.T, script, presetID, name, rulesJSON string) domain.ProcessorSpec {
	t.Helper()
	return domain.ProcessorSpec{
		Name:  name,
		Type:  "script",
		Stage: domain.StageFile,
		Params: params(t, map[string]any{
			"source": inlineScriptSource(script),
			"args": map[string]any{
				"preset_id":  presetID,
				"rules_json": rulesJSON,
			},
		}),
	}
}

func mihomoMergeProcessor(t *testing.T, name, content string) domain.ProcessorSpec {
	t.Helper()
	return domain.ProcessorSpec{
		Name:  name,
		Type:  "merge",
		Stage: domain.StageFile,
		Params: params(t, map[string]any{
			"mode":    "yaml_override",
			"content": content,
		}),
	}
}

func tailscaleNativeExampleProcessor(t *testing.T, script string, authKeys ...string) domain.ProcessorSpec {
	t.Helper()
	authKey := ""
	if len(authKeys) > 0 {
		authKey = authKeys[0]
	}
	return domain.ProcessorSpec{
		Name:  "Tailscale 原生示例",
		Type:  "script",
		Stage: domain.StageFile,
		Params: params(t, map[string]any{
			"source": inlineScriptSource(script),
			"args":   map[string]any{"tailscale": "1", "auth_key": authKey},
		}),
	}
}

func singBoxManagedScriptProcessor(
	t *testing.T,
	presetID string,
	name string,
	asset string,
	managedArgs map[string]any,
) domain.ProcessorSpec {
	t.Helper()
	args := map[string]any{"preset_id": presetID}
	for key, value := range managedArgs {
		args[key] = value
	}
	return domain.ProcessorSpec{
		Name:  name,
		Type:  "script",
		Stage: domain.StageFile,
		Params: params(t, map[string]any{
			"source": inlineScriptSource(communityPresetRawScript(t, asset)),
			"args":   args,
		}),
	}
}

func decodeMihomoCommunityPresetResult(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	require.NoError(t, yaml.Unmarshal(body, &doc))
	return doc
}

func decodeSingBoxCommunityPresetResult(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	require.NoError(t, json.Unmarshal(body, &doc))
	return doc
}

func requireAnySlice(t *testing.T, value any) []any {
	t.Helper()
	items, ok := value.([]any)
	require.True(t, ok, "expected []any, got %T", value)
	return items
}

func requireStringMap(t *testing.T, value any) map[string]any {
	t.Helper()
	item, ok := value.(map[string]any)
	require.True(t, ok, "expected map[string]any, got %T", value)
	return item
}

func requireStringMapWithField(t *testing.T, values []any, field string, expected any) map[string]any {
	t.Helper()
	for _, value := range values {
		item, ok := value.(map[string]any)
		if ok && item[field] == expected {
			return item
		}
	}
	require.FailNow(t, "missing object with field", "%s=%v", field, expected)
	return nil
}

func hasCaseInsensitiveKeyFragment(value any, fragment string) bool {
	fragment = strings.ToLower(fragment)
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if strings.Contains(strings.ToLower(key), fragment) || hasCaseInsensitiveKeyFragment(child, fragment) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if hasCaseInsensitiveKeyFragment(child, fragment) {
				return true
			}
		}
	}
	return false
}

func assertNoTailscaleSecretsOrExitNode(t *testing.T, doc map[string]any, body []byte) {
	t.Helper()
	for _, fragment := range []string{
		"auth_key",
		"auth-key",
		"control_url",
		"control-url",
		"headscale",
		"exit_node",
		"exit-node",
		"exit node",
	} {
		require.False(t, hasCaseInsensitiveKeyFragment(doc, fragment), "unexpected key fragment %q", fragment)
		require.NotContains(t, strings.ToLower(string(body)), fragment)
	}
}

func modelSectionLines(t *testing.T, model inidoc.Model, name string) []string {
	t.Helper()
	for _, section := range model.Sections {
		if section.Name == name {
			return section.Lines
		}
	}
	require.FailNow(t, "missing INI section", "section %q", name)
	return nil
}

func communityPresetRawScript(t *testing.T, name string) string {
	t.Helper()
	_, testFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	path := filepath.Join(filepath.Dir(testFile), "..", "..", "web", "app", "features", "files", "processors", "scripts", name)
	body, err := os.ReadFile(path)
	require.NoError(t, err, "read exact community preset asset %s", path)
	return string(body)
}

func exampleScriptRaw(t *testing.T, name string) string {
	t.Helper()
	_, testFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	path := filepath.Join(filepath.Dir(testFile), "..", "..", "examples", "scripts", name)
	body, err := os.ReadFile(path)
	require.NoError(t, err, "read example script %s", path)
	return string(body)
}

func TestServiceExampleScriptHomeNetworkWithNativeTailscale(t *testing.T) {
	for _, wifi := range []bool{false, true} {
		t.Run(map[bool]string{false: "interface only", true: "Wi-Fi and interfaces"}[wifi], func(t *testing.T) {
			args := map[string]any{"home_network": "1", "home_cidrs": "192.0.2.0/24", "dns_server": "192.0.2.1"}
			if wifi {
				args["wifi_ssids"] = "Example-WiFi"
			}
			spec := homeNetworkExampleSpec(t, args)
			native := tailscaleNativeExampleProcessor(t, exampleScriptRaw(t, "tailscale-native.js"))
			native.Params = setParam(native.Params, "args", params(t, map[string]any{
				"args": map[string]any{"tailscale": "1", "subnets": "192.0.2.0/24"},
			}).Values()["args"])
			spec.Processors = append([]domain.ProcessorSpec{native}, spec.Processors...)
			svc := service.New()
			first, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.NoError(t, err)
			spec.Processors = append(spec.Processors, spec.Processors...)
			repeated, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.NoError(t, err)
			require.JSONEq(t, string(first.Content), string(repeated.Content))

			doc := decodeSingBoxCommunityPresetResult(t, first.Content)
			dns := requireStringMap(t, doc["dns"])
			dnsRules := requireAnySlice(t, dns["rules"])
			require.Equal(t, "custom-hosts", requireStringMap(t, dnsRules[0])["server"])
			require.Equal(t, []any{"dns-local"}, requireStringMap(t, dnsRules[1])["preferred_by"])
			require.Equal(t, "ts-dns", requireStringMap(t, dnsRules[2])["server"], "native short names must precede all local catch-alls")
			require.Equal(t, "dns-home", requireStringMap(t, dnsRules[3])["server"])
			require.Equal(t, "dns-local", requireStringMap(t, dnsRules[4])["server"])
			require.Equal(t, "dns-home", requireStringMap(t, dnsRules[5])["server"])
			require.Equal(t, "dns-fakeip", requireStringMap(t, dnsRules[6])["server"])
			homeDNS := requireStringMap(t, dnsRules[5])
			conditions := requireAnySlice(t, homeDNS["rules"])
			require.Equal(t, []any{"private", "cn"}, requireStringMap(t, conditions[1])["rule_set"], "overseas domains must retain the original FakeIP/remote DNS policy")
			var ssids []string
			if wifi {
				ssids = []string{"Example-WiFi"}
			}
			assertHomeNetworkCondition(t, conditions[0], ssids, []string{"192.0.2.0/24"})

			rules := requireAnySlice(t, requireStringMap(t, doc["route"])["rules"])
			require.Equal(t, "reject", requireStringMap(t, rules[0])["action"], "retain mixed-in access control")
			require.Equal(t, "sniff", requireStringMap(t, rules[1])["action"])
			require.Equal(t, "ts-ep", requireStringMap(t, rules[2])["outbound"])
			require.Equal(t, "dns-local", requireStringMap(t, rules[3])["server"])
			require.Equal(t, []any{"0.0.0.0/8", "::/128"}, requireStringMap(t, rules[4])["ip_cidr"])
			homeDirect := requireStringMap(t, rules[5])
			require.Equal(t, "direct", homeDirect["outbound"], "physical LAN must win over the native subnet route at home")
			assertHomeNetworkCondition(t, requireAnySlice(t, homeDirect["rules"])[0], ssids, []string{"192.0.2.0/24"})
			require.Equal(t, "ts-ep", requireStringMap(t, rules[6])["outbound"])
			require.Equal(t, []any{"192.0.2.0/24"}, requireStringMap(t, rules[6])["ip_cidr"])
			require.Equal(t, "hijack-dns", requireStringMap(t, rules[7])["action"])
			homeResolve := requireStringMap(t, rules[8])
			require.Equal(t, "resolve", homeResolve["action"])
			require.Equal(t, "dns-home", homeResolve["server"])
			require.Equal(t, "ipv4_only", homeResolve["strategy"])
			require.Equal(t, "reject", requireStringMap(t, rules[9])["action"], "DNS null answers must be rejected before any forwarding")
			require.Equal(t, "global", requireStringMap(t, rules[10])["clash_mode"])
		})
	}
}

func TestServiceExampleScriptHomeNetworkRouterCoexistenceAndArguments(t *testing.T) {
	for _, tc := range []struct {
		name         string
		cidrs        any
		wantCIDRs    []string
		ssids        any
		wantSSIDs    []string
		server       string
		ruleSets     any
		wantRuleSets []any
	}{
		{
			name:         "CIDR string without Wi-Fi",
			cidrs:        "192.0.2.0/24",
			wantCIDRs:    []string{"192.0.2.0/24"},
			server:       "192.0.2.1",
			wantRuleSets: []any{"private", "cn"},
		},
		{
			name:         "comma separated CIDRs normalized and SSID with space",
			cidrs:        "192.0.2.5/24, 2001:DB8::1/64, 192.0.2.0/24",
			wantCIDRs:    []string{"192.0.2.0/24", "2001:db8::/64"},
			ssids:        "Example WiFi",
			wantSSIDs:    []string{"Example WiFi"},
			server:       "192.0.2.1",
			wantRuleSets: []any{"private", "cn"},
		},
		{
			name:         "arrays and IPv6 DNS",
			cidrs:        []string{"192.0.2.0/24", "2001:db8::/64"},
			wantCIDRs:    []string{"192.0.2.0/24", "2001:db8::/64"},
			ssids:        []string{"Example-WiFi"},
			wantSSIDs:    []string{"Example-WiFi"},
			server:       "2001:db8::1",
			wantRuleSets: []any{"private", "cn"},
		},
		{
			name:         "JSON arrays and custom rule_sets",
			cidrs:        `["192.0.2.0/24"]`,
			wantCIDRs:    []string{"192.0.2.0/24"},
			ssids:        `["Example-WiFi"]`,
			wantSSIDs:    []string{"Example-WiFi"},
			server:       "192.0.2.1",
			ruleSets:     `["private"]`,
			wantRuleSets: []any{"private"},
		},
		{
			name:         "empty Wi-Fi string",
			cidrs:        "192.0.2.0/24",
			wantCIDRs:    []string{"192.0.2.0/24"},
			ssids:        "",
			server:       "192.0.2.1",
			wantRuleSets: []any{"private", "cn"},
		},
		{
			name:         "empty Wi-Fi array",
			cidrs:        "192.0.2.0/24",
			wantCIDRs:    []string{"192.0.2.0/24"},
			ssids:        []string{},
			server:       "192.0.2.1",
			wantRuleSets: []any{"private", "cn"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := map[string]any{"home_network": "1", "home_cidrs": tc.cidrs, "dns_server": tc.server}
			if tc.ssids != nil {
				args["wifi_ssids"] = tc.ssids
			}
			if tc.ruleSets != nil {
				args["rule_sets"] = tc.ruleSets
			}
			spec := homeNetworkExampleSpec(t, args)
			svc := service.New()
			first, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.NoError(t, err)
			spec.Processors = append(spec.Processors, spec.Processors...)
			repeated, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.NoError(t, err)
			require.JSONEq(t, string(first.Content), string(repeated.Content))
			doc := decodeSingBoxCommunityPresetResult(t, first.Content)
			require.Empty(t, doc["endpoints"])
			dns := requireStringMap(t, doc["dns"])
			server := requireStringMapWithField(t, requireAnySlice(t, dns["servers"]), "tag", "dns-home")
			require.Equal(t, "udp", server["type"])
			require.Equal(t, tc.server, server["server"])
			dnsRules := requireAnySlice(t, dns["rules"])
			require.Equal(t, "dns-home", requireStringMap(t, dnsRules[2])["server"])
			assertHomeNetworkCondition(t, requireAnySlice(t, requireStringMap(t, dnsRules[2])["rules"])[0], tc.wantSSIDs, tc.wantCIDRs)
			tsDNS := requireStringMap(t, dnsRules[4])
			require.Equal(t, "dns-home", tsDNS["server"])
			require.Equal(t, []any{"ts.net"}, requireStringMap(t, requireAnySlice(t, tsDNS["rules"])[1])["domain_suffix"])
			homeRuleSetDNS := requireStringMap(t, dnsRules[5])
			require.Equal(t, tc.wantRuleSets, requireStringMap(t, requireAnySlice(t, homeRuleSetDNS["rules"])[1])["rule_set"])
			require.Equal(t, "dns-fakeip", requireStringMap(t, dnsRules[6])["server"])
			rules := requireAnySlice(t, requireStringMap(t, doc["route"])["rules"])
			require.Equal(t, "hijack-dns", requireStringMap(t, rules[5])["action"])
			require.Equal(t, "dns-home", requireStringMap(t, rules[6])["server"])
			require.Equal(t, "resolve", requireStringMap(t, rules[6])["action"])
			require.Equal(t, []any{"ts.net"}, requireStringMap(t, requireAnySlice(t, requireStringMap(t, rules[6])["rules"])[1])["domain_suffix"])
			require.Equal(t, "dns-home", requireStringMap(t, rules[7])["server"])
			require.Equal(t, tc.wantRuleSets, requireStringMap(t, requireAnySlice(t, requireStringMap(t, rules[7])["rules"])[1])["rule_set"])
			require.Equal(t, "reject", requireStringMap(t, rules[8])["action"])
			require.Equal(t, []any{"0.0.0.0/8", "::/128"}, requireStringMap(t, rules[8])["ip_cidr"])
			require.Equal(t, "direct", requireStringMap(t, rules[9])["outbound"])
			require.Equal(t, []any{"100.64.0.0/10", "fd7a:115c:a1e0::/48"}, requireStringMap(t, rules[9])["ip_cidr"])
			tun := requireStringMapWithField(t, requireAnySlice(t, doc["inbounds"]), "tag", "tun-in")
			require.ElementsMatch(t, []any{"192.0.2.0/24", "100.64.0.0/10", "fd7a:115c:a1e0::/48"}, tun["route_exclude_address"])
		})
	}

	t.Run("replaces rules idempotently when SSIDs and CIDRs change", func(t *testing.T) {
		script := exampleScriptRaw(t, "home-network.js")
		firstArgs := map[string]any{"home_network": "1", "home_cidrs": "192.0.2.0/24", "dns_server": "192.0.2.1"}
		secondArgs := map[string]any{
			"home_network": "1",
			"home_cidrs":   []string{"192.0.2.0/24", "2001:db8::/64"},
			"wifi_ssids":   []string{"Example WiFi"},
			"dns_server":   "192.0.2.1",
		}
		spec := homeNetworkExampleSpec(t, firstArgs)
		secondProc := domain.ProcessorSpec{
			Type: "script", Stage: domain.StageFile,
			Params: params(t, map[string]any{"source": inlineScriptSource(script), "args": secondArgs}),
		}
		spec.Processors = append(spec.Processors, secondProc)
		directSpec := homeNetworkExampleSpec(t, secondArgs)

		svc := service.New()
		chained, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		direct, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &directSpec})
		require.NoError(t, err)
		require.JSONEq(t, string(direct.Content), string(chained.Content))
	})
}

func TestServiceExampleScriptHomeNetworkSingBoxMinimalRuleSets(t *testing.T) {
	script := exampleScriptRaw(t, "home-network.js")
	args := map[string]any{
		"home_network": "1",
		"home_cidrs":   []string{"192.0.2.0/24", "2001:db8::/64"},
		"wifi_ssids":   "Example WiFi",
		"dns_server":   "192.0.2.1",
	}

	for _, tc := range []struct {
		name         string
		ruleSets     []map[string]any
		wantRuleSets []any
	}{
		{name: "no private or cn rule-sets"},
		{
			name:         "only private rule-set declared",
			ruleSets:     []map[string]any{{"type": "inline", "tag": "private", "rules": []any{}}},
			wantRuleSets: []any{"private"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := map[string]any{
				"dns": map[string]any{
					"servers": []any{
						map[string]any{"type": "local", "tag": "system-local"},
						map[string]any{"type": "fakeip", "tag": "dns-fakeip", "inet4_range": "198.18.0.0/15"},
					},
					"rules": []any{
						map[string]any{"domain_regex": []string{"^[^.]+$"}, "action": "route", "server": "system-local"},
						map[string]any{"query_type": []string{"A", "AAAA"}, "action": "route", "server": "dns-fakeip"},
					},
				},
				"inbounds": []any{
					map[string]any{"type": "tun", "tag": "custom-tun", "address": []string{"172.19.0.1/30"}},
				},
				"route": map[string]any{
					"rules": []any{
						map[string]any{"action": "sniff"},
						map[string]any{"protocol": "dns", "action": "hijack-dns"},
					},
				},
			}
			settings := map[string]any{
				"rules": []any{map[string]any{"outbound": "direct"}},
			}
			if len(tc.ruleSets) > 0 {
				settings["rule_sets"] = tc.ruleSets
			}
			spec := domain.FileSpec{
				Name:   "minimal-home-network.json",
				Kind:   domain.FileKindSingBox,
				Source: domain.FileSource{Type: "inline", Content: string(raw(t, source))},
				Config: &domain.FileConfig{Settings: completeTypedSettings(t, settings)},
				Processors: []domain.ProcessorSpec{{
					Type: "script", Stage: domain.StageFile,
					Params: params(t, map[string]any{"source": inlineScriptSource(script), "args": args}),
				}},
			}

			svc := service.New()
			first, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.NoError(t, err)
			spec.Processors = append(spec.Processors, spec.Processors...)
			repeated, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.NoError(t, err)
			require.JSONEq(t, string(first.Content), string(repeated.Content))

			doc := decodeSingBoxCommunityPresetResult(t, first.Content)
			tun := requireStringMapWithField(t, requireAnySlice(t, doc["inbounds"]), "tag", "custom-tun")
			require.ElementsMatch(t, []any{"100.64.0.0/10", "fd7a:115c:a1e0::/48"}, tun["route_exclude_address"])
			dnsRules := requireAnySlice(t, requireStringMap(t, doc["dns"])["rules"])
			require.Equal(t, "dns-home", requireStringMap(t, dnsRules[0])["server"])
			routeRules := requireAnySlice(t, requireStringMap(t, doc["route"])["rules"])
			findRuleSetRule := func(rules []any) map[string]any {
				for _, item := range rules {
					rule := requireStringMap(t, item)
					if rule["server"] != "dns-home" {
						continue
					}
					nested, ok := rule["rules"].([]any)
					if ok && len(nested) == 2 {
						second := requireStringMap(t, nested[1])
						if _, has := second["rule_set"]; has {
							return second
						}
					}
				}
				return nil
			}
			dnsRuleSet := findRuleSetRule(dnsRules)
			routeRuleSet := findRuleSetRule(routeRules)
			if len(tc.wantRuleSets) == 0 {
				require.Nil(t, dnsRuleSet, "must not reference undeclared private/cn rule-sets in dns.rules")
				require.Nil(t, routeRuleSet, "must not reference undeclared private/cn rule-sets in route.rules")
			} else {
				require.NotNil(t, dnsRuleSet)
				require.Equal(t, tc.wantRuleSets, dnsRuleSet["rule_set"])
				require.NotNil(t, routeRuleSet)
				require.Equal(t, tc.wantRuleSets, routeRuleSet["rule_set"])
			}
		})
	}
}

func TestServiceExampleScriptHomeNetworkMihomo(t *testing.T) {
	homeScript := exampleScriptRaw(t, "home-network.js")
	tsScript := exampleScriptRaw(t, "tailscale-native.js")
	baseSpec := func(t *testing.T, source string, rules []string, ruleSets []map[string]any, procs ...domain.ProcessorSpec) domain.FileSpec {
		t.Helper()
		settings := map[string]any{"rules": rules}
		if len(ruleSets) > 0 {
			settings["rule_sets"] = ruleSets
		}
		return domain.FileSpec{
			Name:       "mihomo-home-network.yaml",
			Kind:       domain.FileKindMihomo,
			Source:     domain.FileSource{Type: "inline", Content: source},
			Config:     &domain.FileConfig{Settings: completeTypedSettings(t, settings)},
			Processors: procs,
		}
	}
	homeProc := func(t *testing.T, args map[string]any) domain.ProcessorSpec {
		t.Helper()
		return domain.ProcessorSpec{
			Type: "script", Stage: domain.StageFile,
			Params: params(t, map[string]any{"source": inlineScriptSource(homeScript), "args": args}),
		}
	}
	baseYAML := `dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-filter:
    - "*.example"
    - "+.lan"
  nameserver-policy:
    "geosite:private":
      - system
    "rule-set:cn":
      - "https://223.5.5.5/dns-query#DIRECT"
    "existing.example":
      - system
tun:
  enable: true
  route-exclude-address:
    - 192.0.2.0/24
`
	baseRuleSets := []map[string]any{
		{"name": "private", "type": "http", "behavior": "domain", "format": "mrs", "url": "https://example.com/private.mrs"},
		{"name": "cn", "type": "http", "behavior": "domain", "format": "mrs", "url": "https://example.com/cn.mrs"},
		{"name": "private-ip", "type": "http", "behavior": "ipcidr", "format": "mrs", "url": "https://example.com/private-ip.mrs"},
	}

	t.Run("static home mode generation and idempotency", func(t *testing.T) {
		proc := homeProc(t, map[string]any{
			"home_network": "1",
			"home_cidrs":   "192.0.2.0/24, 2001:db8::/64",
			"wifi_ssids":   "Example WiFi",
			"dns_server":   "192.0.2.1",
		})
		spec := baseSpec(t, baseYAML, []string{
			"DOMAIN,user.example,DIRECT",
			"RULE-SET,private,DIRECT",
			"MATCH,Proxy",
		}, baseRuleSets, proc)

		svc := service.New()
		first, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		spec.Processors = append(spec.Processors, proc)
		repeated, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		require.Equal(t, string(first.Content), string(repeated.Content))

		doc := decodeMihomoCommunityPresetResult(t, first.Content)
		dns := requireStringMap(t, doc["dns"])
		require.Equal(t, true, dns["direct-nameserver-follow-policy"])
		require.Equal(t, []any{
			"*.example",
			"+.lan",
			"+.local",
			"+.home.arpa",
			"+.internal",
			"+.ts.net",
		}, dns["fake-ip-filter"])
		policy := requireStringMap(t, dns["nameserver-policy"])
		wantHomeDNS := []any{"192.0.2.1#DIRECT"}
		for _, key := range []string{"+.lan", "+.local", "+.home.arpa", "+.internal", "+.ts.net", "rule-set:private", "geosite:private", "rule-set:cn"} {
			require.Equal(t, wantHomeDNS, policy[key], "nameserver-policy[%s]", key)
		}
		require.Equal(t, []any{"system"}, policy["existing.example"])
		require.NotContains(t, policy, "rule-set:private-ip")

		tun := requireStringMap(t, doc["tun"])
		require.Equal(t, []any{
			"192.0.2.0/24",
			"2001:db8::/64",
			"100.64.0.0/10",
			"fd7a:115c:a1e0::/48",
		}, tun["route-exclude-address"])

		require.Equal(t, []any{
			"DOMAIN,user.example,DIRECT",
			"IP-CIDR,0.0.0.0/8,REJECT,no-resolve",
			"IP-CIDR6,::/128,REJECT,no-resolve",
			"IP-CIDR,192.0.2.0/24,DIRECT,no-resolve",
			"IP-CIDR6,2001:db8::/64,DIRECT,no-resolve",
			"DOMAIN-SUFFIX,ts.net,DIRECT",
			"IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
			"IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve",
			"RULE-SET,private,DIRECT",
			"MATCH,Proxy",
		}, doc["rules"])
	})

	t.Run("IPv6 DNS server brackets target and skips ipcidr rule-provider", func(t *testing.T) {
		yamlWithIPCIDRPrivate := `dns:
  enable: true
  enhanced-mode: redir-host
`
		ipcidrRuleSets := []map[string]any{
			{"name": "private", "type": "http", "behavior": "ipcidr", "format": "mrs", "url": "https://example.com/private.mrs"},
		}
		proc := homeProc(t, map[string]any{
			"home_network": "1",
			"home_cidrs":   "192.0.2.0/24",
			"dns_server":   "2001:db8::1",
		})
		spec := baseSpec(t, yamlWithIPCIDRPrivate, []string{"MATCH,Proxy"}, ipcidrRuleSets, proc)
		result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		doc := decodeMihomoCommunityPresetResult(t, result.Content)
		dns := requireStringMap(t, doc["dns"])
		require.NotContains(t, dns, "fake-ip-filter")
		policy := requireStringMap(t, dns["nameserver-policy"])
		require.Equal(t, []any{"[2001:db8::1]#DIRECT"}, policy["+.lan"])
		require.NotContains(t, policy, "rule-set:private")
		require.NotContains(t, policy, "rule-set:cn")
	})

	t.Run("skips when home_network is off and rejects combining home_network=1 with native Tailscale", func(t *testing.T) {
		tsProc := tailscaleNativeExampleProcessor(t, tsScript)
		tsProc.Params = withoutParam(tsProc.Params, "args")
		procDefaultOff := homeProc(t, map[string]any{
			"home_cidrs": "192.0.2.0/24",
			"dns_server": "192.0.2.1",
		})
		procSavedOff := homeProc(t, map[string]any{
			"home_network": "0",
			"home_cidrs":   "192.0.2.0/24",
			"dns_server":   "192.0.2.1",
		})
		procSavedOn := homeProc(t, map[string]any{
			"home_network": "1",
			"home_cidrs":   "192.0.2.0/24",
			"dns_server":   "192.0.2.1",
		})
		rules := []string{"RULE-SET,private,DIRECT", "MATCH,Proxy"}
		specDefaultOff := baseSpec(t, baseYAML, rules, baseRuleSets, tsProc, procDefaultOff)
		specSavedOff := baseSpec(t, baseYAML, rules, baseRuleSets, tsProc, procSavedOff)
		specSavedOn := baseSpec(t, baseYAML, rules, baseRuleSets, tsProc, procSavedOn)
		tsOnlySpec := baseSpec(t, baseYAML, rules, baseRuleSets, tsProc)

		svc := service.New()
		tsOnly, err := svc.GetFile(t.Context(), domain.FileRequest{
			Spec:    &tsOnlySpec,
			Request: domain.RequestInfo{Args: map[string]string{"tailscale": "1"}},
		})
		require.NoError(t, err)

		for _, tc := range []struct {
			name string
			spec domain.FileSpec
			args map[string]string
		}{
			{name: "home_network omitted", spec: specDefaultOff, args: map[string]string{"tailscale": "1"}},
			{name: "home_network saved 0", spec: specSavedOff, args: map[string]string{"tailscale": "1"}},
			{name: "home_network request 0 overrides saved 1", spec: specSavedOn, args: map[string]string{"tailscale": "1", "home_network": "0"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, err := svc.GetFile(t.Context(), domain.FileRequest{
					Spec:    &tc.spec,
					Request: domain.RequestInfo{Args: tc.args},
				})
				require.NoError(t, err)
				require.Equal(t, string(tsOnly.Content), string(got.Content))
			})
		}

		for _, tc := range []struct {
			name string
			spec domain.FileSpec
			args map[string]string
		}{
			{name: "request tailscale=1 and home_network=1", spec: specDefaultOff, args: map[string]string{"tailscale": "1", "home_network": "1"}},
			{name: "saved home_network=1 with request tailscale=1", spec: specSavedOn, args: map[string]string{"tailscale": "1"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				conflict, err := svc.GetFile(t.Context(), domain.FileRequest{
					Spec:    &tc.spec,
					Request: domain.RequestInfo{Args: tc.args},
				})
				require.Nil(t, conflict)
				require.Error(t, err)
				require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
				require.ErrorContains(t, err, "home-network.js Mihomo cannot combine home_network=1 with native Tailscale")
			})
		}
	})

	t.Run("home_network=0 or missing skips Mihomo", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			args map[string]any
		}{
			{name: "missing", args: map[string]any{}},
			{name: "zero", args: map[string]any{"home_network": "0"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				proc := homeProc(t, tc.args)
				rules := []string{"MATCH,Proxy"}
				spec := baseSpec(t, baseYAML, rules, baseRuleSets, proc)
				base := baseSpec(t, baseYAML, rules, baseRuleSets)

				svc := service.New()
				disabled, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
				require.NoError(t, err)
				original, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &base})
				require.NoError(t, err)
				require.Equal(t, string(original.Content), string(disabled.Content))
			})
		}
	})

	t.Run("rejects disabled dns, rule fake-ip-filter-mode, and missing anchor", func(t *testing.T) {
		proc := homeProc(t, map[string]any{"home_network": "1", "home_cidrs": "192.0.2.0/24", "dns_server": "192.0.2.1"})
		for _, tc := range []struct {
			name   string
			source string
			rules  []string
		}{
			{name: "dns disabled", source: "dns:\n  enable: false\n", rules: []string{"MATCH,Proxy"}},
			{name: "fake-ip-filter-mode rule", source: "dns:\n  enable: true\n  fake-ip-filter-mode: rule\n", rules: []string{"MATCH,Proxy"}},
			{name: "no safe anchor", source: "dns:\n  enable: true\n", rules: []string{"DOMAIN,service.example,DIRECT"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				spec := baseSpec(t, tc.source, tc.rules, nil, proc)
				result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})
				require.Nil(t, result)
				require.Error(t, err)
				require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
			})
		}
	})
}

func TestServiceExampleScriptHomeNetworkShadowrocket(t *testing.T) {
	homeScript := exampleScriptRaw(t, "home-network.js")
	tsScript := communityPresetRawScript(t, "insert-shadowrocket-rules.js")
	baseINI := "[General]\n" +
		"dns-server = https://223.5.5.5/dns-query\n" +
		"skip-proxy = 192.168.0.0/16\n" +
		"tun-excluded-routes = 192.168.0.0/16\n\n" +
		"[Host]\n" +
		"localhost = 127.0.0.1\n"
	baseSpec := func(t *testing.T, source string, procs ...domain.ProcessorSpec) domain.FileSpec {
		t.Helper()
		return domain.FileSpec{
			Name:   "shadowrocket-home-network.conf",
			Kind:   domain.FileKindShadowrocket,
			Source: domain.FileSource{Type: "inline", Content: source},
			Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
				"groups": []map[string]any{
					{"name": "Proxy", "type": "select", "proxies": []string{"PROXY", "DIRECT"}},
				},
				"rules": []string{
					"DOMAIN,user.example,DIRECT",
					"FINAL,Proxy",
				},
			})},
			Processors: procs,
		}
	}
	homeProc := func(t *testing.T, args map[string]any) domain.ProcessorSpec {
		t.Helper()
		return domain.ProcessorSpec{
			Type: "script", Stage: domain.StageFile,
			Params: params(t, map[string]any{"source": inlineScriptSource(homeScript), "args": args}),
		}
	}

	t.Run("SSID based home mode with router coexistence and idempotency", func(t *testing.T) {
		proc := homeProc(t, map[string]any{
			"home_network": "1",
			"home_cidrs":   []string{"192.0.2.0/24", "2001:db8::/64"},
			"wifi_ssids":   []string{"Example WiFi", "Example-5G"},
			"dns_server":   "192.0.2.1",
		})
		spec := baseSpec(t, baseINI, proc)

		svc := service.New()
		first, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		spec.Processors = append(spec.Processors, proc)
		repeated, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		require.Equal(t, string(first.Content), string(repeated.Content))

		model, err := inidoc.ParseModel(first.Content)
		require.NoError(t, err)
		require.Equal(t, []string{
			"dns-server = https://223.5.5.5/dns-query",
			"skip-proxy = 192.168.0.0/16,192.0.2.0/24,2001:db8::/64,100.64.0.0/10,fd7a:115c:a1e0::/48",
			"tun-excluded-routes = 192.168.0.0/16,192.0.2.0/24,2001:db8::/64,100.64.0.0/10,fd7a:115c:a1e0::/48",
			"always-real-ip = lan,*.lan,local,*.local,home.arpa,*.home.arpa,internal,*.internal,ts.net,*.ts.net",
			"",
		}, modelSectionLines(t, model, "General"))
		require.Equal(t, []string{
			"localhost = 127.0.0.1",
			"ssid:Example WiFi = server:192.0.2.1",
			"ssid:Example-5G = server:192.0.2.1",
		}, modelSectionLines(t, model, "Host"))
		require.Equal(t, []string{
			"IP-CIDR,0.0.0.0/8,REJECT,no-resolve",
			"IP-CIDR6,::/128,REJECT,no-resolve",
			"IP-CIDR,192.0.2.0/24,DIRECT,no-resolve",
			"IP-CIDR6,2001:db8::/64,DIRECT,no-resolve",
			"DOMAIN-SUFFIX,ts.net,DIRECT",
			"IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
			"IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve",
			"DOMAIN,user.example,DIRECT",
			"FINAL,Proxy",
		}, modelSectionLines(t, model, "Rule"))
	})

	t.Run("static home mode without wifi_ssids updates General dns-server", func(t *testing.T) {
		proc := homeProc(t, map[string]any{
			"home_network": "1",
			"home_cidrs":   "192.0.2.0/24",
			"dns_server":   "192.0.2.1",
		})
		spec := baseSpec(t, baseINI, proc)

		svc := service.New()
		first, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		spec.Processors = append(spec.Processors, proc)
		repeated, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		require.Equal(t, string(first.Content), string(repeated.Content))

		model, err := inidoc.ParseModel(first.Content)
		require.NoError(t, err)
		require.Contains(t, modelSectionLines(t, model, "General"), "dns-server = 192.0.2.1")
		require.Equal(t, []string{"localhost = 127.0.0.1"}, modelSectionLines(t, model, "Host"))
	})

	t.Run("coexists with native TAILSCALE rules when wifi_ssids is provided", func(t *testing.T) {
		tsProc := orderedRuleProcessor(t, tsScript, "tailscale-native", "Tailscale 原生接管", `[
			"DOMAIN-SUFFIX,ts.net,TAILSCALE",
			"IP-CIDR,100.64.0.0/10,TAILSCALE,no-resolve",
			"IP-CIDR,fd7a:115c:a1e0::/48,TAILSCALE,no-resolve"
		]`)
		proc := homeProc(t, map[string]any{
			"home_network": "1",
			"home_cidrs":   "192.0.2.0/24",
			"wifi_ssids":   "Example WiFi",
			"dns_server":   "192.0.2.1",
		})
		spec := baseSpec(t, baseINI, tsProc, proc)

		svc := service.New()
		first, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		spec.Processors = append(spec.Processors, proc)
		repeated, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		require.Equal(t, string(first.Content), string(repeated.Content))

		model, err := inidoc.ParseModel(first.Content)
		require.NoError(t, err)
		require.Equal(t, []string{
			"dns-server = https://223.5.5.5/dns-query",
			"skip-proxy = 192.168.0.0/16",
			"tun-excluded-routes = 192.168.0.0/16",
			"always-real-ip = lan,*.lan,local,*.local,home.arpa,*.home.arpa,internal,*.internal,ts.net,*.ts.net",
			"",
		}, modelSectionLines(t, model, "General"))
		require.Equal(t, []string{
			"localhost = 127.0.0.1",
			"ssid:Example WiFi = server:192.0.2.1",
		}, modelSectionLines(t, model, "Host"))
		require.Equal(t, []string{
			"IP-CIDR,0.0.0.0/8,REJECT,no-resolve",
			"IP-CIDR6,::/128,REJECT,no-resolve",
			"DOMAIN-SUFFIX,ts.net,TAILSCALE",
			"IP-CIDR,100.64.0.0/10,TAILSCALE,no-resolve",
			"IP-CIDR,fd7a:115c:a1e0::/48,TAILSCALE,no-resolve",
			"DOMAIN,user.example,DIRECT",
			"FINAL,Proxy",
		}, modelSectionLines(t, model, "Rule"))
	})

	t.Run("rejects native TAILSCALE rules without wifi_ssids", func(t *testing.T) {
		tsProc := orderedRuleProcessor(t, tsScript, "tailscale-native", "Tailscale 原生接管", `[
			"DOMAIN-SUFFIX,ts.net,TAILSCALE"
		]`)
		proc := homeProc(t, map[string]any{
			"home_network": "1",
			"home_cidrs":   "192.0.2.0/24",
			"dns_server":   "192.0.2.1",
		})
		spec := baseSpec(t, baseINI, tsProc, proc)
		result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.Nil(t, result)
		require.Error(t, err)
		require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
		require.ErrorContains(t, err, "home-network.js Shadowrocket requires wifi_ssids when native TAILSCALE rules are enabled")
	})

	t.Run("rejects unsafe SSID characters", func(t *testing.T) {
		for _, badSSID := range []string{"Bad=WiFi", "Bad,WiFi", "#Comment", ";Comment", "Trail#", "Trail;"} {
			proc := homeProc(t, map[string]any{
				"home_network": "1",
				"home_cidrs":   "192.0.2.0/24",
				"wifi_ssids":   badSSID,
				"dns_server":   "192.0.2.1",
			})
			spec := baseSpec(t, baseINI, proc)
			result, err := service.New().GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.Nil(t, result, "ssid=%q", badSSID)
			require.Error(t, err, "ssid=%q", badSSID)
			require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "ssid=%q got %v", badSSID, err)
		}
	})

	t.Run("home_network=0 or missing skips Shadowrocket", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			args map[string]any
		}{
			{name: "missing", args: map[string]any{}},
			{name: "zero", args: map[string]any{"home_network": "0"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				proc := homeProc(t, tc.args)
				spec := baseSpec(t, baseINI, proc)
				base := baseSpec(t, baseINI)

				svc := service.New()
				disabled, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
				require.NoError(t, err)
				original, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &base})
				require.NoError(t, err)
				require.Equal(t, string(original.Content), string(disabled.Content))
			})
		}
	})
}

func TestServiceExampleScriptHomeNetworkSwitchAndInvalidArguments(t *testing.T) {
	svc := service.New()
	baseSpec := homeNetworkExampleSpec(t, map[string]any{})
	baseSpec.Processors = nil
	original, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &baseSpec})
	require.NoError(t, err)

	for _, tc := range []struct {
		name    string
		saved   any
		request string
		enabled bool
	}{
		{name: "missing"},
		{name: "string zero", saved: "0"},
		{name: "numeric one", saved: 1},
		{name: "boolean true", saved: true},
		{name: "request enables", saved: "0", request: "1", enabled: true},
		{name: "request disables", saved: "1", request: "0"},
	} {
		t.Run("switch/"+tc.name, func(t *testing.T) {
			args := map[string]any{"home_cidrs": "192.0.2.0/24", "dns_server": "192.0.2.1"}
			if tc.saved != nil {
				args["home_network"] = tc.saved
			}
			if !tc.enabled {
				args["home_cidrs"] = "invalid CIDR"
				args["dns_server"] = 42
				args["wifi_ssids"] = false
			}
			spec := homeNetworkExampleSpec(t, args)
			req := domain.FileRequest{Spec: &spec}
			if tc.request != "" {
				req.Request.Args = map[string]string{"home_network": tc.request}
			}
			result, err := svc.GetFile(t.Context(), req)
			require.NoError(t, err)
			if !tc.enabled {
				require.JSONEq(t, string(original.Content), string(result.Content))
				return
			}
			doc := decodeSingBoxCommunityPresetResult(t, result.Content)
			dns := requireStringMap(t, doc["dns"])
			server := requireStringMapWithField(t, requireAnySlice(t, dns["servers"]), "tag", "dns-home")
			require.Equal(t, "192.0.2.1", server["server"])
		})
	}

	for name, invalid := range map[string]map[string]any{
		"missing CIDRs":        {"home_cidrs": nil},
		"empty CIDRs":          {"home_cidrs": []string{}},
		"invalid IPv4 prefix":  {"home_cidrs": "192.0.2.0/33"},
		"invalid IPv6 prefix":  {"home_cidrs": "2001:db8::/129"},
		"invalid CIDR address": {"home_cidrs": "192.0.2.999/24"},
		"invalid CIDR type":    {"home_cidrs": 24},
		"invalid JSON array":   {"home_cidrs": `["192.0.2.0/24"`},
		"invalid Wi-Fi type":   {"wifi_ssids": 1},
		"invalid Wi-Fi member": {"wifi_ssids": []any{"Example-WiFi", false}},
		"invalid rule_sets":    {"rule_sets": 1},
		"missing DNS":          {"dns_server": nil},
		"empty DNS":            {"dns_server": " "},
		"hostname DNS":         {"dns_server": "dns.example"},
		"invalid IPv4 DNS":     {"dns_server": "256.0.2.1"},
		"invalid IPv6 DNS":     {"dns_server": "2001:::1"},
	} {
		t.Run(name, func(t *testing.T) {
			args := map[string]any{"home_network": "1", "home_cidrs": "192.0.2.0/24", "dns_server": "192.0.2.1"}
			for key, value := range invalid {
				args[key] = value
			}
			spec := homeNetworkExampleSpec(t, args)
			result, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
			require.Error(t, err)
			require.Nil(t, result)
			require.True(t, domain.IsCode(err, domain.CodeScriptRuntime), "got %v", err)
		})
	}
	t.Run("unsupported file kind skipped when disabled", func(t *testing.T) {
		spec := homeNetworkExampleSpec(t, map[string]any{"home_cidrs": "invalid", "dns_server": 42})
		spec.Kind, spec.Config = domain.FileKindStatic, nil
		result, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.NoError(t, err)
		require.Equal(t, spec.Source.Content, string(result.Content))
	})
	t.Run("unsupported file kind", func(t *testing.T) {
		spec := homeNetworkExampleSpec(t, map[string]any{"home_network": "1", "home_cidrs": "192.0.2.0/24", "dns_server": "192.0.2.1"})
		spec.Kind, spec.Config = domain.FileKindStatic, nil
		result, err := svc.GetFile(t.Context(), domain.FileRequest{Spec: &spec})
		require.Nil(t, result)
		require.ErrorContains(t, err, "home-network.js does not support file kind: static")
	})
}

func homeNetworkExampleSpec(t *testing.T, args map[string]any) domain.FileSpec {
	t.Helper()
	return domain.FileSpec{
		Name: "home-network-example.json",
		Kind: domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: `{
			"dns": {
				"servers":[{"type":"local","tag":"custom-hosts"},{"type":"local","tag":"dns-local"},{"type":"fakeip","tag":"dns-fakeip","inet4_range":"198.18.0.0/15"}],
				"rules":[
					{"domain":["known.example"],"action":"route","server":"custom-hosts"},
					{"preferred_by":["dns-local"],"action":"route","server":"dns-local"},
					{"domain_regex":["^[^.]+$"],"action":"route","server":"dns-local"},
					{"query_type":["A","AAAA"],"action":"route","server":"dns-fakeip"}
				]
			},
			"inbounds":[{"type":"tun","tag":"tun-in","address":["172.19.0.1/30"],"route_exclude_address":["192.0.2.0/24"]}],
			"route":{
				"rules":[
					{"inbound":["mixed-in"],"source_ip_cidr":["203.0.113.0/24"],"action":"reject"},
					{"action":"sniff"},
					{"domain_regex":["^[^.]+$"],"action":"resolve","server":"dns-local"},
					{"protocol":"dns","action":"hijack-dns"},
					{"clash_mode":"global","outbound":"direct"}
				]
			}
		}`},
		Config: &domain.FileConfig{Settings: completeTypedSettings(t, map[string]any{
			"rule_sets": []map[string]any{
				{"type": "inline", "tag": "private", "rules": []any{}},
				{"type": "inline", "tag": "cn", "rules": []any{}},
			},
			"rules": []any{map[string]any{"rule_set": []string{"private"}, "outbound": "direct"}},
		})},
		Processors: []domain.ProcessorSpec{{
			Type: "script", Stage: domain.StageFile,
			Params: params(t, map[string]any{"source": inlineScriptSource(exampleScriptRaw(t, "home-network.js")), "args": args}),
		}},
	}
}

func assertHomeNetworkCondition(t *testing.T, value any, wantSSIDs, wantCIDRs []string) {
	t.Helper()
	home := requireStringMap(t, value)
	require.Equal(t, "logical", home["type"])
	require.Equal(t, "or", home["mode"])
	conditions := requireAnySlice(t, home["rules"])
	expectedLen := len(wantCIDRs) + 2
	if len(wantSSIDs) > 0 {
		expectedLen++
	}
	require.Len(t, conditions, expectedLen)

	allConditions := append([]any{home}, conditions...)
	if len(wantSSIDs) > 0 {
		wantSSIDAny := make([]any, len(wantSSIDs))
		for i, ssid := range wantSSIDs {
			wantSSIDAny[i] = ssid
		}
		require.Equal(t, wantSSIDAny, requireStringMap(t, conditions[0])["wifi_ssid"])
		conditions = conditions[1:]
	}
	wantCIDRAny := make([]any, len(wantCIDRs))
	for i, cidr := range wantCIDRs {
		wantCIDRAny[i] = cidr
		require.Equal(t, []any{cidr}, requireStringMap(t, conditions[i])["default_interface_address"])
	}
	require.Equal(t, map[string]any{"wifi": wantCIDRAny}, requireStringMap(t, conditions[len(wantCIDRs)])["network_interface_address"])
	require.Equal(t, map[string]any{"ethernet": wantCIDRAny}, requireStringMap(t, conditions[len(wantCIDRs)+1])["network_interface_address"])
	for _, condition := range allConditions {
		for _, field := range []string{"action", "server", "outbound"} {
			require.NotContains(t, condition, field, "nested conditions must be accepted by sing-box v1.14.4")
		}
	}
}
