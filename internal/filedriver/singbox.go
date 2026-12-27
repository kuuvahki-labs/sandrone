package filedriver

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/filekind"
)

type singBoxFileDriver struct{}

func (singBoxFileDriver) Descriptor() Descriptor {
	return Descriptor{
		Kind:             domain.FileKindSingBox,
		Description:      "Compile subscriptions into a complete sing-box JSON configuration.",
		MediaType:        "application/json",
		Syntax:           "json",
		DefaultExtension: ".json",
		NodeRenderFormat: "sing-box-outbounds",
		SettingsPrototype: SingBoxFileSettings{
			Groups: []map[string]any{}, RuleSets: []map[string]any{}, Rules: []map[string]any{},
		},
		SourceRules: filekind.SourceRules{
			AllowedTypes: []string{"inline", "remote"},
		},
		Defaults: map[string]any{"source": "built-in"},
		Examples: []map[string]any{{
			"name": "sing-box.json", "kind": string(domain.FileKindSingBox),
			"config": map[string]any{
				"subscriptions": []any{},
				"settings": map[string]any{
					"groups": []any{}, "rule_sets": []any{}, "rules": []any{},
				},
			},
		}},
		DefaultBase: []byte(`{
  "log": { "level": "info" },
  "inbounds": [],
  "outbounds": [],
  "route": {
    "rule_set": [],
    "rules": []
  }
}`),
	}
}

func (singBoxFileDriver) ValidateSettings(raw jsontext.Value) error {
	_, err := decodeSingBoxFileSettings(raw)
	return err
}

func (singBoxFileDriver) Compile(_ context.Context, in CompileInput) ([]byte, error) {
	settings, err := decodeSingBoxFileSettings(in.Settings)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(in.Base, &doc); err != nil {
		return nil, domain.WrapError(domain.CodeInvalidArgument, `file kind "sing-box" base: parse JSON`, err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	var renderedDoc map[string]any
	if err := json.Unmarshal(in.RenderedNodes, &renderedDoc); err != nil {
		return nil, domain.WrapError(domain.CodeInvalidArgument, `file kind "sing-box": parse rendered nodes`, err)
	}
	nodeOutbounds := anyList(renderedDoc["outbounds"])
	nodeEndpoints := anyList(renderedDoc["endpoints"])
	names := namesFromRenderedObjects("tag", nodeOutbounds, nodeEndpoints)
	doc["outbounds"] = singBoxOutboundsWithGroups(settings.Groups, names, nodeOutbounds)
	if len(nodeEndpoints) > 0 {
		doc["endpoints"] = nodeEndpoints
	}
	route := mapValue(doc["route"])
	route["rule_set"] = configMapList(settings.RuleSets)
	baseRules := anyList(route["rules"])
	settingsRules := configMapList(settings.Rules)
	rules := make([]any, 0, len(baseRules)+len(settingsRules))
	rules = append(rules, baseRules...)
	rules = append(rules, settingsRules...)
	route["rules"] = rules
	doc["route"] = route
	out, err := json.Marshal(doc, jsontext.WithIndent("  "))
	if err != nil {
		return nil, domain.WrapError(domain.CodeInvalidArgument, `file kind "sing-box": encode config`, err)
	}
	return out, nil
}
