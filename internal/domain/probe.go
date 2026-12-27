package domain

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"
)

type ProbeMethod string

const (
	ProbeTCPConnect ProbeMethod = "tcp_connect"
	ProbeUDPNTP     ProbeMethod = "udp_ntp"
	ProbeURLTest    ProbeMethod = "url_test"
)

const (
	// DefaultProbeURLTestURL is the target used when a URL-test request omits its URL.
	DefaultProbeURLTestURL = "https://cp.cloudflare.com"
	// DefaultProbeNTPServer is the NTP host used when a UDP NTP request omits its server.
	DefaultProbeNTPServer = "time.apple.com"
	// MaxProbeExpectedStatusAlternatives bounds status expression complexity.
	MaxProbeExpectedStatusAlternatives = 28
)

const (
	CodeProbeBackendUnavailable ErrorCode = "probe_backend_unavailable"
	CodeProbeCoreUnavailable    ErrorCode = "probe_core_unavailable"
	CodeProbeCoreStartFailed    ErrorCode = "probe_core_start_failed"
	CodeProbeCoreAPIFailed      ErrorCode = "probe_core_api_failed"
	CodeProbeNodeUnsupported    ErrorCode = "probe_node_unsupported"
	CodeProbeInvalidTarget      ErrorCode = "probe_invalid_target"
	CodeProbeTimeout            ErrorCode = "probe_timeout"
	CodeProbeTCPFailed          ErrorCode = "probe_tcp_failed"
	CodeProbeUDPNTPFailed       ErrorCode = "probe_udp_ntp_failed"
)

// ProbeOptions defines the canonical probing options shared across node
// processors, JavaScript api.probe calls, and published JSON Schemas.
type ProbeOptions struct {
	Method              string `json:"method,omitempty" yaml:"method,omitempty" jsonschema:"Probe method" enum:"tcp_connect,udp_ntp,url_test"`
	Core                string `json:"core,omitempty" yaml:"core,omitempty" jsonschema:"Optional proxy core selector"`
	URL                 string `json:"url,omitempty" yaml:"url,omitempty" jsonschema:"URL used for URL tests"`
	NTPServer           string `json:"ntp_server,omitempty" yaml:"ntp_server,omitempty" jsonschema:"NTP server used for UDP NTP probes"`
	ExpectedStatus      string `json:"expected_status,omitempty" yaml:"expected_status,omitempty" jsonschema:"Expected HTTP status expression"`
	TimeoutMS           int    `json:"timeout_ms,omitzero" yaml:"timeout_ms,omitempty" jsonschema:"Per-attempt timeout in milliseconds" minimum:"0"`
	ConnectTimeoutMS    int    `json:"connect_timeout_ms,omitzero" yaml:"connect_timeout_ms,omitempty" jsonschema:"Initial connection handshake timeout in milliseconds" minimum:"0"`
	Attempts            int    `json:"attempts,omitzero" yaml:"attempts,omitempty" jsonschema:"Number of probe attempts" minimum:"0"`
	Concurrency         int    `json:"concurrency,omitzero" yaml:"concurrency,omitempty" jsonschema:"Maximum concurrent probes" minimum:"0"`
	AutoDetectInterface *bool  `json:"auto_detect_interface,omitempty" yaml:"auto_detect_interface,omitempty" jsonschema:"Bind probe sockets to the detected default physical interface to bypass local TUN"`
	CacheTTLSeconds     int    `json:"cache_ttl_seconds,omitzero" yaml:"cache_ttl_seconds,omitempty" jsonschema:"Successful result cache lifetime in seconds" minimum:"0"`
}

// ToRequest builds a ProbeRequest from canonical ProbeOptions without per-caller field copying.
func (o ProbeOptions) ToRequest(input NodeInput, meta map[string]string) ProbeRequest {
	return ProbeRequest{
		Input:               input,
		Method:              ProbeMethod(o.Method),
		Core:                strings.TrimSpace(o.Core),
		URL:                 strings.TrimSpace(o.URL),
		NTPServer:           o.NTPServer,
		ExpectedStatus:      o.ExpectedStatus,
		TimeoutMS:           o.TimeoutMS,
		ConnectTimeoutMS:    o.ConnectTimeoutMS,
		Attempts:            o.Attempts,
		Concurrency:         o.Concurrency,
		AutoDetectInterface: o.AutoDetectInterface,
		CacheTTLSeconds:     o.CacheTTLSeconds,
		Meta:                maps.Clone(meta),
	}
}

