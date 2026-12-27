package processor_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/processor"
)

func TestRegistryBuildUnknownProcessors(t *testing.T) {
	r := processor.NewRegistry()
	_, err := r.BuildNode(domain.ProcessorSpec{Type: "missing"})
	require.Error(t, err)
	require.True(t, domain.IsCode(err, domain.CodeProcessorUnknown))

	_, err = r.BuildFile(domain.ProcessorSpec{Type: "missing"})
	require.Error(t, err)
	require.True(t, domain.IsCode(err, domain.CodeProcessorUnknown))
}

func TestRegistryResolveStageInference(t *testing.T) {
	r := processor.NewRegistry()
	r.RegisterNode("only_nodes", func(spec domain.ProcessorSpec) (domain.NodeProcessor, error) {
		return &nodeStub{name: "only_nodes", fn: func(in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
			return domain.NodeProcessOutput{Nodes: in.Nodes}, nil
		}}, nil
	})
	stage, err := r.ResolveStage(domain.ProcessorSpec{Type: "only_nodes"})
	require.NoError(t, err)
	require.Equal(t, domain.StageNodes, stage)

	_, err = r.ResolveStage(domain.ProcessorSpec{Type: "absent"})
	require.Error(t, err)
	require.True(t, domain.IsCode(err, domain.CodeProcessorUnknown))
}

func TestRegistryRegisterTypedNormalizesPrototypeAndConfigErrors(t *testing.T) {
	type customParams struct {
		Prefix string `json:"prefix"`
	}
	r := processor.NewRegistry()
	r.RegisterTypedNode("prefix_test", processor.Descriptor{Description: "test", Public: true}, func(params customParams) (domain.NodeProcessor, error) {
		if params.Prefix == "" {
			return nil, errors.New("prefix is required")
		}
		return &nodeStub{name: "prefix_test", fn: func(in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
			return domain.NodeProcessOutput{Nodes: in.Nodes}, nil
		}}, nil
	})

	descriptors := r.Descriptors()
	require.Len(t, descriptors, 1)
	require.IsType(t, customParams{}, descriptors[0].ParamsPrototype)

	_, err := r.BuildNode(domain.ProcessorSpec{Type: "prefix_test"})
	var appErr *domain.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, domain.CodeProcessorConfigInvalid, appErr.Code)
	require.Equal(t, "prefix_test", appErr.Processor)
	require.Equal(t, "prefix is required", appErr.Message)

	_, err = r.BuildNode(domain.ProcessorSpec{Type: "prefix_test", Params: rawParams(t, map[string]any{"unknown": "x"})})
	require.True(t, domain.IsCode(err, domain.CodeProcessorConfigInvalid))
}
