package mihomo_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/mihomo"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestMihomoRealityPostQuantumRoundTrip(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		value *bool
	}{
		{name: "absent"},
		{name: "disabled", value: boolPointer(false)},
		{name: "enabled", value: boolPointer(true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reality := func() map[string]any {
				options := map[string]any{"public-key": "public", "short-id": "abcd"}
				if tc.value != nil {
					options["support-x25519mlkem768"] = *tc.value
				}
				return options
			}
			input, err := yaml.Marshal(map[string]any{"proxies": []any{map[string]any{
				"name": "vless", "type": "vless", "server": "proxy.example.com", "port": 443,
				"uuid": "11111111-1111-1111-1111-111111111111", "encryption": "none", "tls": true,
				"reality-opts": reality(), "network": "xhttp", "xhttp-opts": map[string]any{
					"mode": "auto", "download-settings": map[string]any{"tls": true, "reality-opts": reality()},
				},
			}}})
			require.NoError(t, err)
			nodes, source, err := mihomo.NewParser().Parse(context.Background(), input)
			require.NoError(t, err)
			require.Empty(t, source.Warnings)
			require.Len(t, nodes, 1)
			require.Empty(t, nodes[0].Raw)
			require.Equal(t, tc.value, nodes[0].TLS.Reality.SupportX25519MLKEM768)
			require.Equal(t, tc.value, nodes[0].Transport.XHTTP.DownloadSettings.TLS.Reality.SupportX25519MLKEM768)

			for _, target := range []string{"mihomo-proxies", "shadowrocket-proxies"} {
				t.Run(target, func(t *testing.T) {
					body, report, err := mihomo.NewRendererForFormat(target).RenderWithReport(context.Background(), nodes, domain.RenderOptions{})
					require.NoError(t, err)
					require.Equal(t, 1, report.SuccessCount)
					require.Empty(t, report.Warnings)
					var doc struct {
						Proxies []map[string]any `yaml:"proxies"`
					}
					require.NoError(t, yaml.Unmarshal(body, &doc))
					require.Len(t, doc.Proxies, 1)
					proxy := doc.Proxies[0]
					download := proxy["xhttp-opts"].(map[string]any)["download-settings"].(map[string]any)
					for _, options := range []map[string]any{proxy["reality-opts"].(map[string]any), download["reality-opts"].(map[string]any)} {
						value, present := options["support-x25519mlkem768"]
						require.Equal(t, tc.value != nil, present)
						if tc.value != nil {
							require.Equal(t, *tc.value, value)
						}
					}
					roundTrip, _, err := mihomo.NewParser().Parse(context.Background(), body)
					require.NoError(t, err)
					require.Equal(t, nodes, roundTrip)
				})
			}
		})
	}
}

func TestParseMihomoRealityPostQuantumRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	for _, value := range []any{"invalid", "true", nil, 1.5, []any{true}} {
		for _, nested := range []bool{false, true} {
			proxy := map[string]any{
				"name": "vless", "type": "vless", "server": "proxy.example.com", "port": 443,
				"uuid": "11111111-1111-1111-1111-111111111111",
			}
			options := map[string]any{"public-key": "public", "support-x25519mlkem768": value}
			if nested {
				proxy["network"] = "xhttp"
				proxy["xhttp-opts"] = map[string]any{"download-settings": map[string]any{"reality-opts": options}}
			} else {
				proxy["reality-opts"] = options
			}
			input, err := yaml.Marshal(proxy)
			require.NoError(t, err)
			_, _, err = mihomo.NewParser().Parse(context.Background(), input)
			require.ErrorContains(t, err, "support-x25519mlkem768 must be a boolean or integer")
		}
	}
}

func TestParseMihomoRealityPostQuantumIntegerCompatibility(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		value any
		want  bool
	}{
		{value: 0}, {value: 1, want: true}, {value: int64(-1), want: true}, {value: ^uint64(0), want: true},
	} {
		input, err := yaml.Marshal(map[string]any{
			"name": "vless", "type": "vless", "server": "proxy.example.com", "port": 443,
			"uuid":         "11111111-1111-1111-1111-111111111111",
			"reality-opts": map[string]any{"public-key": "public", "support-x25519mlkem768": tc.value},
		})
		require.NoError(t, err)
		nodes, _, err := mihomo.NewParser().Parse(context.Background(), input)
		require.NoError(t, err)
		require.Equal(t, boolPointer(tc.want), nodes[0].TLS.Reality.SupportX25519MLKEM768)
	}
}
