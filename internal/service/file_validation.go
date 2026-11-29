package service

import (
	"fmt"
	"strings"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func (s *Service) validateFileSpecStructure(spec domain.FileSpec) error {
	if err := domain.ValidateProcessorParameters(spec.Processors); err != nil {
		return err
	}
	if err := spec.Args.Validate(); err != nil {
		return domain.WrapError(domain.CodeInvalidArgument, "invalid script default arguments", err)
	}
	if len(spec.Args) > 0 && spec.Kind != domain.FileKindScript {
		return domain.NewError(domain.CodeInvalidArgument, "default arguments are only allowed for script files")
	}
	if spec.Kind == "" {
		return domain.NewError(domain.CodeInvalidArgument, "file kind is required")
	}
	sourceType := strings.ToLower(strings.TrimSpace(spec.Source.Type))
	if sourceType != "" && sourceType != "inline" && sourceType != "remote" {
		return domain.NewError(domain.CodeInvalidArgument, "file source type must be inline or remote")
	}
	if sourceType == "" && (spec.Source.Content != "" || spec.Source.Remote != nil) {
		return domain.NewError(domain.CodeInvalidArgument, "empty file source must not include content or remote")
	}
	if spec.Kind == domain.FileKindStatic || spec.Kind == domain.FileKindScript {
		if spec.Config != nil {
			return domain.NewError(domain.CodeInvalidArgument, fmt.Sprintf("file kind %q does not allow config", spec.Kind))
		}
		if sourceType == "" {
			return domain.NewError(domain.CodeInvalidArgument, fmt.Sprintf("file kind %q requires an inline or remote source", spec.Kind))
		}
		return nil
	}
	driver, err := s.typedFiles.Lookup(spec.Kind)
	if err != nil {
		return err
	}
	descriptor := driver.Descriptor()
	if descriptor.NodeRenderFormat == "" {
		if spec.Config != nil && len(trimStringList(spec.Config.Subscriptions)) > 0 {
			return domain.NewError(domain.CodeInvalidArgument, fmt.Sprintf("file kind %q does not allow subscriptions", spec.Kind))
		}
	} else if _, ok := s.renderers[descriptor.NodeRenderFormat]; !ok {
		return domain.NewError(domain.CodeInvalidArgument, fmt.Sprintf("file kind %q requires node renderer %q", spec.Kind, descriptor.NodeRenderFormat))
	}
	if spec.Config == nil {
		return driver.ValidateSettings(nil)
	}
	return driver.ValidateSettings(spec.Config.Settings)
}
