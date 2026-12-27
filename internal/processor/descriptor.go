package processor

import (
	"slices"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/jsonvalue"
)

// Effects identifies externally observable work a processor can perform.
type Effects struct {
	Probes      bool `json:"probes,omitzero"`
	RemoteReads bool `json:"remote_reads,omitzero"`
	RunsScript  bool `json:"runs_script,omitzero"`
}

// Descriptor is owner-maintained metadata for a registered processor.
// ParamsPrototype is descriptive only; the registered builder remains the
// final authority for parameter validation.
type Descriptor struct {
	Type            string
	Stage           domain.Stage
	Description     string
	ParamsPrototype any
	Effects         Effects
	Examples        []map[string]any
	ErrorCodes      []domain.ErrorCode
	Public          bool
}

func cloneDescriptor(descriptor Descriptor) Descriptor {
	descriptor.Examples = jsonvalue.CloneMaps(descriptor.Examples)
	descriptor.ErrorCodes = slices.Clone(descriptor.ErrorCodes)
	return descriptor
}
