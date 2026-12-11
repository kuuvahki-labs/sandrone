package sandrone

import (
	"context"
	"time"

	"github.com/spf13/afero"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/service"
	internalstore "github.com/kuuvahki-labs/sandrone/internal/store"
)

// Engine is the public façade around service.Service. Construct via New.
type Engine struct {
	service *service.Service
}

// Type aliases let external callers build requests and inspect results
// without importing internal packages directly.
type (
	NodeIR                          = domain.NodeIR
	NodeType                        = domain.NodeType
	Warning                         = domain.Warning
	AppError                        = domain.AppError
	ErrorCode                       = domain.ErrorCode
	WarningNodeContext              = domain.WarningNodeContext
	SourceRef                       = domain.SourceRef
	SourceInfo                      = domain.SourceInfo
	Subscription                    = domain.Subscription
	SubscriptionType                = domain.SubscriptionType
	SubscriptionPreviewResult       = domain.SubscriptionPreviewResult
	SubscriptionPreviewNodeDiff     = domain.SubscriptionPreviewNodeDiff
	SubscriptionPreviewInput        = domain.SubscriptionPreviewInput
	SubscriptionPreviewInputStatus  = domain.SubscriptionPreviewInputStatus
	SubscriptionPreviewInputError   = domain.SubscriptionPreviewInputError
	SubscriptionPreviewInputProbe   = domain.SubscriptionPreviewInputProbe
	SubscriptionPreviewProbeSummary = domain.SubscriptionPreviewProbeSummary
	SubscriptionPreviewNodeProbe    = domain.SubscriptionPreviewNodeProbe
	SubscriptionTrafficRequest      = domain.SubscriptionTrafficRequest
	SubscriptionTrafficResult       = domain.SubscriptionTrafficResult
	SubscriptionRenderRequest       = domain.SubscriptionRenderRequest
	ResourceRef                     = domain.ResourceRef
	Report                          = domain.Report
	RenderReport                    = domain.RenderReport
	ProbeReport                     = domain.ProbeReport
	RenderOptions                   = domain.RenderOptions
	FileDocument                    = domain.FileDocument
	FilePart                        = domain.FilePart
	FileSpec                        = domain.FileSpec
	FileKind                        = domain.FileKind
	FileConfig                      = domain.FileConfig
	FileSource                      = domain.FileSource
	Settings                        = domain.Settings
	SettingsUpdate                  = domain.SettingsUpdate
	SettingsSnapshot                = domain.SettingsSnapshot
	RemoteDefaults                  = domain.RemoteDefaults
	ProbeDefaults                   = domain.ProbeDefaults
	CacheDefaults                   = domain.CacheDefaults
	NodeInput                       = domain.NodeInput
	NodeSet                         = domain.NodeSet
	NodeContext                     = domain.NodeContext
	ResponseInfo                    = domain.ResponseInfo
	RequestInfo                     = domain.RequestInfo
	ProcessorSpec                   = domain.ProcessorSpec
	Stage                           = domain.Stage
	ResourceSummary                 = domain.ResourceSummary
	ResourceListResult              = domain.ResourceListResult
	Share                           = domain.Share
	ShareCreateRequest              = domain.ShareCreateRequest
	ShareArgsPatch                  = domain.ShareArgsPatch
	SharePatch                      = domain.SharePatch
	ShareListResult                 = domain.ShareListResult
	ShareRenderRequest              = domain.ShareRenderRequest
	ShareRenderResult               = domain.ShareRenderResult
	ValidationCounts                = domain.ValidationCounts
	ValidationIssue                 = domain.ValidationIssue
	DiagnoseStatus                  = domain.DiagnoseStatus
	DiagnoseInputKind               = domain.DiagnoseInputKind
	DiagnoseCacheMode               = domain.DiagnoseCacheMode
	DiagnoseInput                   = domain.DiagnoseInput
	DiagnoseStage                   = domain.DiagnoseStage
	DiagnoseRequest                 = domain.DiagnoseRequest
	DiagnoseResult                  = domain.DiagnoseResult
	InspectResult                   = domain.InspectResult
	InspectFormats                  = domain.InspectFormats
	InspectProcessors               = domain.InspectProcessors
	InspectProbe                    = domain.InspectProbe
	InspectStore                    = domain.InspectStore
	ProbeBackendSummary             = domain.ProbeBackendSummary
	CapabilityDirection             = domain.CapabilityDirection
	CapabilityFieldStatus           = domain.CapabilityFieldStatus
	CapabilityFieldRef              = domain.CapabilityFieldRef
	FormatCapability                = domain.FormatCapability
	FormatCapabilityRequest         = domain.FormatCapabilityRequest
	FormatCapabilityFieldCounts     = domain.FormatCapabilityFieldCounts
	FormatCapabilitySummary         = domain.FormatCapabilitySummary
	FormatCapabilityListResult      = domain.FormatCapabilityListResult
	MieruOptions                    = domain.MieruOptions
	TLSOptions                      = domain.TLSOptions
	ECHOptions                      = domain.ECHOptions
	RealityOptions                  = domain.RealityOptions
	TransportOptions                = domain.TransportOptions
	XHTTPTransportOptions           = domain.XHTTPTransportOptions
	XHTTPReuseSettings              = domain.XHTTPReuseSettings
	XHTTPDownloadSettings           = domain.XHTTPDownloadSettings
	SnellOptions                    = domain.SnellOptions
	ShadowTLSOptions                = domain.ShadowTLSOptions
	AnyTLSOptions                   = domain.AnyTLSOptions

	RemoteInput        = domain.RemoteInput
	RemoteBatchInput   = domain.RemoteBatchInput
	RemoteSourceResult = domain.RemoteSourceResult
	ParseRequest       = domain.ParseRequest
	ParseResult        = domain.ParseResult
	RenderRequest      = domain.RenderRequest
	RenderResult       = domain.RenderResult
	ConvertRequest     = domain.ConvertRequest
	ProbeResult        = domain.ProbeResult
	NodeProbeResult    = domain.NodeProbeResult
	FileRequest        = domain.FileRequest
	FileResult         = domain.FileResult
)

