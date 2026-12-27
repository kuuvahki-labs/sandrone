package filedriver

import (
	"slices"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/filekind"
	"github.com/kuuvahki-labs/sandrone/internal/jsonvalue"
)

// Capabilities returns immutable copies in canonical kind order.
func (r *Registry) Capabilities() []filekind.Capability {
	capabilities := []filekind.Capability{staticCapability()}
	for _, kind := range []domain.FileKind{
		domain.FileKindMihomo,
		domain.FileKindSingBox,
		domain.FileKindShadowrocket,
	} {
		driver, err := r.Lookup(kind)
		if err != nil {
			continue
		}
		capabilities = append(capabilities, capabilityFromDescriptor(driver.Descriptor()))
	}
	capabilities = append(capabilities, scriptCapability())
	return capabilities
}

func staticCapability() filekind.Capability {
	return filekind.Capability{
		Kind:             domain.FileKindStatic,
		Description:      "Serve source content directly before applying file processors.",
		MediaType:        "application/octet-stream",
		Syntax:           "text",
		DefaultExtension: ".txt",
		SourceRules: filekind.SourceRules{
			Required:     true,
			AllowedTypes: []string{"inline", "remote"},
		},
		Defaults: map[string]any{},
		Examples: []map[string]any{{
			"name": "example.txt",
			"kind": string(domain.FileKindStatic),
			"source": map[string]any{
				"type":    "inline",
				"content": "hello\n",
			},
		}},
	}
}

func scriptCapability() filekind.Capability {
	return filekind.Capability{
		Kind:             domain.FileKindScript,
		Description:      "Serve JavaScript source content for script processor references without executing it.",
		MediaType:        "text/javascript; charset=utf-8",
		Syntax:           "javascript",
		DefaultExtension: ".js",
		SourceRules: filekind.SourceRules{
			Required:     true,
			AllowedTypes: []string{"inline", "remote"},
		},
		Defaults: map[string]any{},
		Examples: []map[string]any{{
			"name": "example.js",
			"kind": string(domain.FileKindScript),
			"source": map[string]any{
				"type":    "inline",
				"content": "function main(input) { return input; }\n",
			},
		}},
	}
}

func capabilityFromDescriptor(descriptor Descriptor) filekind.Capability {
	return filekind.Capability{
		Kind:              descriptor.Kind,
		Description:       descriptor.Description,
		SettingsPrototype: descriptor.SettingsPrototype,
		MediaType:         descriptor.MediaType,
		Syntax:            descriptor.Syntax,
		DefaultExtension:  descriptor.DefaultExtension,
		SourceRules:       cloneSourceRules(descriptor.SourceRules),
		Defaults:          jsonvalue.CloneMap(descriptor.Defaults),
		Examples:          jsonvalue.CloneMaps(descriptor.Examples),
	}
}

func cloneSourceRules(rules filekind.SourceRules) filekind.SourceRules {
	rules.AllowedTypes = slices.Clone(rules.AllowedTypes)
	return rules
}
