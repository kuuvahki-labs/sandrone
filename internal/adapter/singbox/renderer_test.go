package singbox_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/jsonnodes"
	"github.com/kuuvahki-labs/sandrone/internal/adapter/mihomo"
	"github.com/kuuvahki-labs/sandrone/internal/adapter/shared"
	"github.com/kuuvahki-labs/sandrone/internal/adapter/singbox"
	uriadapter "github.com/kuuvahki-labs/sandrone/internal/adapter/uri"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

const echConfigFixture = "AEH+DQA9AAAgACAJAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEAAEAAQAOcHVibGljLmV4YW1wbGUAAA=="

func TestRenderSingBoxTransportAndWireGuard(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name:     "grpc",
			Type:     domain.NodeTypeTrojan,
			Server:   "example.com",
			Port:     443,
			Password: "secret",
			Transport: &domain.TransportOptions{
				Type:        "grpc",
				ServiceName: "mysvc",
			},
			Multiplex: &domain.MultiplexOptions{Enabled: true, MaxConnections: 4},
		},
		{
			Name:   "wg",
			Type:   domain.NodeTypeWireGuard,
			Server: "wg.example.com",
			Port:   51820,
			WireGuard: &domain.WireGuardOptions{
				PrivateKey: "private",
				Address:    []string{"10.0.0.2/32"},
				Peers: []domain.WireGuardPeer{{
					Server:       "wg.example.com",
					Port:         51820,
					PublicKey:    "public",
					PreSharedKey: "psk",
					AllowedIPs:   []string{"0.0.0.0/0"},
				}},
				MTU: 1408,
			},
		},
	}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if report.SuccessCount != 2 {
		t.Fatalf("unexpected report: %#v", report)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	outbounds := doc["outbounds"].([]any)
	if outbounds[0].(map[string]any)["transport"] == nil {
		t.Fatalf("missing transport: %#v", outbounds[0])
	}
	endpoints := doc["endpoints"].([]any)
	if endpoints[0].(map[string]any)["type"] != "wireguard" {
		t.Fatalf("unexpected endpoint: %#v", endpoints[0])
	}
}

func TestRenderSingBoxSkipsNonCanonicalNetwork(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name: "valid", Type: domain.NodeTypeTrojan, Server: "example.com", Port: 443,
			Password: "secret", Network: "tcp", TLS: &domain.TLSOptions{Enabled: true},
		},
		{
			Name: "invalid", Type: domain.NodeTypeTrojan, Server: "example.org", Port: 443,
			Password: "secret", Network: "ws", TLS: &domain.TLSOptions{Enabled: true},
			Transport: &domain.TransportOptions{Type: "websocket", Path: "/ws"},
		},
	}

	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if report.SuccessCount != 1 || len(report.Warnings) != 1 || report.Warnings[0].Code != "render_node_skipped" {
		t.Fatalf("unexpected report: %#v", report)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	outbounds := doc["outbounds"].([]any)
	if len(outbounds) != 1 || outbounds[0].(map[string]any)["network"] != "tcp" {
		t.Fatalf("unexpected outbounds: %#v", outbounds)
	}
}

func TestRenderSingBoxMapsDisabledPacketEncodingAndRejectsUnknownValue(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name: "vless-none", Type: domain.NodeTypeVLESS, Server: "vless.example", Port: 443,
			UUID: "11111111-1111-1111-1111-111111111111", PacketEncoding: "none",
		},
		{
			Name: "vmess-xudp", Type: domain.NodeTypeVMess, Server: "vmess.example", Port: 443,
			UUID: "22222222-2222-2222-2222-222222222222", Cipher: "auto", PacketEncoding: "XUDP",
		},
		{
			Name: "vless-unknown", Type: domain.NodeTypeVLESS, Server: "invalid.example", Port: 443,
			UUID: "33333333-3333-3333-3333-333333333333", PacketEncoding: "future",
		},
	}

	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{})

	require.NoError(t, err)
	require.Equal(t, 2, report.SuccessCount)
	require.Len(t, report.Warnings, 1)
	require.Equal(t, "render_node_skipped", report.Warnings[0].Code)
	require.Equal(t, "vless-unknown", report.Warnings[0].Node)
	require.Contains(t, report.Warnings[0].Message, `unsupported sing-box packet_encoding "future"`)
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(out, &doc))
	require.Len(t, doc.Outbounds, 2)
	packetEncoding, exists := doc.Outbounds[0]["packet_encoding"]
	require.True(t, exists)
	require.Equal(t, "", packetEncoding)
	require.Equal(t, "xudp", doc.Outbounds[1]["packet_encoding"])
}

func TestRenderSingBoxHysteriaFromOfficialURIUsesCanonicalObfsPassword(t *testing.T) {
	nodes, _, err := uriadapter.NewParser().Parse(context.Background(), []byte(
		"hysteria://hy.example.com:8443?protocol=wechat-video&auth=secret&upmbps=100&downmbps=200&obfs=xplus&obfsParam=obfs-pass#hy",
	))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), nodes, domain.RenderOptions{})

	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(report.Warnings) != 1 || report.Warnings[0].Field != "hysteria.protocol" {
		t.Fatalf("expected protocol lossy warning: %#v", report.Warnings)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	outbounds := doc["outbounds"].([]any)
	outbound := outbounds[0].(map[string]any)
	if outbound["obfs"] != "obfs-pass" {
		t.Fatalf("unexpected obfs password: %#v", outbound)
	}
	if _, ok := outbound["protocol"]; ok {
		t.Fatalf("unexpected protocol field: %#v", outbound)
	}
}

func TestRenderSingBoxHysteriaMigratesLegacyJSONObfsPassword(t *testing.T) {
	nodes, _, err := jsonnodes.NewParser().Parse(context.Background(), []byte(`[{"name":"hy","type":"hysteria","server":"hy.example.com","port":8443,"tls":{"enabled":true},"hysteria":{"auth_str":"secret","obfs":"legacy-password","up_mbps":20,"down_mbps":100}}]`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), nodes, domain.RenderOptions{})

	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if report.SuccessCount != 1 || !strings.Contains(string(out), `"obfs": "legacy-password"`) {
		t.Fatalf("unexpected output/report: %s %#v", out, report)
	}
}