// Store is the storage boundary accepted by NewWithStore. Keys are safe
// relative slash-separated paths.
type Store interface {
	Read(ctx context.Context, key string) ([]byte, error)
	Write(ctx context.Context, key string, value []byte) error
	Delete(ctx context.Context, key string) error
	List(ctx context.Context, prefix string) ([]Entry, error)
	Stat(ctx context.Context, key string) (Entry, error)
}

type Entry struct {
	Key     string    `json:"key" yaml:"key"`
	Size    int64     `json:"size" yaml:"size"`
	IsDir   bool      `json:"is_dir" yaml:"is_dir"`
	ModTime time.Time `json:"mod_time" yaml:"mod_time"`
}

// Stage constants mirror the domain ones.
const (
	StageNodes = domain.StageNodes
	StageFile  = domain.StageFile

	DiagnoseStatusOK      = domain.DiagnoseStatusOK
	DiagnoseStatusPartial = domain.DiagnoseStatusPartial
	DiagnoseStatusFailed  = domain.DiagnoseStatusFailed

	DiagnoseInputAuto             = domain.DiagnoseInputAuto
	DiagnoseInputNodes            = domain.DiagnoseInputNodes
	DiagnoseInputURLList          = domain.DiagnoseInputURLList
	DefaultRemoteBatchConcurrency = domain.DefaultRemoteBatchConcurrency
	MaxRemoteBatchConcurrency     = domain.MaxRemoteBatchConcurrency
	DiagnoseInputSubscription     = domain.DiagnoseInputSubscription
	DiagnoseInputFile             = domain.DiagnoseInputFile

	DiagnoseCacheModeRefresh = domain.DiagnoseCacheModeRefresh
	DiagnoseCacheModeReuse   = domain.DiagnoseCacheModeReuse

	FileKindStatic       = domain.FileKindStatic
	FileKindScript       = domain.FileKindScript
	FileKindMihomo       = domain.FileKindMihomo
	FileKindSingBox      = domain.FileKindSingBox
	FileKindShadowrocket = domain.FileKindShadowrocket

	CapabilityDirectionParse  = domain.CapabilityDirectionParse
	CapabilityDirectionRender = domain.CapabilityDirectionRender

	CapabilityFieldStatusSupported = domain.CapabilityFieldStatusSupported
	CapabilityFieldStatusLossy     = domain.CapabilityFieldStatusLossy
	CapabilityFieldStatusRawOnly   = domain.CapabilityFieldStatusRawOnly

	SubscriptionTypeRemote     = domain.SubscriptionTypeRemote
	SubscriptionTypeLocal      = domain.SubscriptionTypeLocal
	SubscriptionTypeCollection = domain.SubscriptionTypeCollection

	NodeTypeShadowsocks  = domain.NodeTypeShadowsocks
	NodeTypeShadowsocksR = domain.NodeTypeShadowsocksR
	NodeTypeVMess        = domain.NodeTypeVMess
	NodeTypeVLESS        = domain.NodeTypeVLESS
	NodeTypeTrojan       = domain.NodeTypeTrojan
	NodeTypeHysteria     = domain.NodeTypeHysteria
	NodeTypeHysteria2    = domain.NodeTypeHysteria2
	NodeTypeTUIC         = domain.NodeTypeTUIC
	NodeTypeMieru        = domain.NodeTypeMieru
	NodeTypeSOCKS        = domain.NodeTypeSOCKS
	NodeTypeHTTP         = domain.NodeTypeHTTP
	NodeTypeWireGuard    = domain.NodeTypeWireGuard
	NodeTypeSnell        = domain.NodeTypeSnell
	NodeTypeAnyTLS       = domain.NodeTypeAnyTLS

	VLESSFlowVision = domain.VLESSFlowVision
)

