package service

import (
	"context"
	"reflect"
	"time"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/mihomo"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

const (
	subscriptionPreviewStatusAdded     = "added"
	subscriptionPreviewStatusModified  = "modified"
	subscriptionPreviewStatusRemoved   = "removed"
	subscriptionPreviewStatusUnchanged = "unchanged"
)

func (s *Service) PreviewSubscription(ctx context.Context, name string, args ...map[string]string) (*domain.SubscriptionPreviewResult, error) {
	return s.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{
		Name:    name,
		Request: domain.RequestInfo{Args: optionalRequestArgs(args...)},
	})
}

func (s *Service) PreviewSubscriptionRequest(ctx context.Context, req domain.SubscriptionPreviewRequest) (*domain.SubscriptionPreviewResult, error) {
	ctx = s.withResourceReads(ctx)
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	if req.Refresh {
		ctx = withCacheReadBypass(ctx)
	}
	sub, err := s.loadSubscription(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	ctx = withSubscriptionCacheOwner(ctx, sub.Name)
	execution, err := s.executeSubscription(ctx, sub, subscriptionExecutionRequest{
		Name:    sub.Name,
		Request: req.Request,
		Refresh: req.Refresh,
	}, newSubscriptionExecutionState())
	if err != nil {
		return nil, err
	}
	before, after := execution.Before, execution.After
	report := domain.Report{
		Dependencies: append([]domain.ResourceRef{}, after.Dependencies...),
		Warnings:     append([]domain.Warning{}, after.Warnings...),
	}
	for _, source := range after.Sources {
		report.SourceRefs = append(report.SourceRefs, source.SourceRefs...)
	}
	report = s.prepareReport("subscription_preview", report)

	nodes, counts := diffPreviewNodes(before.Nodes, after.Nodes)
	attachPreviewTargetNames(nodes, "shadowrocket", mihomo.PreviewNodeNames(after.Nodes))
	probeByRuntimeID, probeSummary := summarizePreviewProbes(execution.Probes)
	attachPreviewNodeProbes(nodes, probeByRuntimeID)
	var inputs []domain.SubscriptionPreviewInput
	if sub.Type == domain.SubscriptionTypeCollection && len(execution.Inputs) > 0 {
		attachPreviewNodeInputs(nodes, execution.Inputs)
		inputs = summarizePreviewInputs(execution.Inputs, after.Nodes, probeByRuntimeID, probeSummary != nil)
	}
	return &domain.SubscriptionPreviewResult{
		SubscriptionName:    sub.Name,
		Type:                sub.Type,
		Format:              sub.Format,
		BeforeCount:         len(before.Nodes),
		AfterCount:          len(after.Nodes),
		StatusCounts:        counts,
		Inputs:              inputs,
		Probe:               probeSummary,
		Nodes:               nodes,
		Report:              report,
		SnapshotCacheStatus: execution.snapshotCacheStatus,
	}, nil
}

func summarizePreviewProbes(batches []subscriptionProbeBatch) (map[string]domain.NodeProbeResult, *domain.SubscriptionPreviewProbeSummary) {
	if len(batches) == 0 {
		return nil, nil
	}
	latest := map[string]domain.NodeProbeResult{}
	order := []string{}
	method := ""
	core := ""
	mixedMethod := false
	mixedCore := false
	for batchIndex, batch := range batches {
		batchMethod := batch.Method
		batchCore := batch.Core
		for _, item := range batch.Results {
			if batchMethod == "" && item.Method != "" {
				batchMethod = item.Method
			}
			if batchCore == "" && item.Core != "" {
				batchCore = item.Core
			}
			if item.RuntimeID == "" {
				continue
			}
			if _, exists := latest[item.RuntimeID]; !exists {
				order = append(order, item.RuntimeID)
			}
			latest[item.RuntimeID] = item
		}
		if batchIndex == 0 {
			method = batchMethod
			core = batchCore
			continue
		}
		if batchMethod != method {
			mixedMethod = true
		}
		if batchCore != core {
			mixedCore = true
		}
	}
	summary := &domain.SubscriptionPreviewProbeSummary{
		TotalCount: len(order),
	}
	if !mixedMethod {
		summary.Method = method
	}
	if !mixedCore {
		summary.Core = core
	}
	var latestCheckedAt time.Time
	for _, id := range order {
		item := latest[id]
		if item.CacheHit {
			summary.CacheHitCount++
		}
		if item.CheckedAt.After(latestCheckedAt) {
			latestCheckedAt = item.CheckedAt
		}
		switch {
		case item.Alive:
			summary.AliveCount++
		case item.ErrorCode == string(domain.CodeProbeNodeUnsupported):
			summary.UnsupportedCount++
		default:
			summary.FailedCount++
		}
	}
	summary.CheckedAt = latestCheckedAt
	return latest, summary
}

func attachPreviewNodeProbes(diffs []domain.SubscriptionPreviewNodeDiff, probeByRuntimeID map[string]domain.NodeProbeResult) {
	if len(probeByRuntimeID) == 0 {
		return
	}
	for index := range diffs {
		obs, ok := probeByRuntimeID[diffs[index].RuntimeID]
		if !ok {
			continue
		}
		diffs[index].Probe = &domain.SubscriptionPreviewNodeProbe{
			Alive:      obs.Alive,
			DurationMS: obs.DurationMS,
			Method:     obs.Method,
			Core:       obs.Core,
			Target:     obs.Target,
			CacheHit:   obs.CacheHit,
			CheckedAt:  obs.CheckedAt,
			ErrorCode:  obs.ErrorCode,
		}
	}
}

func attachPreviewNodeInputs(diffs []domain.SubscriptionPreviewNodeDiff, traces []subscriptionInputTrace) {
	inputByRuntimeID := map[string]int{}
	for _, trace := range traces {
		for _, id := range trace.RuntimeIDs {
			if id != "" {
				inputByRuntimeID[id] = trace.Index
			}
		}
	}
	for index := range diffs {
		inputIndex, ok := inputByRuntimeID[diffs[index].RuntimeID]
		if !ok {
			continue
		}
		idx := inputIndex
		diffs[index].InputIndex = &idx
	}
}

func summarizePreviewInputs(
	traces []subscriptionInputTrace,
	afterNodes []domain.NodeIR,
	probeByRuntimeID map[string]domain.NodeProbeResult,
	hasProbe bool,
) []domain.SubscriptionPreviewInput {
	afterSet := make(map[string]struct{}, len(afterNodes))
	for _, node := range afterNodes {
		if id := domain.NodeRuntimeID(node); id != "" {
			afterSet[id] = struct{}{}
		}
	}
	out := make([]domain.SubscriptionPreviewInput, 0, len(traces))
	for _, trace := range traces {
		item := domain.SubscriptionPreviewInput{
			Index:       trace.Index,
			Name:        trace.Name,
			Kind:        trace.Kind,
			RefName:     trace.RefName,
			BeforeCount: len(trace.RuntimeIDs),
		}
		if trace.Error != nil {
			errCopy := *trace.Error
			item.Error = &errCopy
			item.Status = domain.SubscriptionPreviewInputStatusError
			out = append(out, item)
			continue
		}
		for _, id := range trace.RuntimeIDs {
			if _, ok := afterSet[id]; ok {
				item.AfterCount++
			}
		}
		if item.AfterCount == 0 {
			item.Status = domain.SubscriptionPreviewInputStatusEmpty
		} else {
			item.Status = domain.SubscriptionPreviewInputStatusOK
		}
		if hasProbe {
			probeCounts := &domain.SubscriptionPreviewInputProbe{}
			probedAny := false
			for _, id := range trace.RuntimeIDs {
				obs, ok := probeByRuntimeID[id]
				if !ok {
					continue
				}
				probedAny = true
				switch {
				case obs.Alive:
					probeCounts.AliveCount++
				case obs.ErrorCode == string(domain.CodeProbeNodeUnsupported):
					probeCounts.UnsupportedCount++
				default:
					probeCounts.FailedCount++
				}
			}
			if probedAny {
				item.Probe = probeCounts
			}
		}
		out = append(out, item)
	}
	return out
}

func attachPreviewTargetNames(diffs []domain.SubscriptionPreviewNodeDiff, target string, names []string) {
	afterIndex := 0
	for index := range diffs {
		if diffs[index].After == nil {
			continue
		}
		if afterIndex >= len(names) {
			return
		}
		diffs[index].TargetNames = map[string]string{target: names[afterIndex]}
		afterIndex++
	}
}

func diffPreviewNodes(before, after []domain.NodeIR) ([]domain.SubscriptionPreviewNodeDiff, map[string]int) {
	counts := map[string]int{
		subscriptionPreviewStatusAdded:     0,
		subscriptionPreviewStatusModified:  0,
		subscriptionPreviewStatusRemoved:   0,
		subscriptionPreviewStatusUnchanged: 0,
	}
	ops := previewDiffOps(before, after)
	diffs := make([]domain.SubscriptionPreviewNodeDiff, 0, len(ops))
	for _, op := range ops {
		switch op.Kind {
		case previewDiffOpMatch:
			beforeNode := before[op.BeforeIndex]
			afterNode := after[op.AfterIndex]
			status := subscriptionPreviewStatusUnchanged
			if !previewNodeNativeEqual(beforeNode, afterNode) {
				status = subscriptionPreviewStatusModified
			}
			counts[status]++
			diffs = append(diffs, domain.SubscriptionPreviewNodeDiff{
				RuntimeID: domain.NodeRuntimeID(beforeNode),
				Status:    status,
				Before:    clonePreviewNode(beforeNode),
				After:     clonePreviewNode(afterNode),
			})
		case previewDiffOpRemove:
			counts[subscriptionPreviewStatusRemoved]++
			diffs = append(diffs, domain.SubscriptionPreviewNodeDiff{
				RuntimeID: domain.NodeRuntimeID(before[op.BeforeIndex]),
				Status:    subscriptionPreviewStatusRemoved,
				Before:    clonePreviewNode(before[op.BeforeIndex]),
			})
		case previewDiffOpAdd:
			counts[subscriptionPreviewStatusAdded]++
			diffs = append(diffs, domain.SubscriptionPreviewNodeDiff{
				RuntimeID: domain.NodeRuntimeID(after[op.AfterIndex]),
				Status:    subscriptionPreviewStatusAdded,
				After:     clonePreviewNode(after[op.AfterIndex]),
			})
		}
	}
	return diffs, counts
}

func previewDiffOps(before, after []domain.NodeIR) []previewDiffStep {
	beforeToAfter, afterToBefore := matchPreviewNodes(before, after)
	steps := make([]previewDiffStep, 0, max(len(before), len(after)))
	removedEmitted := make([]bool, len(before))
	emitRemovedBefore := func(limit int) {
		for beforeIndex := 0; beforeIndex < limit; beforeIndex++ {
			if beforeToAfter[beforeIndex] != -1 || removedEmitted[beforeIndex] {
				continue
			}
			steps = append(steps, previewDiffStep{Kind: previewDiffOpRemove, BeforeIndex: beforeIndex})
			removedEmitted[beforeIndex] = true
		}
	}
	for afterIndex := range after {
		beforeIndex := afterToBefore[afterIndex]
		if beforeIndex == -1 {
			steps = append(steps, previewDiffStep{Kind: previewDiffOpAdd, AfterIndex: afterIndex})
			continue
		}
		emitRemovedBefore(beforeIndex)
		steps = append(steps, previewDiffStep{Kind: previewDiffOpMatch, BeforeIndex: beforeIndex, AfterIndex: afterIndex})
	}
	emitRemovedBefore(len(before))
	return steps
}

func matchPreviewNodes(before, after []domain.NodeIR) ([]int, []int) {
	beforeToAfter := make([]int, len(before))
	for index := range beforeToAfter {
		beforeToAfter[index] = -1
	}
	afterToBefore := make([]int, len(after))
	for index := range afterToBefore {
		afterToBefore[index] = -1
	}
	beforeByRuntimeID := make(map[string]int, len(before))
	for beforeIndex, node := range before {
		runtimeID := domain.NodeRuntimeID(node)
		if runtimeID != "" {
			beforeByRuntimeID[runtimeID] = beforeIndex
		}
	}
	for afterIndex, node := range after {
		runtimeID := domain.NodeRuntimeID(node)
		beforeIndex, ok := beforeByRuntimeID[runtimeID]
		if !ok || runtimeID == "" || beforeToAfter[beforeIndex] != -1 {
			continue
		}
		beforeToAfter[beforeIndex] = afterIndex
		afterToBefore[afterIndex] = beforeIndex
	}
	return beforeToAfter, afterToBefore
}

func previewNodeNativeEqual(left, right domain.NodeIR) bool {
	return reflect.DeepEqual(previewNodeNativeFields(left), previewNodeNativeFields(right))
}

func previewNodeNativeFields(node domain.NodeIR) domain.NodeIR {
	domain.ClearNodeRuntimeID(&node)
	node.Tags = nil
	node.Meta = nil
	node.Lossy = false
	node.Warnings = nil
	node.SourceFormat = ""
	node.Hysteria = previewNativeHysteria(node.Hysteria)
	return node
}

func previewNativeHysteria(hysteria *domain.HysteriaOptions) *domain.HysteriaOptions {
	if hysteria == nil || reflect.DeepEqual(*hysteria, domain.HysteriaOptions{}) {
		return nil
	}
	return hysteria
}

type previewDiffOp byte

const (
	previewDiffOpRemove previewDiffOp = iota + 1
	previewDiffOpAdd
	previewDiffOpMatch
)

type previewDiffStep struct {
	Kind        previewDiffOp
	BeforeIndex int
	AfterIndex  int
}

func clonePreviewNode(node domain.NodeIR) *domain.NodeIR {
	cloned := node
	domain.ClearNodeRuntimeID(&cloned)
	return &cloned
}