// NormalizeProbeMethod canonicalizes probe method aliases and separators.
func NormalizeProbeMethod(method ProbeMethod) ProbeMethod {
	raw := strings.ToLower(strings.TrimSpace(string(method)))
	raw = strings.ReplaceAll(raw, "-", "_")
	switch raw {
	case "":
		return ""
	case string(ProbeTCPConnect):
		return ProbeTCPConnect
	case string(ProbeUDPNTP):
		return ProbeUDPNTP
	case string(ProbeURLTest), "urltest":
		return ProbeURLTest
	default:
		return ProbeMethod(raw)
	}
}

// NormalizeProbeCore canonicalizes proxy core names for probing.
func NormalizeProbeCore(core string) string {
	raw := strings.ToLower(strings.TrimSpace(core))
	raw = strings.ReplaceAll(raw, "_", "-")
	switch raw {
	case "singbox":
		return "sing-box"
	default:
		return raw
	}
}

// ProbeURLTestTarget returns the request URL or DefaultProbeURLTestURL when omitted.
func ProbeURLTestTarget(req ProbeRequest) string {
	if target := strings.TrimSpace(req.URL); target != "" {
		return target
	}
	return DefaultProbeURLTestURL
}

// ProbeNTPServerFromRequest returns the request NTP server or DefaultProbeNTPServer when omitted.
func ProbeNTPServerFromRequest(req ProbeRequest) string {
	if server := strings.TrimSpace(req.NTPServer); server != "" {
		return server
	}
	return DefaultProbeNTPServer
}

type probeExpectedStatusRange struct {
	start uint16
	end   uint16
}

// ProbeExpectedStatusMatcher matches HTTP status codes against a parsed expected_status expression.
type ProbeExpectedStatusMatcher struct {
	expression string
	ranges     []probeExpectedStatusRange
}

// NormalizeProbeExpectedStatus validates an expected HTTP status expression and
// returns its canonical slash-separated representation while preserving an
// omitted expression as empty.
func NormalizeProbeExpectedStatus(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	matcher, err := ParseProbeExpectedStatus(raw)
	if err != nil {
		return "", err
	}
	return matcher.String(), nil
}

// ParseProbeExpectedStatus parses an HTTP status expression such as "200-299" or "200,204".
func ParseProbeExpectedStatus(raw string) (ProbeExpectedStatusMatcher, error) {
	expression := strings.TrimSpace(raw)
	if expression == "" || expression == "*" {
		return ProbeExpectedStatusMatcher{expression: "*"}, nil
	}
	expression = strings.ReplaceAll(expression, ",", "/")
	alternatives := strings.Split(expression, "/")
	if len(alternatives) > MaxProbeExpectedStatusAlternatives {
		return ProbeExpectedStatusMatcher{}, fmt.Errorf(
			"expected_status has %d alternatives; maximum is %d",
			len(alternatives),
			MaxProbeExpectedStatusAlternatives,
		)
	}
	matcher := ProbeExpectedStatusMatcher{}
	normalizedAlternatives := make([]string, len(alternatives))
	for i, alternative := range alternatives {
		alternative = strings.TrimSpace(alternative)
		normalizedAlternatives[i] = alternative
		if alternative == "" {
			continue
		}
		start, end, err := parseProbeExpectedStatusRange(alternative)
		if err != nil {
			return ProbeExpectedStatusMatcher{}, fmt.Errorf(
				"invalid expected_status alternative %q: %w",
				alternative,
				err,
			)
		}
		matcher.ranges = append(matcher.ranges, probeExpectedStatusRange{start: start, end: end})
	}
	matcher.expression = strings.Join(normalizedAlternatives, "/")
	return matcher, nil
}

func parseProbeExpectedStatusRange(raw string) (uint16, uint16, error) {
	parts := strings.Split(raw, "-")
	if len(parts) > 2 || parts[0] == "" || (len(parts) == 2 && parts[1] == "") {
		return 0, 0, fmt.Errorf("expected an unsigned integer or inclusive range")
	}
	startValue, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 16)
	if err != nil {
		return 0, 0, err
	}
	endValue := startValue
	if len(parts) == 2 {
		endValue, err = strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 16)
		if err != nil {
			return 0, 0, err
		}
	}
	if startValue > endValue {
		return 0, 0, fmt.Errorf("range start %d exceeds end %d", startValue, endValue)
	}
	return uint16(startValue), uint16(endValue), nil
}

func (m ProbeExpectedStatusMatcher) Match(statusCode int) bool {
	if len(m.ranges) == 0 {
		return true
	}
	if statusCode < 0 || statusCode > int(^uint16(0)) {
		return false
	}
	status := uint16(statusCode)
	for _, candidate := range m.ranges {
		if status >= candidate.start && status <= candidate.end {
			return true
		}
	}
	return false
}