// New returns a new Engine with all built-in adapters and processors
// registered.
func New() *Engine { return &Engine{service: service.New()} }

// NewWithFS returns a new Engine backed by an afero filesystem for named
// resources.
func NewWithFS(fs afero.Fs) *Engine {
	return &Engine{service: service.New(service.WithFS(fs))}
}

// NewWithStore returns a new Engine backed by a caller-provided store.
func NewWithStore(resourceStore Store) *Engine {
	if resourceStore == nil {
		return New()
	}
	return &Engine{service: service.New(service.WithStore(storeAdapter{Store: resourceStore}))}
}

// Parse converts raw input bytes into NodeIR via the format-specific
// adapter and, optionally, the request's node-stage processor chain.
func (e *Engine) Parse(ctx context.Context, req ParseRequest) (*ParseResult, error) {
	return e.service.Parse(ctx, req)
}

// Render runs the request's node-stage processors (if any) and renders
// the resulting nodes via the adapter for the requested format.
func (e *Engine) Render(ctx context.Context, req RenderRequest) (*RenderResult, error) {
	return e.service.Render(ctx, req)
}

// Convert parses raw input and renders it to the requested target format.
func (e *Engine) Convert(ctx context.Context, req ConvertRequest) (*RenderResult, error) {
	return e.service.Convert(ctx, req)
}

func (e *Engine) Diagnose(ctx context.Context, req DiagnoseRequest) (*DiagnoseResult, error) {
	return e.service.Diagnose(ctx, req)
}

func (e *Engine) Inspect(ctx context.Context) (*InspectResult, error) {
	return e.service.Inspect(ctx)
}

func (e *Engine) ListFormatCapabilities(ctx context.Context) (*FormatCapabilityListResult, error) {
	return e.service.ListFormatCapabilities(ctx)
}

func (e *Engine) GetFormatCapability(ctx context.Context, req FormatCapabilityRequest) (*FormatCapability, error) {
	return e.service.GetFormatCapability(ctx, req)
}

// GetFile runs the full file flow described in docs/architecture/file-pipeline.md.
func (e *Engine) GetFile(ctx context.Context, req FileRequest) (*FileResult, error) {
	return e.service.GetFile(ctx, req)
}

// GetFileSource resolves a saved file's input before typed compilation and
// file-stage processors are applied.
func (e *Engine) GetFileSource(ctx context.Context, name string) (*FileDocument, error) {
	return e.service.GetFileSource(ctx, name)
}

func (e *Engine) PutSubscription(ctx context.Context, sub Subscription) error {
	return e.service.PutSubscription(ctx, sub)
}

func (e *Engine) PreviewSubscription(ctx context.Context, name string) (*SubscriptionPreviewResult, error) {
	return e.service.PreviewSubscription(ctx, name)
}

