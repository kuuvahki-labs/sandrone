package script

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"maps"
	"strings"

	"github.com/dop251/goja"
	"gopkg.in/yaml.v3"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/inidoc"
)

type scriptAPI struct {
	httpRequester    HTTPRequester
	cfg              Config
	warningSink      *[]domain.Warning
	logSink          *[]string
	probeRunner      ProbeRunner
	resourceResolver ResourceResolver
	ctx              context.Context
	stage            string
	probeNodeCounts  map[string]int
}

func newScriptAPI(cfg Config, warningSink *[]domain.Warning, logSink *[]string, probeRunner ProbeRunner, resolver ResourceResolver) *scriptAPI {
	return &scriptAPI{cfg: cfg, warningSink: warningSink, logSink: logSink, probeRunner: probeRunner, resourceResolver: resolver}
}

func (a *scriptAPI) begin(ctx context.Context, envelope ScriptEnvelope) error {
	counts, err := scriptProbeNodeCounts(envelope.Nodes)
	if err != nil {
		return err
	}
	a.ctx = ctx
	a.stage = envelope.Stage
	a.probeNodeCounts = counts
	return nil
}

func (a *scriptAPI) end() {
	a.ctx = nil
	a.stage = ""
	a.probeNodeCounts = nil
}

func (a *scriptAPI) attach(vm *goja.Runtime) {
	obj := vm.NewObject()
	must(obj.Set("log", a.jsLog(vm)))
	must(obj.Set("warn", a.jsWarn()))
	must(obj.Set("yaml", a.jsYAML(vm)))
	must(obj.Set("json", a.jsJSON(vm)))
	must(obj.Set("ini", a.jsINI(vm)))
	must(obj.Set("base64", a.jsBase64(vm)))
	must(obj.Set("hash", a.jsHash(vm)))
	if a.resourceResolver != nil {
		must(obj.Set("subscription", a.jsSubscription(vm)))
		must(obj.Set("file", a.jsFile(vm)))
	}
	if a.probeRunner != nil && a.stage == string(domain.StageNodes) {
		must(obj.Set("probe", a.jsProbe(vm)))
	}
	if a.httpRequester != nil && a.stage == string(domain.StageNodes) {
		must(obj.Set("http", a.jsHTTP(vm)))
	}
	must(vm.Set("api", obj))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func (a *scriptAPI) jsLog(vm *goja.Runtime) func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if a.logSink == nil {
			return goja.Undefined()
		}
		parts := make([]string, 0, len(call.Arguments))
		for _, arg := range call.Arguments {
			parts = append(parts, fmt.Sprintf("%v", arg.Export()))
		}
		*a.logSink = append(*a.logSink, fmt.Sprint(parts))
		_ = vm
		return goja.Undefined()
	}
}

func (a *scriptAPI) jsWarn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if a.warningSink == nil || len(call.Arguments) == 0 {
			return goja.Undefined()
		}
		raw := call.Argument(0).Export()
		body, err := json.Marshal(raw)
		if err != nil {
			return goja.Undefined()
		}
		var w domain.Warning
		if err := json.Unmarshal(body, &w); err == nil {
			if w.Code == "" {
				w.Code = "script_warning"
			}
			*a.warningSink = append(*a.warningSink, w)
		}
		return goja.Undefined()
	}
}

type scriptProbeOptions struct {
	Method              string            `json:"method,omitempty"`
	Core                string            `json:"core,omitempty"`
	URL                 string            `json:"url,omitempty"`
	NTPServer           string            `json:"ntp_server,omitempty"`
	ExpectedStatus      string            `json:"expected_status,omitempty"`
	TimeoutMS           int               `json:"timeout_ms,omitzero"`
	ConnectTimeoutMS    int               `json:"connect_timeout_ms,omitzero"`
	Attempts            int               `json:"attempts,omitzero"`
	Concurrency         int               `json:"concurrency,omitzero"`
	AutoDetectInterface *bool             `json:"auto_detect_interface,omitempty"`
	CacheTTLSeconds     int               `json:"cache_ttl_seconds,omitzero"`
	Meta                map[string]string `json:"meta,omitempty"`
}

