package httpapi_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/app"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func testRuntime(t *testing.T, cfg app.Config) *app.Runtime {
	t.Helper()
	cfg.DataDir = t.TempDir()
	rt, err := app.NewRuntime(cfg, nil)
	require.NoError(t, err)
	return rt
}

func params(t *testing.T, m map[string]any) domain.Parameters[jsontext.Value] {
	t.Helper()
	out := domain.Parameters[jsontext.Value]{}
	for k, v := range m {
		if k == "args" {
			if values, ok := v.(map[string]string); ok {
				entries := domain.Parameters[string]{}
				for name, value := range values {
					entries = append(entries, domain.Parameter[string]{Key: name, Value: value, Enabled: true})
				}
				v = entries
			}
			if values, ok := v.(map[string]any); ok {
				entries := domain.Parameters[any]{}
				for name, value := range values {
					entries = append(entries, domain.Parameter[any]{Key: name,
						Value: value, Enabled: true},
					)
				}
				v = entries
			}
		}
		b, err := json.Marshal(v)
		require.NoError(t, err)
		out = append(out,

			domain.Parameter[jsontext.Value]{Key: k, Value: b, Enabled: true})
	}
	return out

}

func inlineScriptSource(content string) map[string]any {
	return map[string]any{"type": "inline", "content": content}
}
