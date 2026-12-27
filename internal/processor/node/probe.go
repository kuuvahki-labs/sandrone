package node

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

type ProbeParams struct {
	domain.ProbeOptions
	FailMode string `json:"fail_mode,omitempty" jsonschema:"Treatment of nodes that fail probing" enum:"keep,drop,error" default:"keep"`
	Annotate bool   `json:"annotate,omitzero" jsonschema:"Write probe result fields into node metadata"`
	Sort     string `json:"sort,omitempty" jsonschema:"Optional result ordering" enum:"duration"`
}

type probeProc struct {
	prober ProbeRunner
	params ProbeParams
}

func buildProbe(prober ProbeRunner) func(ProbeParams) (domain.NodeProcessor, error) {
	return func(params ProbeParams) (domain.NodeProcessor, error) {
		params.FailMode = cmp.Or(strings.ToLower(strings.TrimSpace(params.FailMode)), "keep")
		switch params.FailMode {
		case "keep", "drop", "error":
		default:
			return nil, fmt.Errorf("unsupported probe fail_mode %q", params.FailMode)
		}
		params.Sort = strings.ToLower(strings.TrimSpace(params.Sort))
		switch params.Sort {
		case "", "duration":
		default:
			return nil, fmt.Errorf("unsupported probe sort %q", params.Sort)
		}
		params.Method = string(probeMethod(params.Method))
		switch domain.ProbeMethod(params.Method) {
		case "", domain.ProbeTCPConnect, domain.ProbeUDPNTP, domain.ProbeURLTest:
		default:
			return nil, fmt.Errorf("unsupported probe method %q", params.Method)
		}
		if prober == nil {
			return nil, errors.New("probe processor requires a probe runner")
		}
		return &probeProc{prober: prober, params: params}, nil
	}
}

func (p *probeProc) Name() string { return "probe" }

