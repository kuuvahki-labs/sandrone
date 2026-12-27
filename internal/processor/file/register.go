package file

import (
	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/processor"
)

// Register installs all built-in file-stage processors into r.
func Register(r *processor.Registry) {
	r.RegisterTypedFile("inject_nodes", processor.Descriptor{
		Description: "Inject a rendered node part into a structured file.",
		Examples:    []map[string]any{{"path": "/proxies", "mode": "replace"}},
		ErrorCodes:  []domain.ErrorCode{domain.CodeProcessorConfigInvalid, domain.CodeFileProcessorFailed},
	}, buildInjectNodes)
	r.RegisterTypedFile("merge", processor.Descriptor{
		Description: "Merge inline content into the current file.",
		Public:      true,
		Examples:    []map[string]any{{"mode": "yaml_overlay", "content": "rules:\n  - MATCH,DIRECT\n"}},
		ErrorCodes:  []domain.ErrorCode{domain.CodeProcessorConfigInvalid, domain.CodeFileMergeFailed},
	}, buildMerge)
	patchDescriptor := func(description string) processor.Descriptor {
		return processor.Descriptor{
			Description: description, Public: true,
			Examples:   []map[string]any{{"ops": []any{map[string]any{"op": "add", "path": "/enabled", "value": true}}}},
			ErrorCodes: []domain.ErrorCode{domain.CodeProcessorConfigInvalid, domain.CodeFileProcessorFailed},
		}
	}
	r.RegisterTypedFile("yaml_patch", patchDescriptor("Apply RFC 6902-style operations to a YAML file."), buildYAMLPatch)
	r.RegisterTypedFile("json_patch", patchDescriptor("Apply RFC 6902 operations to a JSON file."), buildJSONPatch)
	r.RegisterTypedFile("template", processor.Descriptor{
		Description: "Substitute request metadata and explicit string variables in a file.",
		Public:      true,
		Examples:    []map[string]any{{"vars": map[string]any{"region": "HK"}}},
		ErrorCodes:  []domain.ErrorCode{domain.CodeProcessorConfigInvalid, domain.CodeFileProcessorFailed},
	}, buildTemplate)
}
