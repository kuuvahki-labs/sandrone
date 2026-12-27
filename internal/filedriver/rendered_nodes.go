package filedriver

import (
	"gopkg.in/yaml.v3"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func renderedYAMLList(body []byte, key string) ([]any, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, domain.WrapError(domain.CodeInvalidArgument, "parse rendered mihomo proxies", err)
	}
	return anyList(doc[key]), nil
}

func namesFromRenderedObjects(key string, lists ...[]any) []string {
	seen := map[string]bool{}
	names := []string{}
	for _, items := range lists {
		for _, item := range items {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name, ok := obj[key].(string)
			if !ok || name == "" || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

func anyList(value any) []any {
	if list, ok := value.([]any); ok {
		return list
	}
	return []any{}
}

func mapValue(value any) map[string]any {
	if out, ok := value.(map[string]any); ok {
		return out
	}
	return map[string]any{}
}
