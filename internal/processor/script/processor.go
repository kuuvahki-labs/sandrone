package script

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/processor"
)

func prepareConfig(cfg Config) (Config, error) {
	if err := cfg.Args.Validate(); err != nil {
		return cfg, domain.WrapError(domain.CodeProcessorConfigInvalid, "invalid script arguments", err)
	}
	cfg.Engine = cmp.Or(cfg.Engine, "js")
	if cfg.Engine != "js" {
		return cfg, errors.New("only engine=js is supported")
	}
	if err := normalizeScriptSource(&cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func normalizeScriptSource(cfg *Config) error {
	cfg.Source.Type = strings.ToLower(strings.TrimSpace(cfg.Source.Type))
	cfg.Source.Name = strings.TrimSpace(cfg.Source.Name)
	cfg.Source.SHA256 = strings.ToLower(strings.TrimSpace(cfg.Source.SHA256))
	structured := cfg.Source.Type != "" || cfg.Source.Content != "" || cfg.Source.Name != "" || cfg.Source.Remote != nil || cfg.Source.SHA256 != ""
	legacyContent := strings.TrimSpace(cfg.Content) != ""
	legacyPath := strings.TrimSpace(cfg.Path) != ""
	if structured && (legacyContent || legacyPath) {
		return errors.New("script requires exactly one source")
	}
	if !structured {
		switch {
		case legacyContent && legacyPath:
			return errors.New("script requires exactly one of path or content")
		case legacyContent:
			cfg.Source = ScriptSource{Type: "inline", Content: cfg.Content}
			return nil
		case legacyPath:
			cfg.Path = strings.TrimSpace(cfg.Path)
			cfg.Source = ScriptSource{Type: "file", Name: cfg.Path}
			return nil
		default:
			return errors.New("script requires exactly one source")
		}
	}
	switch cfg.Source.Type {
	case "inline":
		if strings.TrimSpace(cfg.Source.Content) == "" {
			return errors.New("inline script source requires content")
		}
	case "file":
		if cfg.Source.Name == "" {
			return errors.New("file script source requires name")
		}
	case "remote":
		if cfg.Source.Remote == nil || strings.TrimSpace(cfg.Source.Remote.URL) == "" {
			return errors.New("remote script source requires remote.url")
		}
	default:
		return errors.New("script source type must be inline, file, or remote")
	}
	return nil
}

type ProbeRunner interface {
	Probe(ctx context.Context, req domain.ProbeRequest) (*domain.ProbeResult, error)
}

type HTTPRequester interface {
	RequestNodeHTTP(context.Context, []domain.NodeIR, domain.NodeHTTPOptions) ([]domain.NodeHTTPResult, error)
}

type ResourceResolver interface {
	ProduceSubscription(ctx context.Context, name string, opts domain.ScriptProduceOptions) (*domain.ScriptSubscriptionProduceResult, error)
	FileContent(ctx context.Context, name string, opts domain.ScriptProduceOptions) (string, error)
}

type registerConfig struct {
	httpRequester    HTTPRequester
	probeRunner      ProbeRunner
	resourceResolver ResourceResolver
	loader           Loader
	defaultTimeout   func() time.Duration
}

type RegisterOption func(*registerConfig)

func WithHTTPRequester(requester HTTPRequester) RegisterOption {
	return func(cfg *registerConfig) { cfg.httpRequester = requester }
}

func WithProbeRunner(runner ProbeRunner) RegisterOption {
	return func(cfg *registerConfig) {
		cfg.probeRunner = runner
	}
}

func WithResourceResolver(resolver ResourceResolver) RegisterOption {
	return func(cfg *registerConfig) {
		cfg.resourceResolver = resolver
	}
}

func WithLoader(loader Loader) RegisterOption {
	return func(cfg *registerConfig) {
		cfg.loader = loader
	}
}

// WithDefaultTimeout resolves the execution timeout used when a script does
// not provide a positive params.timeout_ms override.
func WithDefaultTimeout(resolve func() time.Duration) RegisterOption {
	return func(cfg *registerConfig) {
		cfg.defaultTimeout = resolve
	}
}

// NodeProcessor is the node-stage script processor.
type NodeProcessor struct {
	cfg    Config
	runner *runner
}

func buildNodeProcessorWithAPIs(runner ProbeRunner, resolver ResourceResolver, loader Loader, resolveDefaultTimeout func() time.Duration, requester HTTPRequester) func(Config) (domain.NodeProcessor, error) {
	return func(raw Config) (domain.NodeProcessor, error) {
		cfg, err := prepareConfig(raw)
		if err != nil {
			return nil, err
		}
		applyDefaultTimeout(&cfg, resolveDefaultTimeout)
		warnings := []domain.Warning{}
		logs := []string{}
		api := newScriptAPI(cfg, &warnings, &logs, runner, resolver)
		api.httpRequester = requester
		r, err := newRunner(cfg, api, loader)
		if err != nil {
			return nil, err
		}
		return &NodeProcessor{cfg: cfg, runner: r}, nil
	}
}

func (p *NodeProcessor) Name() string { return "script" }

func (p *NodeProcessor) ApplyNodes(ctx context.Context, in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	scriptNodes, err := nodesToScript(in.Nodes)
	if err != nil {
		return domain.NodeProcessOutput{}, &domain.AppError{
			Code:    domain.CodeScriptRuntime,
			Message: "encode nodes for script",
			Cause:   err,
		}
	}
	env := ScriptEnvelope{
		Version: 1,
		Stage:   string(domain.StageNodes),
		Target:  in.Target,
		Context: in.Context,
		Request: in.Request,
		Args:    requestArgs(in.Request),
		Nodes:   scriptNodes,
	}
	updated, err := p.runner.run(ctx, env)
	if err != nil {
		return domain.NodeProcessOutput{}, err
	}
	nodes, warnings, err := scriptToNodes(updated.Nodes)
	if err != nil {
		return domain.NodeProcessOutput{}, &domain.AppError{
			Code:    domain.CodeScriptRuntime,
			Message: "decode script nodes",
			Cause:   err,
		}
	}
	warnings = append(warnings, updated.Warnings...)
	return domain.NodeProcessOutput{Nodes: nodes, Warnings: warnings}, nil
}

// FileProcessor is the file-stage script processor.
type FileProcessor struct {
	cfg    Config
	runner *runner
}

func buildFileProcessorWithResources(resolver ResourceResolver, loader Loader, resolveDefaultTimeout func() time.Duration) func(Config) (domain.FileProcessor, error) {
	return func(raw Config) (domain.FileProcessor, error) {
		cfg, err := prepareConfig(raw)
		if err != nil {
			return nil, err
		}
		applyDefaultTimeout(&cfg, resolveDefaultTimeout)
		warnings := []domain.Warning{}
		logs := []string{}
		r, err := newRunner(cfg, newScriptAPI(cfg, &warnings, &logs, nil, resolver), loader)
		if err != nil {
			return nil, err
		}
		return &FileProcessor{cfg: cfg, runner: r}, nil
	}
}

func applyDefaultTimeout(cfg *Config, resolve func() time.Duration) {
	if cfg.TimeoutMS > 0 || resolve == nil {
		return
	}
	if timeout := resolve(); timeout > 0 {
		cfg.TimeoutMS = int(timeout / time.Millisecond)
	}
}

func (p *FileProcessor) Name() string { return "script" }

func (p *FileProcessor) ApplyFile(ctx context.Context, in domain.FileProcessInput) (domain.FileProcessOutput, error) {
	scriptParts, err := partsToScript(in.Parts)
	if err != nil {
		return domain.FileProcessOutput{File: in.File}, &domain.AppError{
			Code:    domain.CodeScriptRuntime,
			Message: "encode parts for script",
			Cause:   err,
		}
	}
	env := ScriptEnvelope{
		Version: 1,
		Stage:   string(domain.StageFile),
		Target:  in.Target,
		Request: in.Request,
		Args:    requestArgs(in.Request),
		File:    fileToScript(in.File),
		Parts:   scriptParts,
	}
	updated, err := p.runner.run(ctx, env)
	if err != nil {
		return domain.FileProcessOutput{File: in.File}, err
	}
	doc := scriptToFile(updated.File, in.File)
	return domain.FileProcessOutput{File: doc, Warnings: updated.Warnings}, nil
}

// Register installs script processors for nodes and file stages. Because the type
// name "script" is shared across stages, ProcessorSpec.Stage must be set
// explicitly when used; the registry's ResolveStage will report
// processor_config_invalid otherwise.
func Register(r *processor.Registry, opts ...RegisterOption) {
	cfg := registerConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	descriptor := processor.Descriptor{
		Description: "Run sandboxed JavaScript against a processor envelope.",
		Effects: processor.Effects{
			RemoteReads: true, RunsScript: true,
		},
		Examples: []map[string]any{{
			"engine": "js",
			"source": map[string]any{
				"type":    "inline",
				"content": "function main(input) { return input; }",
			},
		}},
		ErrorCodes: []domain.ErrorCode{
			domain.CodeProcessorConfigInvalid,
			domain.CodeScriptTimeout,
			domain.CodeScriptRuntime,
		},
		Public: true,
	}
	nodeDescriptor := descriptor
	nodeDescriptor.Effects.Probes = true
	r.RegisterTypedNode("script", nodeDescriptor, buildNodeProcessorWithAPIs(cfg.probeRunner, cfg.resourceResolver, cfg.loader, cfg.defaultTimeout, cfg.httpRequester))
	r.RegisterTypedFile("script", descriptor, buildFileProcessorWithResources(cfg.resourceResolver, cfg.loader, cfg.defaultTimeout))
}

func requestArgs(req domain.RequestInfo) map[string]any {
	if len(req.Args) == 0 {
		return nil
	}
	out := make(map[string]any, len(req.Args))
	for key, value := range req.Args {
		out[key] = value
	}
	return out
}
