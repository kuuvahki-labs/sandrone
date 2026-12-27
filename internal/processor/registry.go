// Package processor provides the processor registry and chain runners for the
// nodes and file stages.
package processor

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

// Registry holds processor constructors keyed by (type, stage).
//
// A single processor type can register for multiple stages (e.g. the script
// processor registers for nodes and file). When ProcessorSpec.Stage
// is empty, the registry can infer it if and only if a single stage is
// registered for the type.
type Registry struct {
	nodeBuilders map[string]NodeBuilder
	fileBuilders map[string]FileBuilder
	descriptors  map[descriptorKey]Descriptor
}

type NodeBuilder func(spec domain.ProcessorSpec) (domain.NodeProcessor, error)
type FileBuilder func(spec domain.ProcessorSpec) (domain.FileProcessor, error)

type descriptorKey struct {
	stage    domain.Stage
	typeName string
}

func NewRegistry() *Registry {
	return &Registry{
		nodeBuilders: map[string]NodeBuilder{},
		fileBuilders: map[string]FileBuilder{},
		descriptors:  map[descriptorKey]Descriptor{},
	}
}

func (r *Registry) RegisterNode(typeName string, build NodeBuilder) {
	r.nodeBuilders[typeName] = build
	delete(r.descriptors, descriptorKey{stage: domain.StageNodes, typeName: typeName})
}

func (r *Registry) RegisterFile(typeName string, build FileBuilder) {
	r.fileBuilders[typeName] = build
	delete(r.descriptors, descriptorKey{stage: domain.StageFile, typeName: typeName})
}

// RegisterNodeWithDescriptor registers a node builder and its owner-maintained
// descriptor as one operation.
func (r *Registry) RegisterNodeWithDescriptor(typeName string, build NodeBuilder, descriptor Descriptor) {
	descriptor.Type = typeName
	descriptor.Stage = domain.StageNodes
	r.nodeBuilders[typeName] = build
	r.descriptors[descriptorKey{stage: domain.StageNodes, typeName: typeName}] = cloneDescriptor(descriptor)
}

// RegisterFileWithDescriptor registers a file builder and its owner-maintained
// descriptor as one operation.
func (r *Registry) RegisterFileWithDescriptor(typeName string, build FileBuilder, descriptor Descriptor) {
	descriptor.Type = typeName
	descriptor.Stage = domain.StageFile
	r.fileBuilders[typeName] = build
	r.descriptors[descriptorKey{stage: domain.StageFile, typeName: typeName}] = cloneDescriptor(descriptor)
}

// RegisterTypedNode registers a node processor whose parameters decode into P.
// It automatically sets ParamsPrototype to the zero value of P when unset,
// decodes spec.Params with UnmarshalParams, and normalizes configuration errors
// to CodeProcessorConfigInvalid with Processor populated.
func (r *Registry) RegisterTypedNode[P any](typeName string, descriptor Descriptor, build func(P) (domain.NodeProcessor, error)) {
	if descriptor.ParamsPrototype == nil {
		var zero P
		descriptor.ParamsPrototype = zero
	}
	var wrapped NodeBuilder
	if build != nil {
		wrapped = func(spec domain.ProcessorSpec) (domain.NodeProcessor, error) {
			var params P
			if err := UnmarshalParams(spec, &params); err != nil {
				return nil, err
			}
			proc, err := build(params)
			if err != nil {
				return nil, wrapConfigErr(spec.Type, err)
			}
			return proc, nil
		}
	}
	r.RegisterNodeWithDescriptor(typeName, wrapped, descriptor)
}

// RegisterTypedFile registers a file processor whose parameters decode into P.
// It automatically sets ParamsPrototype to the zero value of P when unset,
// decodes spec.Params with UnmarshalParams, and normalizes configuration errors
// to CodeProcessorConfigInvalid with Processor populated.
func (r *Registry) RegisterTypedFile[P any](typeName string, descriptor Descriptor, build func(P) (domain.FileProcessor, error)) {
	if descriptor.ParamsPrototype == nil {
		var zero P
		descriptor.ParamsPrototype = zero
	}
	var wrapped FileBuilder
	if build != nil {
		wrapped = func(spec domain.ProcessorSpec) (domain.FileProcessor, error) {
			var params P
			if err := UnmarshalParams(spec, &params); err != nil {
				return nil, err
			}
			proc, err := build(params)
			if err != nil {
				return nil, wrapConfigErr(spec.Type, err)
			}
			return proc, nil
		}
	}
	r.RegisterFileWithDescriptor(typeName, wrapped, descriptor)
}