func (p *probeProc) ApplyNodes(ctx context.Context, in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	if availability, ok := p.prober.(probeAvailability); ok && !availability.ProbeAvailable() {
		return domain.NodeProcessOutput{
			Nodes: append([]domain.NodeIR{}, in.Nodes...),
			Warnings: []domain.Warning{{
				Code:    "probe_skipped_backend_unavailable",
				Message: "probe processor skipped because no probe backend is available",
				Source:  "probe",
			}},
		}, nil
	}
	duplicateGroups, affectedNodes := duplicateNodeNameCounts(in.Nodes)
	if duplicateGroups > 0 {
		return domain.NodeProcessOutput{
			Nodes: append([]domain.NodeIR{}, in.Nodes...),
			Warnings: []domain.Warning{{
				Code:    "probe_skipped_duplicate_node_names",
				Message: fmt.Sprintf("probe skipped because duplicate node names were detected: groups=%d affected_nodes=%d", duplicateGroups, affectedNodes),
				Source:  "probe",
			}},
		}, nil
	}
	nodes := append([]domain.NodeIR{}, in.Nodes...)
	domain.AssignNodeRuntimeIDs(nodes)
	req := p.params.ToRequest(domain.NodeInput{
		Name:  in.Context.InputName,
		Type:  "inline_nodes",
		Nodes: nodes,
		Meta:  maps.Clone(in.Context.Meta),
	}, in.Request.Meta)
	result, err := p.prober.Probe(ctx, req)
	if err != nil {
		return domain.NodeProcessOutput{}, err
	}
	if result == nil {
		return domain.NodeProcessOutput{}, &domain.AppError{
			Code:      domain.CodeNodeProcessorFailed,
			Message:   "probe runner returned nil result",
			Processor: "probe",
		}
	}
	if len(result.Results) != len(nodes) {
		return domain.NodeProcessOutput{}, &domain.AppError{
			Code:      domain.CodeNodeProcessorFailed,
			Message:   fmt.Sprintf("probe result count %d does not match node count %d", len(result.Results), len(nodes)),
			Processor: "probe",
		}
	}
	resultsByRuntimeID := make(map[string]domain.NodeProbeResult, len(result.Results))
	for _, probeResult := range result.Results {
		if probeResult.RuntimeID == "" {
			return domain.NodeProcessOutput{}, &domain.AppError{Code: domain.CodeNodeProcessorFailed, Message: "probe result is missing runtime_id", Processor: "probe"}
		}
		if _, exists := resultsByRuntimeID[probeResult.RuntimeID]; exists {
			return domain.NodeProcessOutput{}, &domain.AppError{Code: domain.CodeNodeProcessorFailed, Message: fmt.Sprintf("duplicate probe result runtime_id %q", probeResult.RuntimeID), Processor: "probe"}
		}
		resultsByRuntimeID[probeResult.RuntimeID] = probeResult
	}
	items := make([]probeItem, 0, len(nodes))
	for i, node := range nodes {
		probeResult, ok := resultsByRuntimeID[domain.NodeRuntimeID(node)]
		if !ok {
			return domain.NodeProcessOutput{}, &domain.AppError{Code: domain.CodeNodeProcessorFailed, Message: fmt.Sprintf("probe result missing for node %q", node.Name), Processor: "probe"}
		}
		failed := !probeResult.Alive && probeResult.ErrorCode != string(domain.CodeProbeNodeUnsupported)
		if p.params.FailMode == "error" && failed {
			return domain.NodeProcessOutput{}, &domain.AppError{
				Code:      domain.CodeNodeProcessorFailed,
				Message:   fmt.Sprintf("probe failed for node %q", node.Name),
				Processor: "probe",
				Cause:     fmt.Errorf("%s: %s", probeResult.ErrorCode, probeResult.Error),
			}
		}
		if p.params.FailMode == "drop" && !probeResult.Alive {
			continue
		}
		outNode := node
		if p.params.Annotate {
			outNode.Meta = annotateProbeMeta(outNode.Meta, probeResult)
		} else if outNode.Meta != nil {
			outNode.Meta = maps.Clone(outNode.Meta)
		}
		items = append(items, probeItem{
			node:   outNode,
			result: probeResult,
			index:  i,
		})
	}
	if p.params.Sort == "duration" {
		slices.SortStableFunc(items, func(leftItem, rightItem probeItem) int {
			left := leftItem.result
			right := rightItem.result
			if order := cmp.Compare(probeResultSortOrder(left), probeResultSortOrder(right)); order != 0 {
				return order
			}
			if left.Alive && right.Alive && left.DurationMS != right.DurationMS {
				return cmp.Compare(left.DurationMS, right.DurationMS)
			}
			return cmp.Compare(leftItem.index, rightItem.index)
		})
	}
	out := make([]domain.NodeIR, len(items))
	for i, item := range items {
		out[i] = item.node
	}
	return domain.NodeProcessOutput{
		Nodes:    out,
		Warnings: append([]domain.Warning{}, result.Report.Warnings...),
	}, nil
}

func duplicateNodeNameCounts(nodes []domain.NodeIR) (groups int, affected int) {
	counts := make(map[string]int, len(nodes))
	for _, node := range nodes {
		counts[node.Name]++
	}
	for _, count := range counts {
		if count < 2 {
			continue
		}
		groups++
		affected += count
	}
	return groups, affected
}

type probeItem struct {
	node   domain.NodeIR
	result domain.NodeProbeResult
	index  int
}

func probeResultSortOrder(result domain.NodeProbeResult) int {
	if result.Alive {
		return 0
	}
	if result.ErrorCode == string(domain.CodeProbeNodeUnsupported) {
		return 1
	}
	return 2
}

func annotateProbeMeta(meta map[string]string, result domain.NodeProbeResult) map[string]string {
	out := maps.Clone(meta)
	if out == nil {
		out = map[string]string{}
	}
	maps.DeleteFunc(out, func(key, _ string) bool {
		return strings.HasPrefix(key, "probe.")
	})
	out["probe.method"] = result.Method
	if result.Core != "" {
		out["probe.core"] = result.Core
	}
	if result.Target != "" {
		out["probe.target"] = result.Target
	}
	out["probe.alive"] = strconv.FormatBool(result.Alive)
	if result.DurationMS > 0 {
		out["probe.duration_ms"] = strconv.Itoa(result.DurationMS)
	}
	if !result.CheckedAt.IsZero() {
		out["probe.checked_at"] = result.CheckedAt.Format(time.RFC3339Nano)
	}
	if result.ErrorCode != "" {
		out["probe.error_code"] = result.ErrorCode
	}
	return out
}

func probeMethod(value string) domain.ProbeMethod {
	return domain.ProbeMethod(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "-", "_"))
}