func TestRenderSingBoxHysteriaBandwidthSkipsDirectOverBoundMbps(t *testing.T) {
	max := shared.MaxHysteriaMbps()
	if max == int(^uint(0)>>1) {
		t.Skip("max+1 is not representable as int on this platform")
	}
	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{
		{
			Name: "over", Type: domain.NodeTypeHysteria, Server: "over.example", Port: 8443,
			TLS:      &domain.TLSOptions{Enabled: true},
			Hysteria: &domain.HysteriaOptions{UpMbps: max + 1, DownMbps: max},
		},
		{Name: "valid", Type: domain.NodeTypeHTTP, Server: "valid.example", Port: 8080},
	}, domain.RenderOptions{Format: "sing-box-outbounds"})

	require.NoError(t, err)
	require.Equal(t, 1, report.SuccessCount)
	require.Len(t, report.Warnings, 1)
	require.Equal(t, "over", report.Warnings[0].Node)
	require.NotContains(t, string(out), "over.example")
}

func TestRenderSingBoxDialerTFO(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name:     "hy2",
			Type:     domain.NodeTypeHysteria2,
			Server:   "example.com",
			Port:     8443,
			Password: "secret",
			Dialer:   &domain.DialerOptions{TFO: true},
			TLS:      &domain.TLSOptions{Enabled: true},
		},
		{
			Name:   "wg",
			Type:   domain.NodeTypeWireGuard,
			Server: "wg.example.com",
			Port:   51820,
			Dialer: &domain.DialerOptions{TFO: true},
			WireGuard: &domain.WireGuardOptions{
				PrivateKey: "private",
				Address:    []string{"10.0.0.2/32"},
				Peers: []domain.WireGuardPeer{{
					Server:       "wg.example.com",
					Port:         51820,
					PublicKey:    "public",
					PreSharedKey: "psk",
					AllowedIPs:   []string{"0.0.0.0/0"},
				}},
			},
		},
	}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if report.SuccessCount != 2 {
		t.Fatalf("unexpected report: %#v", report)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	outbounds := doc["outbounds"].([]any)
	if outbounds[0].(map[string]any)["tcp_fast_open"] != true {
		t.Fatalf("unexpected hysteria2 outbound: %#v", outbounds[0])
	}
	endpoint := doc["endpoints"].([]any)[0].(map[string]any)
	if endpoint["tcp_fast_open"] != true {
		t.Fatalf("unexpected wireguard endpoint: %#v", endpoint)
	}
}

func TestRenderSingBoxUDPRelayMapsDefaultsAndDisable(t *testing.T) {
	r := singbox.NewRenderer()
	udpOn := true
	udpOff := false
	out, report, err := r.RenderWithReport(context.Background(), []domain.NodeIR{
		{
			Name:     "ss-on",
			Type:     domain.NodeTypeShadowsocks,
			Server:   "example.com",
			Port:     8388,
			Cipher:   "aes-128-gcm",
			Password: "secret",
			Dialer:   &domain.DialerOptions{UDPRelay: &udpOn},
		},
		{
			Name:     "ss-off",
			Type:     domain.NodeTypeShadowsocks,
			Server:   "example.org",
			Port:     8388,
			Cipher:   "aes-128-gcm",
			Password: "secret",
			Dialer:   &domain.DialerOptions{UDPRelay: &udpOff},
		},
	}, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("unexpected udp relay warning: %#v", report.Warnings)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	outbounds := doc["outbounds"].([]any)
	udpOnOutbound := outbounds[0].(map[string]any)
	if udpOnOutbound["network"] != nil {
		t.Fatalf("udp relay true must not be rendered as sing-box network: %#v", udpOnOutbound)
	}
	udpOffOutbound := outbounds[1].(map[string]any)
	if udpOffOutbound["network"] != "tcp" {
		t.Fatalf("udp relay false should disable UDP with network tcp: %#v", udpOffOutbound)
	}
}

func TestRenderSingBoxSSPluginAndUDPOverTCP(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:          "ss",
		Type:          domain.NodeTypeShadowsocks,
		Server:        "example.com",
		Port:          8388,
		Cipher:        "aes-128-gcm",
		Password:      "secret",
		Plugin:        "obfs-local",
		PluginOptions: map[string]any{"raw": "mode=tls"},
		UDPOverTCP:    &domain.UDPOverTCPOptions{Enabled: true, Version: 2},
		Multiplex:     &domain.MultiplexOptions{Enabled: true, MaxStreams: 8, Padding: true},
	}}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if report.SuccessCount != 1 {
		t.Fatalf("report: %#v", report)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	ob := doc["outbounds"].([]any)[0].(map[string]any)
	if ob["plugin"] != "obfs-local" {
		t.Fatalf("unexpected plugin: %#v", ob["plugin"])
	}
	if ob["plugin_opts"] != "obfs=tls" {
		t.Fatalf("unexpected plugin_opts: %#v", ob["plugin_opts"])
	}
	udp := ob["udp_over_tcp"].(map[string]any)
	if udp["version"] != float64(2) {
		t.Fatalf("unexpected udp_over_tcp: %#v", udp)
	}
}

func TestRenderSingBoxSSSIP002SimpleObfsPlugin(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:          "ss-plugin",
		Type:          domain.NodeTypeShadowsocks,
		Server:        "example.com",
		Port:          8388,
		Cipher:        "aes-256-gcm",
		Password:      "p@ss",
		Plugin:        "obfs",
		PluginOptions: map[string]any{"raw": "obfs=http;obfs-host=cdn.example.com"},
	}}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %#v", report.Warnings)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	ob := doc["outbounds"].([]any)[0].(map[string]any)
	if ob["plugin"] != "obfs-local" {
		t.Fatalf("unexpected plugin: %#v", ob)
	}
	if ob["plugin_opts"] != "obfs=http;obfs-host=cdn.example.com" {
		t.Fatalf("unexpected plugin_opts: %#v", ob)
	}
}

func TestRenderSingBoxSSV2RayPluginNormalizesMihomoOptions(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:     "ss-v2ray-plugin",
		Type:     domain.NodeTypeShadowsocks,
		Server:   "example.com",
		Port:     8388,
		Cipher:   "aes-256-gcm",
		Password: "secret",
		Plugin:   "v2ray-plugin",
		PluginOptions: map[string]any{
			"mode":             "websocket",
			"host":             "cdn.example.com",
			"path":             "/ws",
			"tls":              true,
			"mux":              true,
			"skip-cert-verify": false,
		},
	}}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	require.NoError(t, err)
	require.Equal(t, 1, report.SuccessCount)
	require.Empty(t, report.Warnings)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(out, &doc))
	ob := doc["outbounds"].([]any)[0].(map[string]any)
	require.Equal(t, "v2ray-plugin", ob["plugin"])
	require.Equal(t, "host=cdn.example.com;mode=websocket;mux=1;path=/ws;tls=true", ob["plugin_opts"])
}

