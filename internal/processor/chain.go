// Package processor registers and runs Sandrone processing stages.
package processor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

// SelectSpecs returns the subset of specs that belong to stage, preserving
// the original order. Specs with empty stage are routed using registry.ResolveStage.
func (r *Registry) SelectSpecs(specs []domain.ProcessorSpec, stage domain.Stage) ([]domain.ProcessorSpec, error) {
	out := make([]domain.ProcessorSpec, 0, len(specs))
	for _, spec := range specs {
		if !spec.IsEnabled() {
			continue
		}
		resolved, err := r.ResolveStage(spec)
		if err != nil {
			return nil, err
		}
		if resolved == stage {
			s := spec
			s.Stage = resolved
			out = append(out, s)
		}
	}
	return out, nil
}

// RunNodes constructs and executes the node processor chain.
// Specs unrelated to the nodes stage are skipped.
func (r *Registry) RunNodes(ctx context.Context, specs []domain.ProcessorSpec, in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	stageSpecs, err := r.SelectSpecs(specs, domain.StageNodes)
	if err != nil {
		return domain.NodeProcessOutput{Nodes: in.Nodes}, err
	}
	nodes, warnings, err := runStage(
		ctx,
		stageSpecs,
		domain.StageNodes,
		domain.CodeNodeProcessorFailed,
		cloneNodes(in.Nodes),
		func(cur []domain.NodeIR) int { return len(cur) },
		r.BuildNode,
		func(stageCtx context.Context, proc domain.NodeProcessor, cur []domain.NodeIR) ([]domain.NodeIR, []domain.Warning, error) {
			stageIn := in
			stageIn.Nodes = cur
			out, err := proc.ApplyNodes(stageCtx, stageIn)
			return out.Nodes, out.Warnings, err
		},
	)
	return domain.NodeProcessOutput{Nodes: nodes, Warnings: warnings}, err
}

// RunFile constructs and executes the file processor chain.
func (r *Registry) RunFile(ctx context.Context, specs []domain.ProcessorSpec, in domain.FileProcessInput) (domain.FileProcessOutput, error) {
	stageSpecs, err := r.SelectSpecs(specs, domain.StageFile)
	if err != nil {
		return domain.FileProcessOutput{File: in.File}, err
	}
	parts := cloneParts(in.Parts)
	fileDoc, warnings, err := runStage(
		ctx,
		stageSpecs,
		domain.StageFile,
		domain.CodeFileProcessorFailed,
		cloneFile(in.File),
		func(cur domain.FileDocument) int { return fileNodeCount(cur, parts) },
		r.BuildFile,
		func(stageCtx context.Context, proc domain.FileProcessor, cur domain.FileDocument) (domain.FileDocument, []domain.Warning, error) {
			stageIn := in
			stageIn.File = cur
			stageIn.Parts = parts
			out, err := proc.ApplyFile(stageCtx, stageIn)
			return out.File, out.Warnings, err
		},
	)
	return domain.FileProcessOutput{File: fileDoc, Warnings: warnings}, err
}

func runStage[P interface{ Name() string }, S any](
	ctx context.Context,
	stageSpecs []domain.ProcessorSpec,
	stage domain.Stage,
	failCode domain.ErrorCode,
	initial S,
	count func(S) int,
	build func(domain.ProcessorSpec) (P, error),
	apply func(context.Context, P, S) (S, []domain.Warning, error),
) (S, []domain.Warning, error) {
	state := initial
	var warnings []domain.Warning
	recorder := traceFromContext(ctx)
	for _, spec := range stageSpecs {
		stageCtx := ctx
		traceID := -1
		if recorder != nil {
			stageCtx, traceID = recorder.begin(ctx, spec, stage, count(state))
		}
		proc, err := build(spec)
		if err != nil {
			if recorder != nil {
				recorder.finish(traceID, count(state), nil, err)
			}
			return state, warnings, err
		}
		next, stepWarnings, err := apply(stageCtx, proc, state)
		if recorder != nil {
			recorder.finish(traceID, count(next), stepWarnings, err)
		}
		if err != nil {
			return state, warnings, wrapStageErr(failCode, proc.Name(), err)
		}
		state = next
		warnings = append(warnings, stepWarnings...)
	}
	return state, warnings, nil
}

func fileNodeCount(file domain.FileDocument, fallback []domain.FilePart) int {
	parts := file.Parts
	if parts == nil {
		parts = fallback
	}
	count := 0
	for _, part := range parts {
		count += len(part.Nodes)
	}
	return count
}

func wrapStageErr(code domain.ErrorCode, processor string, err error) error {
	if err == nil {
		return nil
	}
	if appErr, ok := errors.AsType[*domain.AppError](err); ok {
		if appErr.Processor == "" {
			appErr.Processor = processor
		}
		return appErr
	}
	return &domain.AppError{
		Code:      code,
		Message:   fmt.Sprintf("%s failed", processor),
		Processor: processor,
		Cause:     err,
	}
}

func cloneNodes(nodes []domain.NodeIR) []domain.NodeIR {
	if len(nodes) == 0 {
		return []domain.NodeIR{}
	}
	return slices.Clone(nodes)
}

func cloneFile(doc domain.FileDocument) domain.FileDocument {
	doc.Content = slices.Clone(doc.Content)
	doc.Parts = cloneParts(doc.Parts)
	doc.Meta = maps.Clone(doc.Meta)
	doc.Warnings = slices.Clone(doc.Warnings)
	return doc
}

func cloneParts(parts []domain.FilePart) []domain.FilePart {
	if parts == nil {
		return nil
	}
	out := make([]domain.FilePart, len(parts))
	for i, p := range parts {
		p.Content = slices.Clone(p.Content)
		p.Nodes = slices.Clone(p.Nodes)
		out[i] = p
	}
	return out
}
