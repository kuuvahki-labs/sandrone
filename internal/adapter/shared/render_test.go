package shared_test

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/shared"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestRawWarningsReportOnlyFieldsOmittedByRenderer(t *testing.T) {
	node := domain.NodeIR{
		Name: "node-a",
		Raw: map[string]jsontext.Value{
			"z":    jsontext.Value(`1`),
			"skip": jsontext.Value(`2`),
			"a":    jsontext.Value(`3`),
		},
	}

	warnings := shared.RawWarnings(node, map[string]bool{"skip": true}, "uri-list")

	require.Len(t, warnings, 2)
	require.Equal(t, "a", warnings[0].Field)
	require.Equal(t, "z", warnings[1].Field)
	for _, warning := range warnings {
		require.Equal(t, "render_lossy_field", warning.Code)
		require.Equal(t, "node-a", warning.Node)
		require.Equal(t, "uri-list", warning.Target)
	}
}

func TestMarshalStableJSONAndMergeWarnings(t *testing.T) {
	body, err := shared.MarshalStableJSON(map[string]any{"b": 2, "a": 1}, true)
	require.NoError(t, err)
	require.Equal(t, "{\n  \"a\": 1,\n  \"b\": 2\n}", string(body))

	body, err = shared.MarshalStableJSON(map[string]any{"a": 1}, false)
	require.NoError(t, err)
	require.Equal(t, `{"a":1}`, string(body))

	report := domain.RenderReport{Warnings: []domain.Warning{{Code: "existing"}}, LostFields: 1}
	shared.MergeWarnings(&report, []domain.Warning{{Code: "new"}, {Code: "new2"}})
	require.Equal(t, 3, report.LostFields)
	require.Equal(t, []domain.Warning{{Code: "existing"}, {Code: "new"}, {Code: "new2"}}, report.Warnings)
}