func TestRenderSingBoxSkipsV2RayPluginInsecureTLS(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name: "insecure", Type: domain.NodeTypeShadowsocks, Server: "insecure.example.com", Port: 8388,
			Cipher: "aes-256-gcm", Password: "secret", Plugin: "v2ray-plugin",
			PluginOptions: map[string]any{"mode": "websocket", "tls": true, "skip-cert-verify": true},
		},
		{Name: "neighbor", Type: domain.NodeTypeShadowsocks, Server: "neighbor.example.com", Port: 8388, Cipher: "aes-256-gcm", Password: "secret"},
	}

	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	require.NoError(t, err)
	require.Equal(t, 1, report.SuccessCount)
	require.Len(t, report.Warnings, 1)
	require.Equal(t, "render_node_skipped", report.Warnings[0].Code)
	require.Equal(t, "insecure", report.Warnings[0].Node)
	require.Contains(t, report.Warnings[0].Message, "skip-cert-verify")
	require.Contains(t, string(out), "neighbor")
	require.NotContains(t, string(out), "insecure.example.com")
}

func TestRenderSingBoxSkipsUnsupportedVLESSEncryption(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name:       "vless",
			Type:       domain.NodeTypeVLESS,
			Server:     "example.com",
			Port:       443,
			UUID:       "11111111-1111-1111-1111-111111111111",
			Encryption: "custom",
		},
		{Name: "valid", Type: domain.NodeTypeHTTP, Server: "valid.example", Port: 8080},
	}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	require.NoError(t, err)
	require.Equal(t, 1, report.SuccessCount)
	require.Len(t, report.Warnings, 1)
	require.Equal(t, "render_node_skipped", report.Warnings[0].Code)
	require.Equal(t, "vless", report.Warnings[0].Node)
	require.Contains(t, report.Warnings[0].Message, "non-default encryption")
	require.NotContains(t, string(out), `"type": "vless"`)
	require.Contains(t, string(out), `"tag": "valid"`)
}

func TestRenderSingBoxLossWarningsCoveredByCapability(t *testing.T) {
	r := singbox.NewRenderer()
	_, report, err := r.RenderWithReport(context.Background(), []domain.NodeIR{
		{
			Name:       "vless",
			Type:       domain.NodeTypeVLESS,
			Server:     "example.com",
			Port:       443,
			UUID:       "11111111-1111-1111-1111-111111111111",
			Encryption: "custom",
			TLS:        &domain.TLSOptions{Enabled: true, Fingerprint: "cert-pin"},
		},
		{
			Name:     "tuic",
			Type:     domain.NodeTypeTUIC,
			Server:   "example.com",
			Port:     443,
			Token:    "legacy-token",
			Password: "secret",
			TLS:      &domain.TLSOptions{Enabled: true},
			TUIC: &domain.TUICOptions{
				ReduceRTT:            true,
				UDPOverStreamVersion: 2,
			},
		},
	}, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	lossy := capabilityLossyFields(singbox.NewRenderer().RenderCapabilities()[0])
	for _, warning := range report.Warnings {
		if warning.Code != "render_lossy_field" {
			continue
		}
		if !lossy[warning.Field] {
			t.Fatalf("warning field %q not declared in capability lossy list: %#v", warning.Field, report.Warnings)
		}
	}
}

func TestRenderSingBoxTLSFingerprintSplit(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name:       "client-only",
			Type:       domain.NodeTypeVLESS,
			Server:     "example.com",
			Port:       443,
			UUID:       "11111111-1111-1111-1111-111111111111",
			Encryption: "none",
			TLS:        &domain.TLSOptions{Enabled: true, ClientFingerprint: "chrome"},
		},
		{
			Name:       "cert-only",
			Type:       domain.NodeTypeVLESS,
			Server:     "example.com",
			Port:       443,
			UUID:       "11111111-1111-1111-1111-111111111112",
			Encryption: "none",
			TLS:        &domain.TLSOptions{Enabled: true, Fingerprint: "cert-pin"},
		},
	}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(report.Warnings) != 1 || report.Warnings[0].Field != "tls.fingerprint" {
		t.Fatalf("expected certificate fingerprint warning: %#v", report.Warnings)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	outbounds := doc["outbounds"].([]any)
	clientTLS := outbounds[0].(map[string]any)["tls"].(map[string]any)
	utls := clientTLS["utls"].(map[string]any)
	if utls["fingerprint"] != "chrome" {
		t.Fatalf("unexpected utls: %#v", utls)
	}
	certTLS := outbounds[1].(map[string]any)["tls"].(map[string]any)
	if certTLS["utls"] != nil {
		t.Fatalf("unexpected utls for certificate fingerprint: %#v", certTLS)
	}
	if certTLS["certificate_public_key_sha256"] != nil {
		t.Fatalf("unexpected certificate pinning render: %#v", certTLS)
	}
}

func TestRenderSingBoxQUICOmitsUTLSClientFingerprint(t *testing.T) {
	node := domain.NodeIR{
		Name: "hy2", Type: domain.NodeTypeHysteria2, Server: "example.com", Port: 443,
		Password: "secret",
		TLS:      &domain.TLSOptions{Enabled: true, ServerName: "example.com", ClientFingerprint: "chrome"},
	}

	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{node}, domain.RenderOptions{Format: "sing-box-outbounds"})

	require.NoError(t, err)
	require.Equal(t, 1, report.SuccessCount)
	require.Len(t, report.Warnings, 1)
	require.Equal(t, "render_lossy_field", report.Warnings[0].Code)
	require.Equal(t, "tls.client_fingerprint", report.Warnings[0].Field)
	var document struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(out, &document))
	require.Len(t, document.Outbounds, 1)
	tls := document.Outbounds[0]["tls"].(map[string]any)
	require.NotContains(t, tls, "utls")
}

