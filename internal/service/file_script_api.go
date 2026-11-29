package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	scriptproc "github.com/kuuvahki-labs/sandrone/internal/processor/script"
	"github.com/kuuvahki-labs/sandrone/internal/store"
)

type fileScriptContextKey struct{}

type fileResolutionContextKey struct{}

type fileResolutionContext struct {
	req   domain.FileRequest
	state *fileResolveState
}

type fileScriptContext struct {
	service *Service
	req     domain.FileRequest
	state   *fileResolveState
}

func withFileResolutionContext(ctx context.Context, req domain.FileRequest, state *fileResolveState) context.Context {
	return context.WithValue(ctx, fileResolutionContextKey{}, &fileResolutionContext{req: req, state: state})
}

func fileResolutionContextFrom(ctx context.Context) (*fileResolutionContext, bool) {
	value, ok := ctx.Value(fileResolutionContextKey{}).(*fileResolutionContext)
	return value, ok && value != nil && value.state != nil
}

func withFileScriptContext(ctx context.Context, svc *Service, req domain.FileRequest, state *fileResolveState) context.Context {
	return context.WithValue(ctx, fileScriptContextKey{}, &fileScriptContext{service: svc, req: req, state: state})
}

func fileScriptContextFrom(ctx context.Context) (*fileScriptContext, bool) {
	value, ok := ctx.Value(fileScriptContextKey{}).(*fileScriptContext)
	return value, ok && value != nil && value.service != nil && value.state != nil
}

func (s *Service) loadScriptSource(ctx context.Context, source scriptproc.ScriptSource) (scriptproc.LoadedSource, error) {
	switch source.Type {
	case "file":
		return s.loadScriptFileResource(ctx, source)
	case "remote":
		content, id, err := s.loadRemoteScriptSource(ctx, source)
		return scriptproc.LoadedSource{Content: content, ID: id}, err
	case "inline":
		return scriptproc.LoadedSource{Content: source.Content, ID: "<inline>"}, nil
	default:
		return scriptproc.LoadedSource{}, domain.NewError(domain.CodeProcessorConfigInvalid, "script source type must be inline, file, or remote")
	}
}

func (s *Service) loadScriptFileResource(ctx context.Context, source scriptproc.ScriptSource) (scriptproc.LoadedSource, error) {
	name := strings.TrimSpace(source.Name)
	if name == "" {
		return scriptproc.LoadedSource{}, domain.NewError(domain.CodeProcessorConfigInvalid, "script file resource name is required")
	}
	if strings.HasPrefix(name, "files/") {
		return scriptproc.LoadedSource{}, domain.NewError(domain.CodeProcessorConfigInvalid, "script path must be a file resource name, not a raw files/ key")
	}
	if _, err := store.CleanKey(name); err != nil {
		return scriptproc.LoadedSource{}, domain.WrapError(domain.CodeProcessorConfigInvalid, "invalid script file resource name", err)
	}
	if s.metaStore == nil {
		return scriptproc.LoadedSource{}, storeUnavailable()
	}
	ctx = s.withResourceReads(ctx)
	spec, err := s.loadFileDefinition(ctx, name)
	if err != nil {
		return scriptproc.LoadedSource{}, err
	}
	state := &fileResolveState{
		stack: map[string]bool{},
		memo:  map[string]*domain.FileResult{},
	}
	req := domain.FileRequest{Name: name}
	subscriptionCtx, hasSubscriptionCtx := subscriptionExecutionContextFrom(ctx)
	if hasSubscriptionCtx {
		subscriptionCtx.addDependency(domain.ResourceRef{Kind: "file", Name: name})
		state = subscriptionCtx.state.fileState
		req.Request = requestWithExplicitArgs(subscriptionCtx.request.Request, nil)
		req.Meta = cloneStringMap(subscriptionCtx.request.Request.Meta)
	}
	if rctx, ok := fileResolutionContextFrom(ctx); ok {
		state = rctx.state
		req.Request = requestWithExplicitArgs(rctx.req.Request, nil)
		req.Meta = rctx.req.Meta
		state.dynamicDeps = appendResourceRef(state.dynamicDeps, domain.ResourceRef{Kind: "file", Name: name})
	} else if fctx, ok := fileScriptContextFrom(ctx); ok {
		state = fctx.state
		req.Request = requestWithExplicitArgs(fctx.req.Request, nil)
		req.Meta = fctx.req.Meta
		state.dynamicDeps = appendResourceRef(state.dynamicDeps, domain.ResourceRef{Kind: "file", Name: name})
	}
	result, err := s.getFile(ctx, req, state)
	if err != nil {
		return scriptproc.LoadedSource{}, err
	}
	if hasSubscriptionCtx {
		for _, dependency := range result.Report.Dependencies {
			subscriptionCtx.addDependency(dependency)
		}
	}
	dependencies := append([]domain.ResourceRef{{Kind: "file", Name: name}}, result.Report.Dependencies...)
	if collector, ok := ctx.Value(scriptDependenciesContextKey{}).(*[]domain.ResourceRef); ok {
		for _, dependency := range dependencies {
			*collector = appendResourceRef(*collector, dependency)
		}
	}
	loaded := scriptproc.LoadedSource{Content: string(result.Content), ID: name}
	if spec.Kind == domain.FileKindScript {
		loaded.Args = spec.Args.Clone()
	}
	return loaded, nil
}

