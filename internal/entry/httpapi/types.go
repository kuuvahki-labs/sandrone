package httpapi

import "github.com/kuuvahki-labs/sandrone/internal/domain"

type convertRequest struct {
	RemoteBatch      *domain.RemoteBatchInput `json:"remote_batch,omitzero"`
	FromFormat       string                   `json:"from_format"`
	ToFormat         string                   `json:"to_format"`
	Content          *string                  `json:"content,omitzero"`
	Remote           *domain.RemoteInput      `json:"remote,omitzero"`
	ParseProcessors  []domain.ProcessorSpec   `json:"parse_processors,omitempty"`
	RenderProcessors []domain.ProcessorSpec   `json:"render_processors,omitempty"`
	Options          domain.RenderOptions     `json:"options,omitempty"`
	Meta             map[string]string        `json:"meta,omitempty"`
}

type subscriptionRenderRequest struct {
	Format  string            `json:"format"`
	Args    map[string]string `json:"args,omitempty"`
	Refresh bool              `json:"refresh,omitzero"`
}

type agentRenderResponse struct {
	ContentType string        `json:"content_type,omitempty"`
	Body        string        `json:"body"`
	Report      domain.Report `json:"report"`
}

type subscriptionTrafficRequest struct {
	Refresh bool `json:"refresh,omitzero"`
}

type subscriptionPreviewRequest struct {
	Args    map[string]string `json:"args,omitempty"`
	Refresh bool              `json:"refresh,omitzero"`
}

type renderResponse struct {
	ContentType string              `json:"content_type,omitempty"`
	Body        string              `json:"body,omitempty"`
	Response    domain.ResponseInfo `json:"response,omitempty"`
	Warnings    []domain.Warning    `json:"warnings"`
}

type sourceResponse struct {
	ContentType string `json:"content_type,omitempty"`
	Body        string `json:"body"`
}

type inspectResponse struct {
	domain.InspectResult
	Catalogs inspectCatalogs `json:"catalogs"`
}

type inspectCatalogs struct {
	Formats    string `json:"formats"`
	Schemas    string `json:"schemas"`
	Processors string `json:"processors"`
	FileKinds  string `json:"file_kinds"`
}

type shareListResponse struct {
	Shares []shareResponse `json:"shares"`
}

type shareResponse struct {
	domain.Share
	TargetType      string            `json:"target_type,omitempty"`
	PublicFilename  string            `json:"public_filename"`
	FormatFilenames map[string]string `json:"format_filenames,omitempty"`
}

type subscriptionPreviewResponse struct {
	SubscriptionName string                                  `json:"subscription_name"`
	Type             domain.SubscriptionType                 `json:"type,omitempty"`
	Format           string                                  `json:"format,omitempty"`
	BeforeCount      int                                     `json:"before_count"`
	AfterCount       int                                     `json:"after_count"`
	StatusCounts     map[string]int                          `json:"status_counts"`
	Inputs           []domain.SubscriptionPreviewInput       `json:"inputs,omitempty"`
	Probe            *domain.SubscriptionPreviewProbeSummary `json:"probe,omitzero"`
	Nodes            []domain.SubscriptionPreviewNodeDiff    `json:"nodes"`
	Warnings         []domain.Warning                        `json:"warnings"`
}

type errorResponse struct {
	Report *domain.Report `json:"report,omitzero"`
	Error  errorBody      `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