func TestRenderSingBoxHysteriaQUIC(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:   "hy",
		Type:   domain.NodeTypeHysteria,
		Server: "example.com",
		Port:   8443,
		TLS:    &domain.TLSOptions{Enabled: true},
		Hysteria: &domain.HysteriaOptions{
			AuthString: "secret",
			QUIC:       &domain.HysteriaQUICOptions{Unknown: map[string]jsontext.Value{"init_stream_receive_window": jsontext.Value("8388608")}},
			UpMbps:     20,
			DownMbps:   100,
		},
	}}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(string(out), "init_stream_receive_window") {
		t.Fatalf("unexpected quic field: %s", out)
	}
	if len(report.Warnings) != 1 || report.Warnings[0].Field != "hysteria.quic" {
		t.Fatalf("expected quic lossy warning: %#v", report.Warnings)
	}
}

func TestRenderSingBoxHysteriaWarnsWhenProtocolCannotBeRepresented(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:   "hy",
		Type:   domain.NodeTypeHysteria,
		Server: "example.com",
		Port:   8443,
		TLS:    &domain.TLSOptions{Enabled: true},
		Hysteria: &domain.HysteriaOptions{
			Protocol:   "wechat-video",
			AuthString: "secret",
			UpMbps:     20,
			DownMbps:   100,
		},
	}}

	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})

	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(string(out), "wechat-video") {
		t.Fatalf("unexpected hysteria protocol field: %s", out)
	}
	if len(report.Warnings) != 1 || report.Warnings[0].Field != "hysteria.protocol" {
		t.Fatalf("expected protocol lossy warning: %#v", report.Warnings)
	}
}

func TestRenderSingBoxWireGuardReserved(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:   "wg",
		Type:   domain.NodeTypeWireGuard,
		Server: "wg.example.com",
		Port:   51820,
		WireGuard: &domain.WireGuardOptions{
			PrivateKey: "private",
			Address:    []string{"10.0.0.2/32"},
			Peers: []domain.WireGuardPeer{{
				Server:       "wg.example.com",
				Port:         51820,
				PublicKey:    "public",
				PreSharedKey: "psk",
				AllowedIPs:   []string{"0.0.0.0/0"},
				Reserved:     []uint8{1, 2, 3},
			}},
		},
	}}
	out, _, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	ep := doc["endpoints"].([]any)[0].(map[string]any)
	peers := ep["peers"].([]any)
	if peers[0].(map[string]any)["reserved"] == nil {
		t.Fatalf("missing reserved: %#v", peers[0])
	}
}

func TestRenderSingBoxRenderWrapper(t *testing.T) {
	r := singbox.NewRenderer()
	out, err := r.Render(context.Background(), allProtocolNodes()[:1], domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("empty output")
	}
}

func TestRenderSingBoxHTTPTransport(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:   "http",
		Type:   domain.NodeTypeVMess,
		Server: "example.com",
		Port:   443,
		UUID:   "11111111-1111-1111-1111-111111111111",
		Transport: &domain.TransportOptions{
			Type:    "http",
			Method:  "GET",
			Path:    "/api",
			Hosts:   []string{"h1.example.com"},
			Headers: map[string]string{"User-Agent": "curl"},
		},
	}}
	out, _, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	ob := doc["outbounds"].([]any)[0].(map[string]any)
	if ob["transport"] == nil {
		t.Fatalf("missing transport: %#v", ob)
	}
}

func TestRenderSingBoxAllProtocols(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := allProtocolNodes()
	nodes[4].Hysteria.Up = ""
	nodes[4].Hysteria.Down = ""
	nodes[4].Hysteria.UpMbps = 20
	nodes[4].Hysteria.DownMbps = 100
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if report.SuccessCount != 10 {
		t.Fatalf("unexpected report: %#v", report)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(doc["outbounds"].([]any)) != 9 {
		t.Fatalf("unexpected outbounds: %#v", doc["outbounds"])
	}
	if len(doc["endpoints"].([]any)) != 1 {
		t.Fatalf("unexpected endpoints: %#v", doc["endpoints"])
	}
}

func TestRenderSingBoxSkipsBadNodeWithWarning(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name:   "vless",
			Type:   domain.NodeTypeVLESS,
			Server: "vless.example.com",
			Port:   443,
			UUID:   "11111111-1111-1111-1111-111111111111",
		},
		{
			Name:  "bad-mieru",
			Type:  domain.NodeTypeMieru,
			Mieru: &domain.MieruOptions{Transport: "tcp"},
		},
	}

	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if report.SuccessCount != 1 {
		t.Fatalf("unexpected report: %#v", report)
	}
	if len(report.Warnings) != 1 || report.Warnings[0].Code != "render_node_skipped" {
		t.Fatalf("expected skipped-node warning: %#v", report.Warnings)
	}
	warning := report.Warnings[0]
	if warning.Node != "bad-mieru" || warning.Target != "sing-box-outbounds" {
		t.Fatalf("unexpected skipped warning identity: %#v", warning)
	}
	if warning.NodeContext == nil || warning.NodeContext.Type != domain.NodeTypeMieru {
		t.Fatalf("missing skipped warning context: %#v", warning)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	outbounds := doc["outbounds"].([]any)
	if len(outbounds) != 1 || outbounds[0].(map[string]any)["tag"] != "vless" {
		t.Fatalf("unexpected outbounds: %#v", outbounds)
	}
}

func TestRenderSingBoxOmitsDisabledTLSOptions(t *testing.T) {
	out, _, err := singbox.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{{
		Name:   "vless",
		Type:   domain.NodeTypeVLESS,
		Server: "example.com",
		Port:   443,
		UUID:   "11111111-1111-1111-1111-111111111111",
		TLS: &domain.TLSOptions{
			ServerName:         "sni.example.com",
			InsecureSkipVerify: true,
		},
	}}, domain.RenderOptions{Format: "sing-box-outbounds"})
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(out, &doc))
	outbound := doc["outbounds"].([]any)[0].(map[string]any)
	require.NotContains(t, outbound, "tls")
}

