//go:build probe_singbox && with_quic

package singbox_test

import (
	"encoding/json/v2"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/singbox"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestLockedSingBoxTUICCongestionControl(t *testing.T) {
	for _, algorithm := range []string{"", "cubic", "new_reno", "bbr", "bbr_tag=fixture", "bbr_meta_v1", "bbr_meta_v2", "BBR", " bbr ", "reno"} {
		t.Run(algorithm, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"outbounds": []any{map[string]any{
				"type": "tuic", "tag": "fixture", "server": "127.0.0.1", "server_port": 9,
				"uuid": "11111111-1111-1111-1111-111111111111", "password": "fixture-password",
				"tls": map[string]any{"enabled": true, "server_name": "public.example"}, "congestion_control": algorithm,
			}}})
			require.NoError(t, err)
			ctx := include.Context(t.Context())
			var options option.Options
			require.NoError(t, options.UnmarshalJSONContext(ctx, body))
			instance, coreErr := box.New(box.Options{Context: ctx, Options: options})
			renderedBody, report, renderErr := singbox.NewRenderer().RenderWithReport(t.Context(), []domain.NodeIR{tuicCongestionNode(algorithm)}, domain.RenderOptions{})
			require.NoError(t, renderErr)
			require.Equal(t, 1, report.SuccessCount)
			var renderedOptions option.Options
			require.NoError(t, renderedOptions.UnmarshalJSONContext(ctx, renderedBody))
			renderedInstance, renderedCoreErr := box.New(box.Options{Context: ctx, Options: renderedOptions})
			require.NoError(t, renderedCoreErr)
			require.NoError(t, renderedInstance.Close())
			if coreErr != nil {
				require.ErrorContains(t, coreErr, "unknown congestion control algorithm")
				require.Len(t, report.Warnings, 1)
				require.Equal(t, "render_lossy_field", report.Warnings[0].Code)
				require.Equal(t, "tuic.congestion_control", report.Warnings[0].Field)
				return
			}
			require.NoError(t, instance.Close())
			require.Empty(t, report.Warnings)
		})
	}
}