func (s *Service) loadRemoteScriptSource(ctx context.Context, source scriptproc.ScriptSource) (string, string, error) {
	if source.Remote == nil || strings.TrimSpace(source.Remote.URL) == "" {
		return "", "", domain.NewError(domain.CodeProcessorConfigInvalid, "remote script source requires remote.url")
	}
	if s.fetcher == nil {
		return "", "", domain.NewError(domain.CodeNotImplemented, "remote fetcher is not configured")
	}
	result, err := s.fetchRemoteCached(ctx, *source.Remote)
	if err != nil {
		return "", "", err
	}
	expectedHash := strings.ToLower(strings.TrimSpace(source.SHA256))
	if expectedHash != "" && expectedHash != result.ContentHash {
		return "", "", domain.NewError(domain.CodeProcessorConfigInvalid, fmt.Sprintf("remote script sha256 mismatch: expected %s, got %s", expectedHash, result.ContentHash))
	}
	return string(result.Body), source.Remote.URL, nil
}

func fileMemoKey(name string, args map[string]string) string {
	if len(args) == 0 {
		return name
	}
	keys := make([]string, 0, len(args))
	for key := range args {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(name)
	for _, key := range keys {
		b.WriteByte(0)
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(args[key])
	}
	return b.String()
}

func optionalRequestArgs(argSets ...map[string]string) map[string]string {
	var out map[string]string
	for _, args := range argSets {
		if len(args) == 0 {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		for key, value := range args {
			out[key] = value
		}
	}
	return out
}

func requestWithExplicitArgs(base domain.RequestInfo, args map[string]string) domain.RequestInfo {
	out := base
	out.Args = cloneStringMap(args)
	if base.Meta != nil {
		out.Meta = cloneStringMap(base.Meta)
	}
	return out
}

func (s *Service) ProduceSubscription(ctx context.Context, name string, opts domain.ScriptProduceOptions) (*domain.ScriptSubscriptionProduceResult, error) {
	ctx = s.withResourceReads(ctx)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.NewError(domain.CodeInvalidArgument, "subscription name is required")
	}
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	renderTarget := strings.TrimSpace(opts.Target)
	req := subscriptionExecutionRequest{
		Name:    name,
		Request: domain.RequestInfo{Args: cloneStringMap(opts.Args)},
	}
	state := newSubscriptionExecutionState()
	parentExecution, hasParentExecution := subscriptionExecutionContextFrom(ctx)
	if hasParentExecution {
		state = parentExecution.state
		req.Request = requestWithExplicitArgs(parentExecution.request.Request, opts.Args)
	}
	fileCtx, hasFileCtx := fileScriptContextFrom(ctx)
	if hasFileCtx {
		fileCtx.state.dynamicDeps = appendResourceRef(fileCtx.state.dynamicDeps, domain.ResourceRef{Kind: "subscription", Name: name})
		req.Request = requestWithExplicitArgs(fileCtx.req.Request, opts.Args)
	}

	sub, err := s.loadSubscription(ctx, name)
	if err != nil {
		return nil, err
	}
	ctx = withSubscriptionCacheOwner(ctx, sub.Name)
	execution, err := s.executeSubscription(ctx, sub, req, state)
	if err != nil {
		return nil, err
	}
	nodeSet := execution.After
	if hasParentExecution {
		parentExecution.addDependency(domain.ResourceRef{Kind: "subscription", Name: name})
		for _, dependency := range nodeSet.Dependencies {
			parentExecution.addDependency(dependency)
		}
	}
	if hasFileCtx {
		for _, dependency := range nodeSet.Dependencies {
			fileCtx.state.dynamicDeps = appendResourceRef(fileCtx.state.dynamicDeps, dependency)
		}
	}
	report := reportForProducedSubscription(name, nodeSet)
	if renderTarget == "" {
		report = s.prepareReport("subscription_produce", report)
		return &domain.ScriptSubscriptionProduceResult{
			Kind:   "nodes",
			Nodes:  append([]domain.NodeIR{}, nodeSet.Nodes...),
			Report: report,
		}, nil
	}
	renderer, ok := s.renderers[normalizeFormat(renderTarget)]
	if !ok {
		return nil, domain.NewError(domain.CodeInvalidArgument, fmt.Sprintf("unsupported render target %q", renderTarget))
	}
	body, renderReport, err := s.renderWithReport(ctx, renderer, nodeSet.Nodes, domain.RenderOptions{Format: renderTarget})
	if err != nil {
		return nil, err
	}
	report.Render = renderReport
	report.Warnings = append(report.Warnings, renderReport.Warnings...)
	report = s.prepareReport("subscription_produce", report)
	return &domain.ScriptSubscriptionProduceResult{
		Kind:    "content",
		Target:  renderTarget,
		Content: string(body),
		Report:  report,
	}, nil
}

func (s *Service) FileContent(ctx context.Context, name string, opts domain.ScriptProduceOptions) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", domain.NewError(domain.CodeInvalidArgument, "file name is required")
	}
	fctx, ok := fileScriptContextFrom(ctx)
	if !ok {
		return "", domain.NewError(domain.CodeInvalidArgument, "api.file.content is available only during file rendering")
	}
	fctx.state.dynamicDeps = appendResourceRef(fctx.state.dynamicDeps, domain.ResourceRef{Kind: "file", Name: name})
	result, err := fctx.service.getFile(ctx, domain.FileRequest{
		Name:    name,
		Request: requestWithExplicitArgs(fctx.req.Request, opts.Args),
		Meta:    fctx.req.Meta,
	}, fctx.state)
	if err != nil {
		return "", err
	}
	return string(result.Content), nil
}

