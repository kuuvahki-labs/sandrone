package processor_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/processor"
	fileproc "github.com/kuuvahki-labs/sandrone/internal/processor/file"
	nodeproc "github.com/kuuvahki-labs/sandrone/internal/processor/node"
	scriptproc "github.com/kuuvahki-labs/sandrone/internal/processor/script"
	"github.com/kuuvahki-labs/sandrone/internal/service"
)

func TestRegistryBuiltInDescriptors(t *testing.T) {
	registry := processor.NewRegistry()
	nodeproc.Register(registry)
	fileproc.Register(registry)
	scriptproc.Register(registry)

	descriptors := registry.Descriptors()
	require.Equal(t, []string{
		"file:inject_nodes",
		"file:json_patch",
		"file:merge",
		"file:script",
		"file:template",
		"file:yaml_patch",
		"nodes:dedup",
		"nodes:filter",
		"nodes:probe",
		"nodes:quick_settings",
		"nodes:rename",
		"nodes:script",
		"nodes:sort",
	}, descriptorKeys(descriptors))

	require.True(t, registry.HasFile("inject_nodes"), "inject_nodes must remain executable")
	require.NotContains(t, descriptorKeys(registry.PublicDescriptors()), "file:inject_nodes")
}

func TestRegistryPublicDescriptorExamplesBuild(t *testing.T) {
	registry := service.New().Registry()
	for _, descriptor := range registry.PublicDescriptors() {
		t.Run(string(descriptor.Stage)+"/"+descriptor.Type, func(t *testing.T) {
			require.NotEmpty(t, descriptor.Examples)
			for index, example := range descriptor.Examples {
				spec := domain.ProcessorSpec{
					Type: descriptor.Type, Stage: descriptor.Stage, Params: rawParams(t, example),
				}
				switch descriptor.Stage {
				case domain.StageNodes:
					_, err := registry.BuildNode(spec)
					require.NoError(t, err, "example %d", index)
				case domain.StageFile:
					_, err := registry.BuildFile(spec)
					require.NoError(t, err, "example %d", index)
				default:
					t.Fatalf("unexpected stage %q", descriptor.Stage)
				}
			}
		})
	}
}

func TestRegistryDescriptorOrderIsStableByStageThenType(t *testing.T) {
	registry := processor.NewRegistry()
	registry.RegisterNodeWithDescriptor("zeta", nil, processor.Descriptor{Description: "z", ParamsPrototype: struct{}{}, Examples: []map[string]any{{}}})
	registry.RegisterFileWithDescriptor("alpha", nil, processor.Descriptor{Description: "a", ParamsPrototype: struct{}{}, Examples: []map[string]any{{}}})
	registry.RegisterNodeWithDescriptor("alpha", nil, processor.Descriptor{Description: "a", ParamsPrototype: struct{}{}, Examples: []map[string]any{{}}})

	require.Equal(t, []string{"file:alpha", "nodes:alpha", "nodes:zeta"}, descriptorKeys(registry.Descriptors()))
}

func TestLegacyRegistrationDoesNotAdvertiseUndocumentedSchema(t *testing.T) {
	registry := processor.NewRegistry()
	registry.RegisterNodeWithDescriptor("owned", nil, processor.Descriptor{
		Description: "owned", ParamsPrototype: struct{}{}, Examples: []map[string]any{{}}, Public: true,
	})

	registry.RegisterNode("owned", nil)
	registry.RegisterFile("custom", nil)

	require.Empty(t, registry.Descriptors())
}

func descriptorKeys(descriptors []processor.Descriptor) []string {
	keys := make([]string, len(descriptors))
	for i, descriptor := range descriptors {
		keys[i] = string(descriptor.Stage) + ":" + descriptor.Type
	}
	return keys
}
