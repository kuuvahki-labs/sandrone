package domain

import "time"

// RemoteInput describes a bounded HTTP(S) input fetched for a single request.
type RemoteInput struct {
	URL             string `json:"url,omitempty" yaml:"url,omitempty"`
	UserAgent       string `json:"user_agent,omitempty" yaml:"user_agent,omitempty"`
	Proxy           string `json:"proxy,omitempty" yaml:"proxy,omitempty"`
	TimeoutMS       int    `json:"timeout_ms,omitzero" yaml:"timeout_ms,omitempty"`
	CacheTTLSeconds int    `json:"cache_ttl_seconds,omitzero" yaml:"cache_ttl_seconds,omitempty"`
}

// RemoteBatchInput describes ordered remote subscriptions fetched with bounded concurrency.
type RemoteBatchInput struct {
	Sources     []RemoteInput `json:"sources" yaml:"sources"`
	Concurrency int           `json:"concurrency,omitempty" yaml:"concurrency,omitempty"`
}

// ParseRequest describes a single parse invocation.
type ParseRequest struct {
	Format      string            `json:"format" yaml:"format"`
	Content     []byte            `json:"content,omitempty" yaml:"content,omitempty"`
	Remote      *RemoteInput      `json:"remote,omitzero" yaml:"remote,omitempty"`
	RemoteBatch *RemoteBatchInput `json:"remote_batch,omitzero" yaml:"remote_batch,omitempty"`
	Target      string            `json:"target,omitempty" yaml:"target,omitempty"`
	Processors  []ProcessorSpec   `json:"processors,omitempty" yaml:"processors,omitempty"`
	Meta        map[string]string `json:"meta,omitempty" yaml:"meta,omitempty"`
}

type ParseResult struct {
	Nodes  []NodeIR    `json:"nodes,omitempty" yaml:"nodes,omitempty"`
	Source *SourceInfo `json:"source,omitzero" yaml:"source,omitempty"`
	Report Report      `json:"report,omitempty" yaml:"report,omitempty"`
}

type SubscriptionPreviewInputStatus string

const (
	SubscriptionPreviewInputStatusOK    SubscriptionPreviewInputStatus = "ok"
	SubscriptionPreviewInputStatusEmpty SubscriptionPreviewInputStatus = "empty"
	SubscriptionPreviewInputStatusError SubscriptionPreviewInputStatus = "error"
)

type SubscriptionPreviewInputError struct {
	Code    string `json:"code" yaml:"code"`
	Message string `json:"message" yaml:"message"`
}

type SubscriptionPreviewInputProbe struct {
	AliveCount       int `json:"alive_count" yaml:"alive_count"`
	FailedCount      int `json:"failed_count" yaml:"failed_count"`
	UnsupportedCount int `json:"unsupported_count,omitzero" yaml:"unsupported_count,omitempty"`
}

type SubscriptionPreviewInput struct {
	Index       int                            `json:"index" yaml:"index"`
	Name        string                         `json:"name,omitempty" yaml:"name,omitempty"`
	Kind        string                         `json:"kind,omitempty" yaml:"kind,omitempty"`
	RefName     string                         `json:"ref_name,omitempty" yaml:"ref_name,omitempty"`
	Status      SubscriptionPreviewInputStatus `json:"status" yaml:"status"`
	BeforeCount int                            `json:"before_count" yaml:"before_count"`
	AfterCount  int                            `json:"after_count" yaml:"after_count"`
	Probe       *SubscriptionPreviewInputProbe `json:"probe,omitzero" yaml:"probe,omitempty"`
	Error       *SubscriptionPreviewInputError `json:"error,omitzero" yaml:"error,omitempty"`
}

type SubscriptionPreviewProbeSummary struct {
	TotalCount       int       `json:"total_count" yaml:"total_count"`
	AliveCount       int       `json:"alive_count" yaml:"alive_count"`
	FailedCount      int       `json:"failed_count" yaml:"failed_count"`
	UnsupportedCount int       `json:"unsupported_count,omitzero" yaml:"unsupported_count,omitempty"`
	CacheHitCount    int       `json:"cache_hit_count,omitzero" yaml:"cache_hit_count,omitempty"`
	Method           string    `json:"method,omitempty" yaml:"method,omitempty"`
	Core             string    `json:"core,omitempty" yaml:"core,omitempty"`
	CheckedAt        time.Time `json:"checked_at,omitzero" yaml:"checked_at,omitempty"`
}

type SubscriptionPreviewNodeProbe struct {
	Alive      bool      `json:"alive" yaml:"alive"`
	DurationMS int       `json:"duration_ms,omitzero" yaml:"duration_ms,omitempty"`
	Method     string    `json:"method,omitempty" yaml:"method,omitempty"`
	Core       string    `json:"core,omitempty" yaml:"core,omitempty"`
	Target     string    `json:"target,omitempty" yaml:"target,omitempty"`
	CacheHit   bool      `json:"cache_hit,omitzero" yaml:"cache_hit,omitempty"`
	CheckedAt  time.Time `json:"checked_at,omitzero" yaml:"checked_at,omitempty"`
	ErrorCode  string    `json:"error_code,omitempty" yaml:"error_code,omitempty"`
}

