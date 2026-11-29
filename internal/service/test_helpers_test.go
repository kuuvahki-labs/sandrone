package service_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/probe"
)

func raw(t *testing.T, v any) jsontext.Value {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}

func completeTypedSettings(t *testing.T, settings map[string]any) jsontext.Value {
	t.Helper()
	complete := make(map[string]any, len(settings)+3)
	for name, value := range settings {
		complete[name] = value
	}
	for _, name := range []string{"groups", "rule_sets", "rules"} {
		if _, ok := complete[name]; !ok {
			complete[name] = []any{}
		}
	}
	return raw(t, complete)
}

func params(t *testing.T, m map[string]any) domain.Parameters[jsontext.Value] {
	t.Helper()
	out := domain.Parameters[jsontext.Value]{}
	for k, v := range m {
		if k == "args" {
			if values, ok := v.(map[string]string); ok {
				entries := domain.Parameters[string]{}
				for name, value := range values {
					entries = append(entries, domain.Parameter[string]{Key: name, Value: value, Enabled: true})
				}
				v = entries
			}
			if values, ok := v.(map[string]any); ok {
				entries := domain.Parameters[any]{}
				for name, value := range values {
					entries = append(entries, domain.Parameter[any]{Key: name, Value: value, Enabled: true})
				}
				v = entries
			}
		}
		b, err := json.Marshal(v)
		require.NoError(t, err)
		out = append(out,
			domain.Parameter[jsontext.Value]{Key: k, Value: b, Enabled: true})
	}
	return out

}

func inlineScriptSource(content string) map[string]any {
	return map[string]any{"type": "inline", "content": content}
}

func fileScriptSource(name string) map[string]any {
	return map[string]any{"type": "file", "name": name}
}

type targetRecorder struct {
	targets *[]string
}

func (p targetRecorder) Name() string { return "record_target" }

func (p targetRecorder) ApplyNodes(_ context.Context, in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	*p.targets = append(*p.targets, in.Target)
	return domain.NodeProcessOutput{Nodes: append([]domain.NodeIR{}, in.Nodes...)}, nil
}

type fakeProbeEngine struct {
	probe func(context.Context, domain.ProbeRequest, []domain.NodeIR, ...probe.Payload) (*domain.ProbeResult, error)
}

func (e fakeProbeEngine) Probe(ctx context.Context, req domain.ProbeRequest, nodes []domain.NodeIR, payloads ...probe.Payload) (*domain.ProbeResult, error) {
	result, err := e.probe(ctx, req, nodes, payloads...)
	if err != nil || result == nil {
		return result, err
	}
	for index := range result.Results {
		if result.Results[index].RuntimeID == "" && index < len(nodes) {
			result.Results[index].RuntimeID = domain.NodeRuntimeID(nodes[index])
		}
	}
	return result, nil
}

type stubTagProcessor struct{}

func (stubTagProcessor) Name() string { return "tag_x" }

func (stubTagProcessor) ApplyNodes(_ context.Context, in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	out := make([]domain.NodeIR, len(in.Nodes))
	for i, n := range in.Nodes {
		n.Tags = append(append([]string{}, n.Tags...), "x")
		out[i] = n
	}
	return domain.NodeProcessOutput{Nodes: out}, nil
}

func setParam(values domain.Parameters[jsontext.Value], key string, value jsontext.Value) domain.Parameters[jsontext.Value] {
	for i := range values {
		if values[i].Key == key {
			values[i].Value = value
			return values
		}
	}
	return append(values, domain.Parameter[jsontext.Value]{Key: key, Value: value, Enabled: true})
}
func withoutParam(values domain.Parameters[jsontext.Value], key string) domain.Parameters[jsontext.Value] {
	out := domain.Parameters[jsontext.Value]{}
	for _, entry := range values {
		if entry.Key != key {
			out = append(out, entry)
		}
	}
	return out
}