func TestRenderSingBoxRejectsRequiredTLSProtocolsWithoutEnabledTLS(t *testing.T) {
	protocols := []struct {
		name string
		node domain.NodeIR
	}{
		{
			name: "hysteria",
			node: domain.NodeIR{
				Name: "hysteria", Type: domain.NodeTypeHysteria, Server: "example.com", Port: 443,
				Hysteria: &domain.HysteriaOptions{AuthString: "secret", UpMbps: 20, DownMbps: 100},
			},
		},
		{
			name: "hysteria2",
			node: domain.NodeIR{
				Name: "hysteria2", Type: domain.NodeTypeHysteria2, Server: "example.com", Port: 443,
				Password: "secret",
			},
		},
		{
			name: "tuic",
			node: domain.NodeIR{
				Name: "tuic", Type: domain.NodeTypeTUIC, Server: "example.com", Port: 443,
				UUID: "11111111-1111-1111-1111-111111111111", Password: "secret",
			},
		},
	}
	tlsOptions := []struct {
		name string
		tls  *domain.TLSOptions
	}{
		{name: "missing"},
		{name: "disabled", tls: &domain.TLSOptions{ServerName: "sni.example.com", InsecureSkipVerify: true}},
	}

	for _, protocol := range protocols {
		for _, tlsOption := range tlsOptions {
			t.Run(protocol.name+"/"+tlsOption.name, func(t *testing.T) {
				node := protocol.node
				node.TLS = tlsOption.tls

				out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{node}, domain.RenderOptions{Format: "sing-box-outbounds"})

				require.Error(t, err)
				require.True(t, domain.IsCode(err, domain.CodeRenderFailed), "unexpected error: %v", err)
				require.Empty(t, out)
				require.Zero(t, report.SuccessCount)
				require.Len(t, report.Warnings, 1)
				require.Equal(t, "render_node_skipped", report.Warnings[0].Code)
			})
		}
	}
}

func TestRenderSingBoxTLSFullOptions(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:   "vless",
		Type:   domain.NodeTypeVLESS,
		Server: "example.com",
		Port:   443,
		UUID:   "11111111-1111-1111-1111-111111111111",
		TLS: &domain.TLSOptions{
			Enabled:            true,
			DisableSNI:         true,
			ServerName:         "sni.example.com",
			InsecureSkipVerify: true,
			ALPN:               []string{"h2", "http/1.1"},
			ClientFingerprint:  "chrome",
			ECH: &domain.ECHOptions{
				Enabled:         true,
				Config:          []string{echConfigFixture},
				QueryServerName: "ech.example.com",
			},
			Reality: &domain.RealityOptions{PublicKey: "public", ShortID: "abcd"},
		},
	}}
	out, _, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	tls := doc["outbounds"].([]any)[0].(map[string]any)["tls"].(map[string]any)
	if tls["enabled"] != true || tls["disable_sni"] != true || tls["server_name"] != "sni.example.com" || tls["insecure"] != true {
		t.Fatalf("unexpected tls: %#v", tls)
	}
	if tls["alpn"].([]any)[0] != "h2" {
		t.Fatalf("unexpected alpn: %#v", tls["alpn"])
	}
	if tls["utls"].(map[string]any)["fingerprint"] != "chrome" {
		t.Fatalf("unexpected utls: %#v", tls["utls"])
	}
	ech := tls["ech"].(map[string]any)
	if ech["enabled"] != true || ech["query_server_name"] != "ech.example.com" {
		t.Fatalf("unexpected ech: %#v", ech)
	}
	reality := tls["reality"].(map[string]any)
	if reality["public_key"] != "public" || reality["short_id"] != "abcd" {
		t.Fatalf("unexpected reality: %#v", reality)
	}
}

func TestRenderSingBoxReportsLossForCustomECHDNSTransport(t *testing.T) {
	nodes := []domain.NodeIR{
		{Name: "valid", Type: domain.NodeTypeHTTP, Server: "valid.example", Port: 8080},
		{
			Name: "ech", Type: domain.NodeTypeVLESS, Server: "ech.example", Port: 443,
			UUID: "11111111-1111-1111-1111-111111111111", Encryption: "none",
			TLS: &domain.TLSOptions{Enabled: true, ECH: &domain.ECHOptions{
				Enabled: true, QueryServerName: "ip.gs", DNS: "udp://8.8.8.8",
			}},
		},
	}

	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})

	require.NoError(t, err)
	require.Equal(t, 2, report.SuccessCount)
	require.Len(t, report.Warnings, 1)
	require.Equal(t, "render_lossy_field", report.Warnings[0].Code)
	require.Equal(t, "tls.ech.dns", report.Warnings[0].Field)
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(out, &doc))
	require.Len(t, doc.Outbounds, 2)
	require.Equal(t, "valid", doc.Outbounds[0]["tag"])
	require.Equal(t, "ech", doc.Outbounds[1]["tag"])
	ech := doc.Outbounds[1]["tls"].(map[string]any)["ech"].(map[string]any)
	require.Equal(t, true, ech["enabled"])
	require.Equal(t, "ip.gs", ech["query_server_name"])
	require.NotContains(t, ech, "dns")
}

func TestRenderSingBoxClientFingerprintCompatibility(t *testing.T) {
	tests := []struct {
		name            string
		fingerprint     string
		reality         bool
		wantFingerprint string
		wantLossy       bool
	}{
		{name: "mihomo chrome120 maps to chrome", fingerprint: "chrome120", wantFingerprint: "chrome", wantLossy: true},
		{name: "mihomo firefox120 maps to firefox", fingerprint: "firefox120", wantFingerprint: "firefox", wantLossy: true},
		{name: "mihomo safari16 maps to safari", fingerprint: "safari16", wantFingerprint: "safari", wantLossy: true},
		{name: "mihomo none omits utls on standard tls", fingerprint: "none", wantFingerprint: "", wantLossy: false},
		{name: "mihomo none falls back to chrome on reality", fingerprint: "none", reality: true, wantFingerprint: "chrome", wantLossy: true},
		{name: "unknown token omits utls on standard tls", fingerprint: "unsafe", wantFingerprint: "", wantLossy: true},
		{name: "unknown token falls back to chrome on reality", fingerprint: "unsafe", reality: true, wantFingerprint: "chrome", wantLossy: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tlsOpts := &domain.TLSOptions{Enabled: true, ClientFingerprint: tc.fingerprint}
			if tc.reality {
				tlsOpts.Reality = &domain.RealityOptions{PublicKey: "public"}
			}
			node := domain.NodeIR{
				Name: "fp", Type: domain.NodeTypeVLESS, Server: "example.com", Port: 443,
				UUID: "11111111-1111-1111-1111-111111111111", Encryption: "none",
				TLS: tlsOpts,
			}

			out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{node}, domain.RenderOptions{Format: "sing-box-outbounds"})

			require.NoError(t, err)
			require.Equal(t, 1, report.SuccessCount)
			if tc.wantLossy {
				require.Len(t, report.Warnings, 1)
				require.Equal(t, "render_lossy_field", report.Warnings[0].Code)
				require.Equal(t, "tls.client_fingerprint", report.Warnings[0].Field)
			} else {
				require.Empty(t, report.Warnings)
			}
			var doc struct {
				Outbounds []map[string]any `json:"outbounds"`
			}
			require.NoError(t, json.Unmarshal(out, &doc))
			tlsMap := doc.Outbounds[0]["tls"].(map[string]any)
			if tc.wantFingerprint == "" {
				require.NotContains(t, tlsMap, "utls")
			} else {
				utlsMap := tlsMap["utls"].(map[string]any)
				require.Equal(t, true, utlsMap["enabled"])
				require.Equal(t, tc.wantFingerprint, utlsMap["fingerprint"])
			}
		})
	}
}

