package uri_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/jsonnodes"
	"github.com/kuuvahki-labs/sandrone/internal/adapter/mihomo"
	"github.com/kuuvahki-labs/sandrone/internal/adapter/uri"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

const realityPQURI = "vless://11111111-1111-1111-1111-111111111111@example.com:443?security=reality&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=08&fp=chrome"

func TestVLESSRealityPQSurvivesURIJSONAndMihomo(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
		want  *bool
	}{
		{"absent", "", nil},
		{"false", "&support-x25519mlkem768=false", new(false)},
		{"true", "&support-x25519mlkem768=true", new(true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			nodes, source, err := uri.NewParser().Parse(ctx, []byte(realityPQURI+tc.query))
			require.NoError(t, err)
			require.Len(t, nodes, 1)
			require.Equal(t, tc.want, nodes[0].TLS.Reality.SupportX25519MLKEM768)
			require.NotContains(t, nodes[0].Raw, "uri.query.support-x25519mlkem768")
			require.Empty(t, nodes[0].Warnings)
			require.Empty(t, source.Warnings)

			body, err := jsonnodes.NewRenderer().Render(ctx, nodes, domain.RenderOptions{})
			require.NoError(t, err)
			nodes, _, err = jsonnodes.NewParser().Parse(ctx, body)
			require.NoError(t, err)
			require.Equal(t, tc.want, nodes[0].TLS.Reality.SupportX25519MLKEM768)

			body, report, err := mihomo.NewRenderer().RenderWithReport(ctx, nodes, domain.RenderOptions{})
			require.NoError(t, err)
			require.Empty(t, report.Warnings)
			var doc struct {
				Proxies []map[string]any `yaml:"proxies"`
			}
			require.NoError(t, yaml.Unmarshal(body, &doc))
			reality := doc.Proxies[0]["reality-opts"].(map[string]any)
			if tc.want == nil {
				require.NotContains(t, reality, "support-x25519mlkem768")
			} else {
				require.Equal(t, *tc.want, reality["support-x25519mlkem768"])
			}

			body, err = uri.NewRenderer().Render(ctx, nodes, domain.RenderOptions{})
			require.NoError(t, err)
			u, err := url.Parse(string(body))
			require.NoError(t, err)
			require.Equal(t, tc.want != nil, u.Query().Has("support-x25519mlkem768"))
			roundtrip, _, err := uri.NewParser().Parse(ctx, body)
			require.NoError(t, err)
			require.Equal(t, tc.want, roundtrip[0].TLS.Reality.SupportX25519MLKEM768)
		})
	}
}

func TestVLESSRealityPQInvalidQueryRemainsRaw(t *testing.T) {
	for _, query := range []string{
		"&support-x25519mlkem768=invalid",
		"&support-x25519mlkem768=true&support-x25519mlkem768=false",
	} {
		nodes, source, err := uri.NewParser().Parse(context.Background(), []byte(realityPQURI+query))
		require.NoError(t, err)
		require.Nil(t, nodes[0].TLS.Reality.SupportX25519MLKEM768)
		require.Contains(t, nodes[0].Raw, "uri.query.support-x25519mlkem768")
		require.NotEmpty(t, source.Warnings)
	}
}

func TestURIReportsLossForUnrepresentableRealityPQScopes(t *testing.T) {
	for _, value := range []*bool{new(false), new(true)} {
		for _, nested := range []bool{false, true} {
			node := domain.NodeIR{Name: "pq", Type: domain.NodeTypeTrojan, Server: "example.com", Port: 443, Password: "secret"}
			tls := &domain.TLSOptions{Enabled: true, Reality: &domain.RealityOptions{Enabled: true, PublicKey: "public", SupportX25519MLKEM768: value}}
			wantField := "tls.reality.support_x25519mlkem768"
			if nested {
				node.Type = domain.NodeTypeVLESS
				node.UUID = "11111111-1111-1111-1111-111111111111"
				node.Transport = &domain.TransportOptions{Type: "xhttp", XHTTP: &domain.XHTTPTransportOptions{DownloadSettings: &domain.XHTTPDownloadSettings{TLS: tls}}}
				wantField = "transport.xhttp.download_settings.tls.reality.support_x25519mlkem768"
			} else {
				node.TLS = tls
			}
			body, report, err := uri.NewRenderer().RenderWithReport(context.Background(), []domain.NodeIR{node}, domain.RenderOptions{})
			require.NoError(t, err)
			require.Equal(t, 1, report.SuccessCount)
			require.NotEmpty(t, body)
			require.Len(t, report.Warnings, 1)
			require.Equal(t, "render_lossy_field", report.Warnings[0].Code)
			require.Equal(t, wantField, report.Warnings[0].Field)
		}
	}
}