// Descriptors returns stable copies ordered by stage, then processor type.
func (r *Registry) Descriptors() []Descriptor {
	out := make([]Descriptor, 0, len(r.descriptors))
	for _, descriptor := range r.descriptors {
		out = append(out, cloneDescriptor(descriptor))
	}
	slices.SortFunc(out, func(a, b Descriptor) int {
		return cmp.Or(cmp.Compare(a.Stage, b.Stage), cmp.Compare(a.Type, b.Type))
	})
	return out
}

// PublicDescriptors returns only processor schemas intended for public flows.
func (r *Registry) PublicDescriptors() []Descriptor {
	descriptors := r.Descriptors()
	public := make([]Descriptor, 0, len(descriptors))
	for _, descriptor := range descriptors {
		if descriptor.Public {
			public = append(public, descriptor)
		}
	}
	return public
}

func (r *Registry) HasNode(typeName string) bool { _, ok := r.nodeBuilders[typeName]; return ok }
func (r *Registry) HasFile(typeName string) bool { _, ok := r.fileBuilders[typeName]; return ok }

func (r *Registry) NodeTypes() []string {
	return sortedKeys(r.nodeBuilders)
}

func (r *Registry) FileTypes() []string {
	return sortedKeys(r.fileBuilders)
}

// ResolveStage infers the stage for spec when spec.Stage is empty.
// Returns processor_config_invalid when inference is ambiguous, and
// processor_unknown when the type is not registered for any stage.
func (r *Registry) ResolveStage(spec domain.ProcessorSpec) (domain.Stage, error) {
	if spec.Stage != "" {
		return spec.Stage, nil
	}
	stages := []domain.Stage{}
	if r.HasNode(spec.Type) {
		stages = append(stages, domain.StageNodes)
	}
	if r.HasFile(spec.Type) {
		stages = append(stages, domain.StageFile)
	}
	switch len(stages) {
	case 0:
		return "", &domain.AppError{
			Code:      domain.CodeProcessorUnknown,
			Message:   fmt.Sprintf("processor type %q not registered for any stage", spec.Type),
			Processor: spec.Type,
		}
	case 1:
		return stages[0], nil
	default:
		return "", &domain.AppError{
			Code:      domain.CodeProcessorConfigInvalid,
			Message:   fmt.Sprintf("processor type %q registered for multiple stages, stage must be set explicitly", spec.Type),
			Processor: spec.Type,
		}
	}
}

// BuildNode constructs a NodeProcessor for spec.
func (r *Registry) BuildNode(spec domain.ProcessorSpec) (domain.NodeProcessor, error) {
	if err := domain.ValidateProcessorParameters([]domain.ProcessorSpec{spec}); err != nil {
		return nil, domain.WrapError(domain.CodeProcessorConfigInvalid, "invalid processor parameters", err)
	}
	b, ok := r.nodeBuilders[spec.Type]
	if !ok {
		return nil, &domain.AppError{
			Code:      domain.CodeProcessorUnknown,
			Message:   fmt.Sprintf("node processor %q not registered", spec.Type),
			Processor: spec.Type,
		}
	}
	return b(spec)
}

// BuildFile constructs a FileProcessor for spec.
func (r *Registry) BuildFile(spec domain.ProcessorSpec) (domain.FileProcessor, error) {
	if err := domain.ValidateProcessorParameters([]domain.ProcessorSpec{spec}); err != nil {
		return nil, domain.WrapError(domain.CodeProcessorConfigInvalid, "invalid processor parameters", err)
	}
	b, ok := r.fileBuilders[spec.Type]
	if !ok {
		return nil, &domain.AppError{
			Code:      domain.CodeProcessorUnknown,
			Message:   fmt.Sprintf("file processor %q not registered", spec.Type),
			Processor: spec.Type,
		}
	}
	return b(spec)
}

func wrapConfigErr(processorType string, err error) error {
	if err == nil {
		return nil
	}
	if appErr, ok := errors.AsType[*domain.AppError](err); ok {
		if appErr.Processor == "" {
			appErr.Processor = processorType
		}
		return appErr
	}
	return &domain.AppError{
		Code:      domain.CodeProcessorConfigInvalid,
		Message:   err.Error(),
		Processor: processorType,
	}
}

func sortedKeys[T any](m map[string]T) []string {
	if len(m) == 0 {
		return []string{}
	}
	return slices.Sorted(maps.Keys(m))
}