func (a *scriptAPI) jsProbe(vm *goja.Runtime) func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if a.probeRunner == nil {
			panic(vm.NewGoError(&domain.AppError{Code: domain.CodeScriptRuntime, Message: "api.probe is not available"}))
		}
		if len(call.Arguments) == 0 {
			panic(vm.NewGoError(&domain.AppError{Code: domain.CodeScriptRuntime, Message: "api.probe requires nodes"}))
		}

		var scriptNodes []ScriptNode
		if err := exportJSValue(call.Argument(0), &scriptNodes); err != nil {
			panic(vm.NewGoError(fmt.Errorf("decode api.probe nodes: %w", err)))
		}
		allowed, err := scriptProbeNodesAllowed(a.probeNodeCounts, scriptNodes)
		if err != nil {
			panic(vm.NewGoError(fmt.Errorf("validate api.probe node identities: %w", err)))
		}
		if !allowed {
			panic(vm.NewGoError(&domain.AppError{Code: domain.CodeScriptRuntime, Message: "api.probe nodes must be a subset of the script input nodes"}))
		}
		nodes, warnings, err := scriptToNodes(scriptNodes)
		if err != nil {
			panic(vm.NewGoError(fmt.Errorf("convert api.probe nodes: %w", err)))
		}
		if a.warningSink != nil {
			*a.warningSink = append(*a.warningSink, warnings...)
		}

		var options scriptProbeOptions
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
			if err := exportJSValue(call.Argument(1), &options); err != nil {
				panic(vm.NewGoError(fmt.Errorf("decode api.probe options: %w", err)))
			}
		}
		req := domain.ProbeRequest{
			Input: domain.NodeInput{
				Name:  "script",
				Type:  "inline_nodes",
				Nodes: nodes,
				Meta:  maps.Clone(options.Meta),
			},
			Method:              domain.ProbeMethod(options.Method),
			Core:                options.Core,
			URL:                 options.URL,
			NTPServer:           options.NTPServer,
			ExpectedStatus:      options.ExpectedStatus,
			TimeoutMS:           options.TimeoutMS,
			ConnectTimeoutMS:    options.ConnectTimeoutMS,
			Attempts:            options.Attempts,
			Concurrency:         options.Concurrency,
			AutoDetectInterface: options.AutoDetectInterface,
			CacheTTLSeconds:     options.CacheTTLSeconds,
			Meta:                maps.Clone(options.Meta),
		}
		ctx := a.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		result, err := a.probeRunner.Probe(ctx, req)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		if result == nil {
			panic(vm.NewGoError(&domain.AppError{Code: domain.CodeScriptRuntime, Message: "api.probe returned nil result"}))
		}
		if a.warningSink != nil {
			*a.warningSink = append(*a.warningSink, result.Report.Warnings...)
		}
		body, err := json.Marshal(result)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		value, err := jsonParseInVM(vm, body)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return value
	}
}

func (a *scriptAPI) jsSubscription(vm *goja.Runtime) goja.Value {
	obj := vm.NewObject()
	must(obj.Set("produce", func(call goja.FunctionCall) goja.Value {
		if a.resourceResolver == nil {
			panic(vm.NewGoError(&domain.AppError{Code: domain.CodeScriptRuntime, Message: "api.subscription.produce is not available"}))
		}
		if len(call.Arguments) == 0 || strings.TrimSpace(call.Argument(0).String()) == "" {
			panic(vm.NewGoError(&domain.AppError{Code: domain.CodeInvalidArgument, Message: "api.subscription.produce requires a subscription name"}))
		}
		opts, err := scriptProduceOptionsFromCall(call, 1)
		if err != nil {
			panic(vm.NewGoError(fmt.Errorf("decode api.subscription.produce options: %w", err)))
		}
		ctx := a.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		result, err := a.resourceResolver.ProduceSubscription(ctx, call.Argument(0).String(), opts)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return jsJSONValue(vm, result)
	}))
	return obj
}

func (a *scriptAPI) jsFile(vm *goja.Runtime) goja.Value {
	obj := vm.NewObject()
	must(obj.Set("content", func(call goja.FunctionCall) goja.Value {
		if a.resourceResolver == nil {
			panic(vm.NewGoError(&domain.AppError{Code: domain.CodeScriptRuntime, Message: "api.file.content is not available"}))
		}
		if len(call.Arguments) == 0 || strings.TrimSpace(call.Argument(0).String()) == "" {
			panic(vm.NewGoError(&domain.AppError{Code: domain.CodeInvalidArgument, Message: "api.file.content requires a file name"}))
		}
		opts, err := scriptProduceOptionsFromCall(call, 1)
		if err != nil {
			panic(vm.NewGoError(fmt.Errorf("decode api.file.content options: %w", err)))
		}
		ctx := a.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		content, err := a.resourceResolver.FileContent(ctx, call.Argument(0).String(), opts)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(content)
	}))
	return obj
}

func scriptProduceOptionsFromCall(call goja.FunctionCall, index int) (domain.ScriptProduceOptions, error) {
	var opts domain.ScriptProduceOptions
	if len(call.Arguments) <= index || goja.IsUndefined(call.Argument(index)) || goja.IsNull(call.Argument(index)) {
		return opts, nil
	}
	if err := exportJSValue(call.Argument(index), &opts); err != nil {
		return opts, err
	}
	return opts, nil
}

func jsJSONValue(vm *goja.Runtime, value any) goja.Value {
	body, err := json.Marshal(value)
	if err != nil {
		panic(vm.NewGoError(err))
	}
	result, err := jsonParseInVM(vm, body)
	if err != nil {
		panic(vm.NewGoError(err))
	}
	return result
}