func appendResourceRef(refs []domain.ResourceRef, ref domain.ResourceRef) []domain.ResourceRef {
	if ref.Kind == "" || ref.Name == "" {
		return refs
	}
	for _, existing := range refs {
		if existing == ref {
			return refs
		}
	}
	return append(refs, ref)
}

func reportForProducedSubscription(name string, nodeSet *domain.NodeSet) domain.Report {
	report := domain.Report{
		Dependencies: []domain.ResourceRef{{Kind: "subscription", Name: name}},
	}
	if nodeSet == nil {
		return report
	}
	for _, dep := range nodeSet.Dependencies {
		report.Dependencies = appendResourceRef(report.Dependencies, dep)
	}
	for _, source := range nodeSet.Sources {
		report.SourceRefs = append(report.SourceRefs, source.SourceRefs...)
		report.Warnings = append(report.Warnings, source.Warnings...)
	}
	report.Warnings = append(report.Warnings, nodeSet.Warnings...)
	return report
}

// Direct node entrypoints collect dependencies loaded while executing scripts.
// Saved subscription and file flows additionally track them in their own state.
type scriptDependenciesContextKey struct{}

func withScriptDependencies(ctx context.Context) (context.Context, *[]domain.ResourceRef) {
	dependencies := &[]domain.ResourceRef{}
	return context.WithValue(ctx, scriptDependenciesContextKey{}, dependencies), dependencies
}