func (m ProbeExpectedStatusMatcher) String() string {
	if len(m.ranges) == 0 {
		return "*"
	}
	return m.expression
}

type ProbeRequest struct {
	Input               NodeInput         `json:"input" yaml:"input"`
	Method              ProbeMethod       `json:"method,omitempty" yaml:"method,omitempty"`
	Core                string            `json:"core,omitempty" yaml:"core,omitempty"`
	URL                 string            `json:"url,omitempty" yaml:"url,omitempty"`
	NTPServer           string            `json:"ntp_server,omitempty" yaml:"ntp_server,omitempty"`
	ExpectedStatus      string            `json:"expected_status,omitempty" yaml:"expected_status,omitempty"`
	TimeoutMS           int               `json:"timeout_ms,omitzero" yaml:"timeout_ms,omitempty"`
	ConnectTimeoutMS    int               `json:"connect_timeout_ms,omitzero" yaml:"connect_timeout_ms,omitempty"`
	Attempts            int               `json:"attempts,omitzero" yaml:"attempts,omitempty"`
	Concurrency         int               `json:"concurrency,omitzero" yaml:"concurrency,omitempty"`
	AutoDetectInterface *bool             `json:"auto_detect_interface,omitempty" yaml:"auto_detect_interface,omitempty"`
	CacheTTLSeconds     int               `json:"cache_ttl_seconds,omitzero" yaml:"cache_ttl_seconds,omitempty"`
	Meta                map[string]string `json:"meta,omitempty" yaml:"meta,omitempty"`
}

type ProbeResult struct {
	Results []NodeProbeResult `json:"results" yaml:"results"`
	Report  Report            `json:"report,omitempty" yaml:"report,omitempty"`
}

type NodeProbeResult struct {
	RuntimeID  string    `json:"runtime_id" yaml:"runtime_id"`
	NodeName   string    `json:"node_name" yaml:"node_name"`
	Method     string    `json:"method" yaml:"method"`
	Target     string    `json:"target,omitempty" yaml:"target,omitempty"`
	Core       string    `json:"core,omitempty" yaml:"core,omitempty"`
	Backend    string    `json:"backend,omitempty" yaml:"backend,omitempty"`
	CacheHit   bool      `json:"cache_hit,omitzero" yaml:"cache_hit,omitempty"`
	Alive      bool      `json:"alive" yaml:"alive"`
	DurationMS int       `json:"duration_ms,omitzero" yaml:"duration_ms,omitempty"`
	CheckedAt  time.Time `json:"checked_at" yaml:"checked_at"`
	ErrorCode  string    `json:"error_code,omitempty" yaml:"error_code,omitempty"`
	Error      string    `json:"error,omitempty" yaml:"error,omitempty"`
}

type ProbeReport struct {
	Backend          string                 `json:"backend,omitempty" yaml:"backend,omitempty"`
	BackendVersion   string                 `json:"backend_version,omitempty" yaml:"backend_version,omitempty"`
	Method           string                 `json:"method,omitempty" yaml:"method,omitempty"`
	Core             string                 `json:"core,omitempty" yaml:"core,omitempty"`
	SuccessCount     int                    `json:"success_count" yaml:"success_count"`
	UnsupportedCount int                    `json:"unsupported_count,omitzero" yaml:"unsupported_count,omitempty"`
	FailureCount     int                    `json:"failure_count" yaml:"failure_count"`
	CacheHitCount    int                    `json:"cache_hit_count,omitzero" yaml:"cache_hit_count,omitempty"`
	ErrorCounts      map[string]int         `json:"error_counts,omitzero" yaml:"error_counts,omitempty"`
	Dimensions       []ProbeReportDimension `json:"dimensions,omitempty" yaml:"dimensions,omitempty"`
}

type ProbeReportDimension struct {
	Method           string         `json:"method,omitempty" yaml:"method,omitempty"`
	Core             string         `json:"core,omitempty" yaml:"core,omitempty"`
	SuccessCount     int            `json:"success_count" yaml:"success_count"`
	UnsupportedCount int            `json:"unsupported_count,omitzero" yaml:"unsupported_count,omitempty"`
	FailureCount     int            `json:"failure_count" yaml:"failure_count"`
	CacheHitCount    int            `json:"cache_hit_count,omitzero" yaml:"cache_hit_count,omitempty"`
	ErrorCounts      map[string]int `json:"error_counts,omitzero" yaml:"error_counts,omitempty"`
}