type SubscriptionPreviewResult struct {
	SubscriptionName    string                           `json:"subscription_name" yaml:"subscription_name"`
	Type                SubscriptionType                 `json:"type,omitempty" yaml:"type,omitempty"`
	Format              string                           `json:"format,omitempty" yaml:"format,omitempty"`
	BeforeCount         int                              `json:"before_count" yaml:"before_count"`
	AfterCount          int                              `json:"after_count" yaml:"after_count"`
	StatusCounts        map[string]int                   `json:"status_counts" yaml:"status_counts"`
	Inputs              []SubscriptionPreviewInput       `json:"inputs,omitempty" yaml:"inputs,omitempty"`
	Probe               *SubscriptionPreviewProbeSummary `json:"probe,omitzero" yaml:"probe,omitempty"`
	Nodes               []SubscriptionPreviewNodeDiff    `json:"nodes" yaml:"nodes"`
	Report              Report                           `json:"report,omitempty" yaml:"report,omitempty"`
	SnapshotCacheStatus string                           `json:"-" yaml:"-"`
}

type SubscriptionPreviewRequest struct {
	Name    string      `json:"name" yaml:"name"`
	Request RequestInfo `json:"request,omitempty" yaml:"request,omitempty"`
	Refresh bool        `json:"refresh,omitzero" yaml:"refresh,omitempty"`
}

type SubscriptionPreviewNodeDiff struct {
	RuntimeID   string                        `json:"runtime_id" yaml:"runtime_id"`
	Status      string                        `json:"status" yaml:"status"`
	InputIndex  *int                          `json:"input_index,omitempty" yaml:"input_index,omitempty"`
	Probe       *SubscriptionPreviewNodeProbe `json:"probe,omitzero" yaml:"probe,omitempty"`
	Before      *NodeIR                       `json:"before,omitzero" yaml:"before,omitempty"`
	After       *NodeIR                       `json:"after,omitzero" yaml:"after,omitempty"`
	TargetNames map[string]string             `json:"target_names,omitempty" yaml:"target_names,omitempty"`
}

type SubscriptionTrafficRequest struct {
	Name    string `json:"name,omitempty" yaml:"name,omitempty"`
	Refresh bool   `json:"refresh,omitzero" yaml:"refresh,omitempty"`
}

type SubscriptionTrafficResult struct {
	SubscriptionName string                   `json:"subscription_name" yaml:"subscription_name"`
	Type             SubscriptionType         `json:"type,omitempty" yaml:"type,omitempty"`
	Format           string                   `json:"format,omitempty" yaml:"format,omitempty"`
	Traffic          *SubscriptionTrafficItem `json:"traffic,omitzero" yaml:"traffic,omitempty"`
}

// RenderRequest describes a single render invocation.
type RenderRequest struct {
	Format     string          `json:"format" yaml:"format"`
	Nodes      []NodeIR        `json:"nodes,omitempty" yaml:"nodes,omitempty"`
	Target     string          `json:"target,omitempty" yaml:"target,omitempty"`
	Processors []ProcessorSpec `json:"processors,omitempty" yaml:"processors,omitempty"`
	Options    RenderOptions   `json:"options,omitempty" yaml:"options,omitempty"`
}

type RenderResult struct {
	ContentType string `json:"content_type,omitempty" yaml:"content_type,omitempty"`
	Body        []byte `json:"body,omitempty" yaml:"body,omitempty"`
	Report      Report `json:"report,omitempty" yaml:"report,omitempty"`
}

type SubscriptionRenderRequest struct {
	Name    string      `json:"name" yaml:"name"`
	Format  string      `json:"format,omitempty" yaml:"format,omitempty"`
	Request RequestInfo `json:"request,omitempty" yaml:"request,omitempty"`
	Refresh bool        `json:"refresh,omitzero" yaml:"refresh,omitempty"`
}

// ConvertRequest describes a direct parse-then-render invocation.
type ConvertRequest struct {
	FromFormat       string            `json:"from_format" yaml:"from_format"`
	ToFormat         string            `json:"to_format" yaml:"to_format"`
	Content          []byte            `json:"content,omitempty" yaml:"content,omitempty"`
	Remote           *RemoteInput      `json:"remote,omitzero" yaml:"remote,omitempty"`
	RemoteBatch      *RemoteBatchInput `json:"remote_batch,omitzero" yaml:"remote_batch,omitempty"`
	ParseProcessors  []ProcessorSpec   `json:"parse_processors,omitempty" yaml:"parse_processors,omitempty"`
	RenderProcessors []ProcessorSpec   `json:"render_processors,omitempty" yaml:"render_processors,omitempty"`
	Options          RenderOptions     `json:"options,omitempty" yaml:"options,omitempty"`
	Meta             map[string]string `json:"meta,omitempty" yaml:"meta,omitempty"`
}

// FileRequest describes a single file generation request.
// A request may either embed the spec inline (Spec) or refer to a stored spec (Name).
type FileRequest struct {
	Name    string            `json:"name,omitempty" yaml:"name,omitempty"`
	Spec    *FileSpec         `json:"spec,omitzero" yaml:"spec,omitempty"`
	Target  string            `json:"target,omitempty" yaml:"target,omitempty"`
	Request RequestInfo       `json:"request,omitempty" yaml:"request,omitempty"`
	Meta    map[string]string `json:"meta,omitempty" yaml:"meta,omitempty"`
	Refresh bool              `json:"refresh,omitzero" yaml:"refresh,omitempty"`
}

type FileResult struct {
	File        FileDocument `json:"file" yaml:"file"`
	Content     []byte       `json:"content,omitempty" yaml:"content,omitempty"`
	ContentType string       `json:"content_type,omitempty" yaml:"content_type,omitempty"`
	Response    ResponseInfo `json:"response,omitempty" yaml:"response,omitempty"`
	Report      Report       `json:"report,omitempty" yaml:"report,omitempty"`
}
