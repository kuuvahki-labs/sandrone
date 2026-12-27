package script

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestNormalizeForJS(t *testing.T) {
	in := map[any]any{
		"nested": map[any]any{"k": []any{1, 2}},
		"list":   []any{map[any]any{"x": 1}},
	}
	out := normalizeForJS(in).(map[string]any)
	require.Equal(t, 1, out["nested"].(map[string]any)["k"].([]any)[0])
	require.Equal(t, 1, out["list"].([]any)[0].(map[string]any)["x"])
}

// Guard against goja's regexp2-only RegExp backend (commit d535508610d2+),
// where compiling case-insensitive patterns containing "." runs unicode.SimpleFold
// over all 1.1M Unicode code points per wildcard and causes multi-second timeouts
// on ARM64 devices.
func TestCaseInsensitiveDotRegExpCompilationStaysFast(t *testing.T) {
	const js = `
function main(input) {
	var seg = "(?:(?:.+?)(?: |$))?";
	var flag = "(?:(?:\\uD83C[\\uDDE6-\\uDDFF]\\uD83C[\\uDDE6-\\uDDFF])(?: |$))?";
	var patterns = [];
	for (var i = 0; i < 4; i++) {
		patterns.push(new RegExp("^(" + seg + seg + flag + seg + ")(\\d+)((?: |$)" + seg + seg + seg + seg + seg + "(?:.+?)?)$", "i"));
	}
	for (var j = 0; j < input.nodes.length; j++) {
		var m = patterns[0].exec(input.nodes[j].name);
		if (m) {
			input.nodes[j].name = m[1] + "01" + m[3];
		}
	}
	return input;
}
`
	nodeProc, err := buildNodeProcessorWithAPIs(nil, nil, nil, nil, nil)(Config{
		Source: ScriptSource{Type: "inline", Content: js},
	})
	require.NoError(t, err)

	start := time.Now()
	out, err := nodeProc.ApplyNodes(t.Context(), domain.NodeProcessInput{
		Nodes: []domain.NodeIR{{
			Name:   "🇭🇰 HK 99 edge relay",
			Type:   domain.NodeTypeVLESS,
			Server: "example.com",
			Port:   443,
			UUID:   "11111111-1111-1111-1111-111111111111",
		}},
	})
	elapsed := time.Since(start)
	require.NoError(t, err)
	require.Equal(t, "🇭🇰 HK 01 edge relay", out.Nodes[0].Name)
	require.Less(t, elapsed, 100*time.Millisecond, "case-insensitive dot RegExp compilation regressed: %s", elapsed)
}
