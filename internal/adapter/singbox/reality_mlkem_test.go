package singbox_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/singbox"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestRenderSingBoxSkipsRealityMLKEMWithoutDowngrading(t *testing.T) {
	t.Parallel()
	for _, nodeType := range []domain.NodeType{domain.NodeTypeVMess, domain.NodeTypeVLESS, domain.NodeTypeTrojan} {
		for _, download := range []bool{false, true} {
			t.Run(string(nodeType)+map[bool]string{false: "_main", true: "_download"}[download], func(t *testing.T) {
				enabled := true
				node := domain.NodeIR{Name: "pq-required", Type: nodeType, Server: "private.example", Port: 443,
					UUID: "11111111-1111-1111-1111-111111111111", Password: "private-password",
				}
				tls := &domain.TLSOptions{Enabled: true, Reality: &domain.RealityOptions{
					Enabled: true, PublicKey: "private-key", SupportX25519MLKEM768: &enabled,
				}}
				field := "tls.reality.support_x25519mlkem768"
				if download {
					node.Transport = &domain.TransportOptions{Type: "xhttp", XHTTP: &domain.XHTTPTransportOptions{
						DownloadSettings: &domain.XHTTPDownloadSettings{TLS: tls},
					}}
					field = "transport.xhttp.download_settings." + field
				} else {
					node.TLS = tls
				}
				neighbor := domain.NodeIR{Name: "neighbor", Type: domain.NodeTypeHTTP, Server: "neighbor.example", Port: 8080}
				body, report, err := singbox.NewRenderer().RenderWithReport(t.Context(), []domain.NodeIR{node, neighbor}, domain.RenderOptions{})
				require.NoError(t, err)
				require.Equal(t, 1, report.SuccessCount)
				require.Len(t, report.Warnings, 1)
				require.Equal(t, "render_node_skipped", report.Warnings[0].Code)
				require.Equal(t, 0, *report.Warnings[0].NodeIndex)
				require.Contains(t, report.Warnings[0].Message, field)
				require.NotContains(t, report.Warnings[0].Message, "private-key")
				require.NotContains(t, report.Warnings[0].Message, "private-password")
				var output struct {
					Outbounds []map[string]any `json:"outbounds"`
				}
				require.NoError(t, json.Unmarshal(body, &output))
				require.Len(t, output.Outbounds, 1)
				require.Equal(t, "neighbor", output.Outbounds[0]["tag"])
				_, report, err = singbox.NewRenderer().RenderWithReport(t.Context(), []domain.NodeIR{node}, domain.RenderOptions{})
				require.True(t, domain.IsCode(err, domain.CodeRenderFailed))
				require.Zero(t, report.SuccessCount)
				require.True(t, *tls.Reality.SupportX25519MLKEM768)
			})
		}
	}
}

func TestRenderSingBoxPreservesLegacyRealityWithoutMLKEM(t *testing.T) {
	t.Parallel()
	disabled := false
	for _, support := range []*bool{nil, &disabled} {
		node := domain.NodeIR{Name: "legacy-reality", Type: domain.NodeTypeVLESS, Server: "proxy.example", Port: 443,
			UUID: "11111111-1111-1111-1111-111111111111",
			TLS: &domain.TLSOptions{Enabled: true, Reality: &domain.RealityOptions{
				Enabled: true, PublicKey: "fixture", ShortID: "abcd", SupportX25519MLKEM768: support,
			}},
		}
		body, report, err := singbox.NewRenderer().RenderWithReport(t.Context(), []domain.NodeIR{node}, domain.RenderOptions{})
		require.NoError(t, err)
		require.Equal(t, 1, report.SuccessCount)
		require.Empty(t, report.Warnings)
		var output struct {
			Outbounds []struct {
				TLS struct {
					Reality map[string]any `json:"reality"`
				} `json:"tls"`
			} `json:"outbounds"`
		}
		require.NoError(t, json.Unmarshal(body, &output))
		require.Len(t, output.Outbounds, 1)
		require.Equal(t, map[string]any{"enabled": true, "public_key": "fixture", "short_id": "abcd"}, output.Outbounds[0].TLS.Reality)
	}
}