func TestRenderSingBoxRealityExtendedFieldsReportLoss(t *testing.T) {
	nodes := []domain.NodeIR{
		{Name: "valid", Type: domain.NodeTypeHTTP, Server: "valid.example", Port: 8080},
		{
			Name: "verify", Type: domain.NodeTypeVLESS, Server: "verify.example", Port: 443,
			UUID: "11111111-1111-1111-1111-111111111111", Encryption: "none",
			TLS: &domain.TLSOptions{Enabled: true, Reality: &domain.RealityOptions{
				PublicKey: "public", MLDSA65Verify: "verify-key",
			}},
		},
		{
			Name: "spider", Type: domain.NodeTypeVLESS, Server: "spider.example", Port: 443,
			UUID: "22222222-2222-2222-2222-222222222222", Encryption: "none",
			TLS: &domain.TLSOptions{Enabled: true, Reality: &domain.RealityOptions{
				PublicKey: "public", SpiderX: "/fallback",
			}},
		},
	}

	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})

	require.NoError(t, err)
	require.Equal(t, 3, report.SuccessCount)
	require.Len(t, report.Warnings, 2)
	require.Equal(t, "render_lossy_field", report.Warnings[0].Code)
	require.Equal(t, "tls.reality.mldsa65_verify", report.Warnings[0].Field)
	require.Equal(t, "render_lossy_field", report.Warnings[1].Code)
	require.Equal(t, "tls.reality.spider_x", report.Warnings[1].Field)
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(out, &doc))
	require.Len(t, doc.Outbounds, 3)
	require.Equal(t, "verify", doc.Outbounds[1]["tag"])
	require.Equal(t, "spider", doc.Outbounds[2]["tag"])
}

func TestRenderSingBoxTransportVariantsAndPluginOptions(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name:          "ss",
			Type:          domain.NodeTypeShadowsocks,
			Server:        "example.com",
			Port:          8388,
			Cipher:        "aes-128-gcm",
			Password:      "secret",
			Plugin:        "simple-obfs",
			PluginOptions: map[string]any{"mode": "tls", "host": "cdn.example.com"},
			UDPOverTCP:    &domain.UDPOverTCPOptions{Enabled: true},
		},
		{
			Name:   "ws",
			Type:   domain.NodeTypeVMess,
			Server: "example.com",
			Port:   443,
			UUID:   "11111111-1111-1111-1111-111111111111",
			Transport: &domain.TransportOptions{
				Type:                "websocket",
				Path:                "/ws",
				Host:                "cdn.example.com",
				MaxEarlyData:        2048,
				EarlyDataHeaderName: "Sec-WebSocket-Protocol",
			},
		},
		{
			Name:   "ws-upgrade",
			Type:   domain.NodeTypeVLESS,
			Server: "example.com",
			Port:   443,
			UUID:   "11111111-1111-1111-1111-111111111114",
			Transport: &domain.TransportOptions{
				Type:                     "websocket",
				Path:                     "/upgrade",
				Host:                     "upgrade.example.com",
				Headers:                  map[string]string{"Host": "upgrade.example.com", "X-Test": "yes"},
				V2RayHTTPUpgrade:         true,
				V2RayHTTPUpgradeFastOpen: true,
				MaxEarlyData:             2048,
				EarlyDataHeaderName:      "Sec-WebSocket-Protocol",
			},
		},
		{
			Name:   "httpupgrade",
			Type:   domain.NodeTypeVLESS,
			Server: "example.com",
			Port:   443,
			UUID:   "11111111-1111-1111-1111-111111111112",
			Transport: &domain.TransportOptions{
				Type:    "httpupgrade",
				Path:    "/upgrade",
				Host:    "upgrade.example.com",
				Headers: map[string]string{"X-Test": "yes"},
			},
		},
		{
			Name:   "tcp",
			Type:   domain.NodeTypeVMess,
			Server: "example.com",
			Port:   443,
			UUID:   "11111111-1111-1111-1111-111111111113",
			Transport: &domain.TransportOptions{
				Type: "tcp",
			},
		},
		{
			Name:      "custom",
			Type:      domain.NodeTypeTrojan,
			Server:    "example.com",
			Port:      443,
			Password:  "secret",
			Transport: &domain.TransportOptions{Type: "splithttp"},
		},
	}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if report.SuccessCount != 5 || len(report.Warnings) != 1 || report.Warnings[0].Code != "render_node_skipped" {
		t.Fatalf("expected unsupported transport skip: %#v", report)
	}
	require.Equal(t, "custom", report.Warnings[0].Node)
	require.Contains(t, report.Warnings[0].Message, `does not support "splithttp" transport`)
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	outbounds := doc["outbounds"].([]any)
	ss := outbounds[0].(map[string]any)
	if ss["plugin"] != "obfs-local" || ss["plugin_opts"] != "obfs=tls;obfs-host=cdn.example.com" || ss["udp_over_tcp"] != true {
		t.Fatalf("unexpected ss outbound: %#v", ss)
	}
	ws := outbounds[1].(map[string]any)["transport"].(map[string]any)
	if ws["type"] != "ws" || ws["max_early_data"] != float64(2048) || ws["early_data_header_name"] != "Sec-WebSocket-Protocol" {
		t.Fatalf("unexpected websocket transport: %#v", ws)
	}
	if ws["headers"].(map[string]any)["Host"] != "cdn.example.com" {
		t.Fatalf("unexpected websocket headers: %#v", ws["headers"])
	}
	wsUpgrade := outbounds[2].(map[string]any)["transport"].(map[string]any)
	if wsUpgrade["type"] != "httpupgrade" || wsUpgrade["host"] != "upgrade.example.com" || wsUpgrade["path"] != "/upgrade" {
		t.Fatalf("unexpected websocket upgrade transport: %#v", wsUpgrade)
	}
	wsUpgradeHeaders := wsUpgrade["headers"].(map[string]any)
	if wsUpgradeHeaders["Host"] != nil || wsUpgradeHeaders["X-Test"] != "yes" {
		t.Fatalf("unexpected websocket upgrade headers: %#v", wsUpgradeHeaders)
	}
	if wsUpgrade["max_early_data"] != nil || wsUpgrade["early_data_header_name"] != nil {
		t.Fatalf("httpupgrade transport should not include websocket early data: %#v", wsUpgrade)
	}
	httpupgrade := outbounds[3].(map[string]any)["transport"].(map[string]any)
	if httpupgrade["type"] != "httpupgrade" || httpupgrade["host"] != "upgrade.example.com" || httpupgrade["path"] != "/upgrade" {
		t.Fatalf("unexpected httpupgrade transport: %#v", httpupgrade)
	}
	tcp := outbounds[4].(map[string]any)
	if tcp["transport"] != nil {
		t.Fatalf("unexpected default tcp transport: %#v", tcp)
	}
	require.Len(t, outbounds, 5)
}