func exportJSValue[T any](value goja.Value, out *T) error {
	body, err := json.Marshal(value.Export())
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func exportJSValueStrict[T any](value goja.Value, out *T) error {
	body, err := json.Marshal(value.Export())
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out, json.RejectUnknownMembers(true))
}

func scriptProbeNodeCounts(nodes []ScriptNode) (map[string]int, error) {
	out := make(map[string]int, len(nodes))
	for index, node := range nodes {
		key, err := scriptProbeNodeKey(node)
		if err != nil {
			return nil, fmt.Errorf("input node %d: %w", index, err)
		}
		out[key]++
	}
	return out, nil
}

func scriptProbeNodesAllowed(allowed map[string]int, nodes []ScriptNode) (bool, error) {
	remaining := make(map[string]int, len(allowed))
	for key, count := range allowed {
		remaining[key] = count
	}
	for index, node := range nodes {
		key, err := scriptProbeNodeKey(node)
		if err != nil {
			return false, fmt.Errorf("probe node %d: %w", index, err)
		}
		if remaining[key] <= 0 {
			return false, nil
		}
		remaining[key]--
	}
	return true, nil
}

func scriptProbeNodeKey(node ScriptNode) (string, error) {
	body, err := json.Marshal(node, json.Deterministic(true)) // ScriptNode credentials are compared in memory to enforce api.probe subset checks.
	if err != nil {
		return "", fmt.Errorf("encode node identity: %w", err)
	}
	return string(body), nil
}

func (a *scriptAPI) jsYAML(vm *goja.Runtime) goja.Value {
	obj := vm.NewObject()
	must(obj.Set("parse", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return goja.Undefined()
		}
		var v any
		if err := yaml.Unmarshal([]byte(call.Argument(0).String()), &v); err != nil {
			panic(vm.NewGoError(err))
		}
		body, err := json.Marshal(normalizeForJS(v))
		if err != nil {
			panic(vm.NewGoError(err))
		}
		result, err := jsonParseInVM(vm, body)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return result
	}))
	must(obj.Set("stringify", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return vm.ToValue("")
		}
		body, err := yaml.Marshal(call.Argument(0).Export())
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(string(body))
	}))
	return obj
}

func (a *scriptAPI) jsJSON(vm *goja.Runtime) goja.Value {
	obj := vm.NewObject()
	must(obj.Set("parse", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return goja.Undefined()
		}
		result, err := jsonParseInVM(vm, []byte(call.Argument(0).String()))
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return result
	}))
	must(obj.Set("stringify", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return vm.ToValue("")
		}
		body, err := json.Marshal(call.Argument(0).Export())
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(string(body))
	}))
	return obj
}

func (a *scriptAPI) jsINI(vm *goja.Runtime) goja.Value {
	obj := vm.NewObject()
	must(obj.Set("parse", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return goja.Undefined()
		}
		model, err := inidoc.ParseModel([]byte(call.Argument(0).String()))
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return jsJSONValue(vm, model)
	}))
	must(obj.Set("stringify", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return vm.ToValue("")
		}
		var model inidoc.Model
		if err := exportJSValueStrict(call.Argument(0), &model); err != nil {
			panic(vm.NewGoError(fmt.Errorf("decode INI document: %w", err)))
		}
		body, err := inidoc.RenderModel(model)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(string(body))
	}))
	must(obj.Set("override", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewGoError(&domain.AppError{
				Code:    domain.CodeScriptRuntime,
				Message: "api.ini.override requires base and patch",
			}))
		}
		body, err := inidoc.Override(
			[]byte(call.Argument(0).String()),
			[]byte(call.Argument(1).String()),
		)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(string(body))
	}))
	return obj
}

func (a *scriptAPI) jsBase64(vm *goja.Runtime) goja.Value {
	obj := vm.NewObject()
	must(obj.Set("encode", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return vm.ToValue("")
		}
		return vm.ToValue(base64.StdEncoding.EncodeToString([]byte(call.Argument(0).String())))
	}))
	must(obj.Set("decode", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return vm.ToValue("")
		}
		body, err := base64.StdEncoding.DecodeString(call.Argument(0).String())
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(string(body))
	}))
	return obj
}

func (a *scriptAPI) jsHash(vm *goja.Runtime) goja.Value {
	obj := vm.NewObject()
	must(obj.Set("sha256", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return vm.ToValue("")
		}
		return vm.ToValue(sha256Hex(call.Argument(0).String()))
	}))
	return obj
}

// normalizeForJS converts yaml.v3's map[interface{}]interface{} into
// map[string]any so goja can index it with string keys.
func normalizeForJS(v any) any {
	switch m := v.(type) {
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, val := range m {
			out[fmt.Sprint(k)] = normalizeForJS(val)
		}
		return out
	case []any:
		out := make([]any, len(m))
		for i, val := range m {
			out[i] = normalizeForJS(val)
		}
		return out
	default:
		return v
	}
}
