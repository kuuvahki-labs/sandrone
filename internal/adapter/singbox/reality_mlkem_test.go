package singbox_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/singbox"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestRenderSingBoxReportsLossForExplicitRealityMLKEMToggleWithoutSkipping(t *testing.T) {
	t.Parallel()
	for _, nodeType := range []domain.NodeType{domain.NodeTypeVMess, domain.NodeTypeVLESS, domain.NodeTypeTrojan} {
		for _, setting := range []bool{true, false} {
			t.Run(string(nodeType)+"/"+boolLabel(setting), func(t *testing.T) {
				support := setting
				node := domain.NodeIR{
					Name: "pq-toggle", Type: nodeType, Server: "private.example", Port: 443,
					UUID: "11111111-1111-1111-1111-111111111111", Password: "private-password",
					TLS: &domain.TLSOptions{Enabled: true, Reality: &domain.RealityOptions{
						Enabled: true, PublicKey: "private-key", ShortID: "abcd", SupportX25519MLKEM768: &support,
					}},
				}
				neighbor := domain.NodeIR{Name: "neighbor", Type: domain.NodeTypeHTTP, Server: "neighbor.example", Port: 8080}

				body, report, err := singbox.NewRenderer().RenderWithReport(t.Context(), []domain.NodeIR{node, neighbor}, domain.RenderOptions{})
				require.NoError(t, err)
				require.Equal(t, 2, report.SuccessCount)
				require.Len(t, report.Warnings, 1)
				require.Equal(t, "render_lossy_field", report.Warnings[0].Code)
				require.Equal(t, "tls.reality.support_x25519mlkem768", report.Warnings[0].Field)
				require.Equal(t, 0, *report.Warnings[0].NodeIndex)
				require.NotContains(t, report.Warnings[0].Message, "private-key")
				require.NotContains(t, report.Warnings[0].Message, "private-password")
				require.Equal(t, setting, *node.TLS.Reality.SupportX25519MLKEM768)

				var output struct {
					Outbounds []struct {
						Tag string `json:"tag"`
						TLS struct {
							Reality map[string]any `json:"reality"`
						} `json:"tls"`
					} `json:"outbounds"`
				}
				require.NoError(t, json.Unmarshal(body, &output))
				require.Len(t, output.Outbounds, 2)
				require.Equal(t, "pq-toggle", output.Outbounds[0].Tag)
				require.Equal(t, map[string]any{"enabled": true, "public_key": "private-key", "short_id": "abcd"}, output.Outbounds[0].TLS.Reality)
				require.Equal(t, "neighbor", output.Outbounds[1].Tag)
			})
		}
	}
}

func TestRenderSingBoxPreservesUnspecifiedRealityMLKEMWithoutWarning(t *testing.T) {
	t.Parallel()
	node := domain.NodeIR{Name: "default-reality", Type: domain.NodeTypeVLESS, Server: "proxy.example", Port: 443,
		UUID: "11111111-1111-1111-1111-111111111111",
		TLS: &domain.TLSOptions{Enabled: true, Reality: &domain.RealityOptions{
			Enabled: true, PublicKey: "fixture", ShortID: "abcd", SupportX25519MLKEM768: nil,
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

func boolLabel(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
