package jsonvalue

import "slices"

// CloneMap recursively copies untyped JSON-like object metadata
// (map[string]any, []any, and []string), preserving nil vs empty containers.
func CloneMap(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}
	cloned := make(map[string]any, len(input))
	for key, value := range input {
		cloned[key] = cloneValue(value)
	}
	return cloned
}

// CloneMaps returns independent copies of each map in input, preserving nil vs empty.
func CloneMaps(input []map[string]any) []map[string]any {
	if input == nil {
		return nil
	}
	cloned := make([]map[string]any, len(input))
	for i, item := range input {
		cloned[i] = CloneMap(item)
	}
	return cloned
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return CloneMap(typed)
	case []any:
		if typed == nil {
			return ([]any)(nil)
		}
		items := make([]any, len(typed))
		for i, item := range typed {
			items[i] = cloneValue(item)
		}
		return items
	case []string:
		return slices.Clone(typed)
	default:
		return value
	}
}