func TestRenderSingBoxSkipsVMessTCPHTTPHeader(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{
		{
			Name:   "vmess-http-header",
			Type:   domain.NodeTypeVMess,
			Server: "example.com",
			Port:   443,
			UUID:   "11111111-1111-1111-1111-111111111111",
			Transport: &domain.TransportOptions{
				Type:       "tcp",
				HeaderType: "http",
				Path:       "/api",
				Host:       "cdn.example.com",
			},
		},
		{Name: "valid", Type: domain.NodeTypeHTTP, Server: "valid.example", Port: 8080},
	}

	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	require.NoError(t, err)
	require.Len(t, report.Warnings, 1)
	require.Equal(t, "render_node_skipped", report.Warnings[0].Code)
	require.Equal(t, "vmess-http-header", report.Warnings[0].Node)
	require.Contains(t, report.Warnings[0].Message, "TCP HTTP header obfuscation")

	var doc map[string]any
	require.NoError(t, json.Unmarshal(out, &doc))
	outbound := doc["outbounds"].([]any)[0].(map[string]any)
	require.Equal(t, "valid", outbound["tag"])
}

func TestRenderSingBoxSkipsUnsupportedV2RayTransportForEverySupportedProtocol(t *testing.T) {
	xhttp := func() *domain.TransportOptions {
		return &domain.TransportOptions{Type: "xhttp", Path: "/xhttp", XHTTP: &domain.XHTTPTransportOptions{Mode: "auto"}}
	}
	nodes := []domain.NodeIR{
		{
			Name: "vmess-xhttp", Type: domain.NodeTypeVMess, Server: "vmess.example", Port: 443,
			UUID: "11111111-1111-1111-1111-111111111111", Transport: xhttp(),
		},
		{
			Name: "vless-xhttp", Type: domain.NodeTypeVLESS, Server: "vless.example", Port: 443,
			UUID: "22222222-2222-2222-2222-222222222222", Encryption: "none", Transport: xhttp(),
		},
		{
			Name: "trojan-xhttp", Type: domain.NodeTypeTrojan, Server: "trojan.example", Port: 443,
			Password: "secret", Transport: xhttp(),
		},
		{Name: "valid", Type: domain.NodeTypeHTTP, Server: "valid.example", Port: 8080},
	}

	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})

	require.NoError(t, err)
	require.Equal(t, 1, report.SuccessCount)
	require.Len(t, report.Warnings, 3)
	for i, name := range []string{"vmess-xhttp", "vless-xhttp", "trojan-xhttp"} {
		require.Equal(t, "render_node_skipped", report.Warnings[i].Code)
		require.Equal(t, name, report.Warnings[i].Node)
		require.Contains(t, report.Warnings[i].Message, `does not support "xhttp" transport`)
	}
	require.NotContains(t, string(out), "xhttp")
	require.Contains(t, string(out), `"tag": "valid"`)
}

func TestRenderSingBoxSkipsInvalidHysteriaHopInterval(t *testing.T) {
	nodes := []domain.NodeIR{
		{
			Name: "hysteria-range", Type: domain.NodeTypeHysteria, Server: "hy.example", Port: 443,
			TLS: &domain.TLSOptions{Enabled: true}, Hysteria: &domain.HysteriaOptions{HopInterval: "15-30", UpMbps: 20, DownMbps: 100},
		},
		{
			Name: "hysteria2-range", Type: domain.NodeTypeHysteria2, Server: "hy2.example", Port: 443,
			Password: "secret", TLS: &domain.TLSOptions{Enabled: true}, Hysteria: &domain.HysteriaOptions{HopInterval: "15-30"},
		},
		{
			Name: "hysteria2-valid", Type: domain.NodeTypeHysteria2, Server: "hy2-valid.example", Port: 443,
			Password: "secret", TLS: &domain.TLSOptions{Enabled: true}, Hysteria: &domain.HysteriaOptions{HopInterval: "30s"},
		},
		{Name: "valid", Type: domain.NodeTypeHTTP, Server: "valid.example", Port: 8080},
	}

	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})

	require.NoError(t, err)
	require.Equal(t, 2, report.SuccessCount)
	require.Len(t, report.Warnings, 2)
	require.Equal(t, "hysteria-range", report.Warnings[0].Node)
	require.Contains(t, report.Warnings[0].Message, "invalid sing-box hysteria hop_interval")
	require.Equal(t, "hysteria2-range", report.Warnings[1].Node)
	require.Contains(t, report.Warnings[1].Message, "invalid sing-box hysteria2 hop_interval")
	require.NotContains(t, string(out), "15-30")
	require.Contains(t, string(out), `"hop_interval": "30s"`)
	require.Contains(t, string(out), `"tag": "valid"`)
}