func (e *Engine) SubscriptionTraffic(ctx context.Context, req SubscriptionTrafficRequest) (*SubscriptionTrafficResult, error) {
	return e.service.SubscriptionTraffic(ctx, req)
}

func (e *Engine) RenderSubscription(ctx context.Context, req SubscriptionRenderRequest) (*RenderResult, error) {
	return e.service.RenderSubscriptionRequest(ctx, req)
}

func (e *Engine) PutFile(ctx context.Context, file FileSpec) error {
	return e.service.PutFile(ctx, file)
}

func (e *Engine) GetSettings(ctx context.Context) (SettingsSnapshot, error) {
	return e.service.GetSettings(ctx)
}

func (e *Engine) PutSettings(ctx context.Context, update SettingsUpdate) (SettingsSnapshot, error) {
	return e.service.PutSettings(ctx, update)
}

func (e *Engine) DeleteSubscription(ctx context.Context, name string) error {
	return e.service.DeleteSubscription(ctx, name)
}

func (e *Engine) DeleteFile(ctx context.Context, name string) error {
	return e.service.DeleteFile(ctx, name)
}

func (e *Engine) GetSubscription(ctx context.Context, name string) (*Subscription, error) {
	return e.service.GetSubscription(ctx, name)
}

func (e *Engine) ListSubscriptions(ctx context.Context) (*ResourceListResult, error) {
	return e.service.ListSubscriptions(ctx)
}

func (e *Engine) GetFileSpec(ctx context.Context, name string) (*FileSpec, error) {
	return e.service.GetFileSpec(ctx, name)
}

func (e *Engine) ListFiles(ctx context.Context) (*ResourceListResult, error) {
	return e.service.ListFiles(ctx)
}

func (e *Engine) CreateShare(ctx context.Context, req ShareCreateRequest) (*Share, error) {
	result, err := e.service.CreateShare(ctx, req)
	if err != nil {
		return nil, err
	}
	return &result.Share, nil
}

func (e *Engine) ListShares(ctx context.Context) (*ShareListResult, error) {
	return e.service.ListShares(ctx)
}

func (e *Engine) GetShare(ctx context.Context, id string) (*Share, error) {
	return e.service.GetShare(ctx, id)
}

func (e *Engine) UpdateShareArgs(ctx context.Context, id string, args domain.Parameters[string]) (*Share, error) {
	return e.service.UpdateShareArgs(ctx, id, args)
}

func (e *Engine) UpdateShare(ctx context.Context, id string, patch SharePatch) (*Share, error) {
	return e.service.UpdateShare(ctx, id, patch)
}

func (e *Engine) DeleteShare(ctx context.Context, id string) error {
	return e.service.DeleteShare(ctx, id)
}

// RenderShare uses the enabled Args as defaults. Request.Args supplies
// the final overrides, including empty values.
func (e *Engine) RenderShare(ctx context.Context, req ShareRenderRequest) (*ShareRenderResult, error) {
	return e.service.RenderShare(ctx, req)
}

// IsCode is a convenience alias for domain.IsCode so callers can inspect
// engine errors without importing internal packages.
func IsCode(err error, code string) bool {
	return domain.IsCode(err, domain.ErrorCode(code))
}

type storeAdapter struct {
	Store
}

func (s storeAdapter) List(ctx context.Context, prefix string) ([]internalstore.Entry, error) {
	entries, err := s.Store.List(ctx, prefix)
	if err != nil {
		return nil, err
	}
	out := make([]internalstore.Entry, len(entries))
	for i, entry := range entries {
		out[i] = internalstore.Entry{
			Key:     entry.Key,
			Size:    entry.Size,
			IsDir:   entry.IsDir,
			ModTime: entry.ModTime,
		}
	}
	return out, nil
}

func (s storeAdapter) Stat(ctx context.Context, key string) (internalstore.Entry, error) {
	entry, err := s.Store.Stat(ctx, key)
	if err != nil {
		return internalstore.Entry{}, err
	}
	return internalstore.Entry{
		Key:     entry.Key,
		Size:    entry.Size,
		IsDir:   entry.IsDir,
		ModTime: entry.ModTime,
	}, nil
}

// Parameter is one ordered, optionally disabled parameter.
type Parameter[T any] = domain.Parameter[T]
type Parameters[T any] = domain.Parameters[T]
