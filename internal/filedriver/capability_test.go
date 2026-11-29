package filedriver

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestTypedSettingsPrototypesAreAcceptedByTheirDrivers(t *testing.T) {
	registry := New()
	for _, capability := range registry.Capabilities() {
		if capability.Kind == domain.FileKindStatic || capability.Kind == domain.FileKindScript {
			continue
		}
		t.Run(string(capability.Kind), func(t *testing.T) {
			raw, err := json.Marshal(capability.SettingsPrototype)
			require.NoError(t, err)
			driver, err := registry.Lookup(capability.Kind)
			require.NoError(t, err)
			require.NoError(t, driver.ValidateSettings(raw))
		})
	}
}

func TestCapabilitiesReturnImmutableCopies(t *testing.T) {
	registry := New()
	first := registry.Capabilities()
	first[0].SourceRules.AllowedTypes[0] = "mutated"
	first[1].Defaults["source"] = "mutated"
	first[1].Examples[0]["kind"] = "mutated"

	second := registry.Capabilities()
	require.Equal(t, "inline", second[0].SourceRules.AllowedTypes[0])
	require.NotEqual(t, "mutated", second[1].Defaults["source"])
	require.Equal(t, string(domain.FileKindMihomo), second[1].Examples[0]["kind"])
}