func TestRenderSingBoxWireGuardAddressAndPeerFallbacks(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name: "wg",
		Type: domain.NodeTypeWireGuard,
		WireGuard: &domain.WireGuardOptions{
			PrivateKey:          "private",
			IP:                  "10.0.0.2/32",
			IPv6:                "fd00::2/128",
			Reserved:            []uint8{1, 2, 3},
			PersistentKeepalive: 25,
			Peers: []domain.WireGuardPeer{{
				Server:    "wg.example.com",
				Port:      51820,
				PublicKey: "public",
			}},
		},
	}}
	out, _, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	endpoint := doc["endpoints"].([]any)[0].(map[string]any)
	addresses := endpoint["address"].([]any)
	if addresses[0] != "10.0.0.2/32" || addresses[1] != "fd00::2/128" {
		t.Fatalf("unexpected addresses: %#v", addresses)
	}
	peer := endpoint["peers"].([]any)[0].(map[string]any)
	if peer["persistent_keepalive_interval"] != float64(25) || peer["reserved"] == nil {
		t.Fatalf("unexpected peer fallback fields: %#v", peer)
	}
}

func TestRenderSingBoxHysteria2RealmAndLossyRates(t *testing.T) {
	r := singbox.NewRenderer()
	nodes := []domain.NodeIR{{
		Name:     "hy2",
		Type:     domain.NodeTypeHysteria2,
		Server:   "example.com",
		Port:     8443,
		Password: "secret",
		TLS:      &domain.TLSOptions{Enabled: true},
		Hysteria: &domain.HysteriaOptions{
			Up:   "20 Mbps",
			Down: "100 Mbps",
			Realm: &domain.HysteriaRealmOptions{
				Enabled:     true,
				ServerURL:   "https://realm.example.com",
				Token:       "token",
				RealmID:     "realm-id",
				STUNServers: []string{"stun.example.com"},
			},
		},
	}}
	out, report, err := r.RenderWithReport(context.Background(), nodes, domain.RenderOptions{Format: "sing-box-outbounds"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %#v", report.Warnings)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	outbound := doc["outbounds"].([]any)[0].(map[string]any)
	if outbound["realm"] == nil || outbound["server"] != nil || outbound["server_port"] != nil {
		t.Fatalf("unexpected realm render: %#v", outbound)
	}
	if outbound["up_mbps"] != float64(20) || outbound["down_mbps"] != float64(100) {
		t.Fatalf("unexpected rates: %#v", outbound)
	}
	tls := outbound["tls"].(map[string]any)
	if tls["server_name"] != "example.com" {
		t.Fatalf("Mihomo Realm effective SNI was not preserved: %#v", tls)
	}
}

func TestRenderSingBoxHysteria2AdvancedOptions(t *testing.T) {
	node := domain.NodeIR{
		Name: "hy2", Type: domain.NodeTypeHysteria2, Server: "example.com", Port: 443, Password: "secret",
		TLS: &domain.TLSOptions{Enabled: true, ServerName: "example.com"},
		Hysteria: &domain.HysteriaOptions{
			ServerPorts: []string{"443", "8443-8444"}, HopInterval: "5s", HopIntervalMax: "9s",
			UpMbps: 20, DownMbps: 100, Obfs: "gecko", ObfsPassword: "obfs", GeckoMinPacketSize: 512, GeckoMaxPacketSize: 1200,
			BBRProfile: "aggressive", BrutalDebug: true, DisableChromeParrot: true,
			TLSIdentity: &domain.Hysteria2TLSIdentity{
				CertificateName: "example.com", Certificate: "cert", PrivateKey: "key",
				CertificatePublicKeySHA256: []string{"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
			},
			QUIC: &domain.HysteriaQUICOptions{
				IdleTimeout: "30s", KeepAlivePeriod: "10s", StreamReceiveWindow: 1 << 20,
				ConnectionReceiveWindow: 2 << 20, MaxConcurrentStreams: 64, InitialPacketSize: 1200, DisablePathMTUDiscovery: true,
			},
		},
	}
	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{node}, domain.RenderOptions{})
	require.NoError(t, err)
	require.Empty(t, report.Warnings)
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(out, &doc))
	require.Len(t, doc.Outbounds, 1)
	got := doc.Outbounds[0]
	require.Equal(t, []any{"443:443", "8443:8444"}, got["server_ports"])
	require.Equal(t, "5s", got["hop_interval"])
	require.Equal(t, "9s", got["hop_interval_max"])
	require.Equal(t, "aggressive", got["bbr_profile"])
	require.Equal(t, true, got["brutal_debug"])
	require.Equal(t, true, got["disable_chrome_parrot"])
	require.Equal(t, float64(1<<20), got["stream_receive_window"])
	obfs := got["obfs"].(map[string]any)
	require.Equal(t, "gecko", obfs["type"])
	require.Equal(t, float64(512), obfs["min_packet_size"])
	tls := got["tls"].(map[string]any)
	require.Equal(t, "cert", tls["client_certificate"])
	require.Equal(t, []any{"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}, tls["certificate_public_key_sha256"])
}

func TestRenderSingBoxHysteria2RestoresCriticalSameTargetRawAndMihomoSkips(t *testing.T) {
	node := domain.NodeIR{
		Name: "hy2", Type: domain.NodeTypeHysteria2, TLS: &domain.TLSOptions{Enabled: true},
		Hysteria: &domain.HysteriaOptions{Realm: &domain.HysteriaRealmOptions{
			Enabled: true, ServerURL: "https://realm.example.com", RealmID: "realm", STUNServers: []string{"stun.example.com"},
		}},
		Raw: map[string]jsontext.Value{
			"sing-box.realm.http_client": jsontext.Value(`{"engine":"apple","tls":{"enabled":true}}`),
		},
	}
	out, report, err := singbox.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{node}, domain.RenderOptions{})
	require.NoError(t, err)
	require.Empty(t, report.Warnings)
	require.Contains(t, string(out), `"engine": "apple"`)

	_, mihomoReport, err := mihomo.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{node}, domain.RenderOptions{})
	require.Error(t, err)
	require.Len(t, mihomoReport.Warnings, 1)
	require.Equal(t, "render_node_skipped", mihomoReport.Warnings[0].Code)
}

func capabilityLossyFields(capability shared.Capability) map[string]bool {
	out := map[string]bool{}
	for _, field := range capability.Lossy {
		out[field.IRField] = true
	}
	return out
}
