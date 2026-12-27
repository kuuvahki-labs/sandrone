package domain

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"time"
)

type RemoteDefaults struct {
	UserAgent string `json:"user_agent,omitempty" yaml:"user_agent,omitempty"`
	Proxy     string `json:"proxy,omitempty" yaml:"proxy,omitempty"`
	TimeoutMS int    `json:"timeout_ms,omitzero" yaml:"timeout_ms,omitempty"`
}

type ProbeDefaults struct {
	Method              string `json:"method,omitempty" yaml:"method,omitempty"`
	Core                string `json:"core,omitempty" yaml:"core,omitempty"`
	URL                 string `json:"url,omitempty" yaml:"url,omitempty"`
	NTPServer           string `json:"ntp_server,omitempty" yaml:"ntp_server,omitempty"`
	ExpectedStatus      string `json:"expected_status" yaml:"expected_status"`
	TimeoutMS           int    `json:"timeout_ms,omitzero" yaml:"timeout_ms,omitempty"`
	ConnectTimeoutMS    int    `json:"connect_timeout_ms,omitzero" yaml:"connect_timeout_ms,omitempty"`
	Attempts            int    `json:"attempts,omitzero" yaml:"attempts,omitempty"`
	Concurrency         int    `json:"concurrency,omitzero" yaml:"concurrency,omitempty"`
	AutoDetectInterface bool   `json:"auto_detect_interface,omitzero" yaml:"auto_detect_interface,omitempty"`
}

// ApplyTo fills unset ProbeRequest fields from project ProbeDefaults and cache TTL defaults.
func (d ProbeDefaults) ApplyTo(req ProbeRequest, defaultCacheTTLSeconds int) ProbeRequest {
	out := req
	if strings.TrimSpace(string(out.Method)) == "" {
		out.Method = ProbeMethod(d.Method)
	}
	if strings.TrimSpace(out.Core) == "" {
		out.Core = d.Core
	}
	if strings.TrimSpace(out.URL) == "" {
		out.URL = d.URL
	}
	if strings.TrimSpace(out.NTPServer) == "" {
		out.NTPServer = d.NTPServer
	}
	if out.Method == ProbeURLTest && strings.TrimSpace(out.ExpectedStatus) == "" {
		out.ExpectedStatus = d.ExpectedStatus
	}
	if out.TimeoutMS <= 0 {
		out.TimeoutMS = d.TimeoutMS
	}
	if out.ConnectTimeoutMS <= 0 {
		out.ConnectTimeoutMS = d.ConnectTimeoutMS
	}
	if out.Attempts <= 0 {
		out.Attempts = d.Attempts
	}
	if out.Concurrency <= 0 {
		out.Concurrency = d.Concurrency
	}
	if out.AutoDetectInterface == nil && d.AutoDetectInterface {
		enabled := true
		out.AutoDetectInterface = &enabled
	}
	if out.CacheTTLSeconds <= 0 {
		out.CacheTTLSeconds = defaultCacheTTLSeconds
	}
	return out
}

type ScriptDefaults struct {
	TimeoutMS int `json:"timeout_ms" yaml:"timeout_ms"`
}

type CacheDefaults struct {
	FetchTTLSeconds    int `json:"fetch_ttl_seconds,omitzero" yaml:"fetch_ttl_seconds,omitempty"`
	ProbeTTLSeconds    int `json:"probe_ttl_seconds,omitzero" yaml:"probe_ttl_seconds,omitempty"`
	SnapshotTTLSeconds int `json:"snapshot_ttl_seconds,omitzero" yaml:"snapshot_ttl_seconds,omitempty"`
}

type Settings struct {
	SchemaVersion    int                      `json:"schema_version"`
	HTTP             HTTPSettings             `json:"http"`
	MCP              MCPSettings              `json:"mcp"`
	Log              LogSettings              `json:"log"`
	RemoteDefaults   RemoteDefaults           `json:"remote_defaults"`
	ProbeDefaults    ProbeDefaults            `json:"probe_defaults"`
	ScriptDefaults   ScriptDefaults           `json:"script_defaults"`
	CacheDefaults    CacheDefaults            `json:"cache_defaults"`
	Appearance       AppearanceSettings       `json:"appearance"`
	Subscriptions    SubscriptionSettings     `json:"subscriptions"`
	ScheduledRefresh ScheduledRefreshSettings `json:"scheduled_refresh"`

	cacheDefaultsSet bool
}

func (s *Settings) UnmarshalJSONFrom(decoder *jsontext.Decoder) error {
	type settingsAlias Settings
	var raw struct {
		settingsAlias
		CacheDefaults *CacheDefaults `json:"cache_defaults"`
	}
	if err := json.UnmarshalDecode(decoder, &raw); err != nil {
		return err
	}
	*s = Settings(raw.settingsAlias)
	s.CacheDefaults = CacheDefaults{}
	s.cacheDefaultsSet = false
	if raw.CacheDefaults != nil {
		s.CacheDefaults = *raw.CacheDefaults
		s.cacheDefaultsSet = true
	}
	return nil
}

func (s Settings) CacheDefaultsSpecified() bool {
	return s.cacheDefaultsSet ||
		s.CacheDefaults.FetchTTLSeconds != 0 ||
		s.CacheDefaults.ProbeTTLSeconds != 0 ||
		s.CacheDefaults.SnapshotTTLSeconds != 0
}

func (s *Settings) SpecifyCacheDefaults(value CacheDefaults) {
	s.CacheDefaults = value
	s.cacheDefaultsSet = true
}

type HTTPSettings struct {
	Listen string `json:"listen"`
}

type MCPSettings struct {
	Path           string `json:"path"`
	MaxOutputBytes int    `json:"max_output_bytes"`
}

type LogSettings struct {
	Level string `json:"level"`
}

type AppearanceSettings struct {
	ThemeMode string `json:"theme_mode"`
	Locale    string `json:"locale"`
}

type SubscriptionSettings struct {
	AutoLoadTraffic bool             `json:"auto_load_traffic"`
	IgnoredWarnings []IgnoredWarning `json:"ignored_warnings"`
}

type IgnoredWarning struct {
	Code   string `json:"code"`
	Field  string `json:"field,omitempty"`
	Source string `json:"source,omitempty"`
	Target string `json:"target,omitempty"`
}

type ScheduledRefreshTarget struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type ScheduledRefreshSettings struct {
	Enabled  bool                     `json:"enabled"`
	Schedule string                   `json:"schedule"`
	Targets  []ScheduledRefreshTarget `json:"targets"`
}

type SettingsUpdate struct {
	SchemaVersion    int                      `json:"schema_version"`
	HTTP             HTTPSettings             `json:"http"`
	MCP              MCPSettings              `json:"mcp"`
	Log              LogSettings              `json:"log"`
	RemoteDefaults   RemoteDefaults           `json:"remote_defaults"`
	ProbeDefaults    ProbeDefaults            `json:"probe_defaults"`
	ScriptDefaults   ScriptDefaults           `json:"script_defaults"`
	CacheDefaults    CacheDefaults            `json:"cache_defaults"`
	Appearance       AppearanceSettings       `json:"appearance"`
	Subscriptions    SubscriptionSettings     `json:"subscriptions"`
	ScheduledRefresh ScheduledRefreshSettings `json:"scheduled_refresh"`
}

type SettingsView struct {
	SchemaVersion    int                      `json:"schema_version"`
	HTTP             HTTPSettings             `json:"http"`
	MCP              MCPSettings              `json:"mcp"`
	Log              LogSettings              `json:"log"`
	RemoteDefaults   RemoteDefaults           `json:"remote_defaults"`
	ProbeDefaults    ProbeDefaults            `json:"probe_defaults"`
	ScriptDefaults   ScriptDefaults           `json:"script_defaults"`
	CacheDefaults    CacheDefaults            `json:"cache_defaults"`
	Appearance       AppearanceSettings       `json:"appearance"`
	Subscriptions    SubscriptionSettings     `json:"subscriptions"`
	ScheduledRefresh ScheduledRefreshSettings `json:"scheduled_refresh"`
}

// View projects Settings into its public wire representation.
func (s Settings) View() SettingsView {
	return SettingsView{
		SchemaVersion:    s.SchemaVersion,
		HTTP:             s.HTTP,
		MCP:              s.MCP,
		Log:              s.Log,
		RemoteDefaults:   s.RemoteDefaults,
		ProbeDefaults:    s.ProbeDefaults,
		ScriptDefaults:   s.ScriptDefaults,
		CacheDefaults:    s.CacheDefaults,
		Appearance:       s.Appearance,
		Subscriptions:    s.Subscriptions,
		ScheduledRefresh: s.ScheduledRefresh,
	}
}

// Update converts Settings into a SettingsUpdate value with compile-time parity between View and Update.
func (s Settings) Update() SettingsUpdate {
	return SettingsUpdate(s.View())
}

// SettingsFromUpdate constructs Settings from a SettingsUpdate while marking cache_defaults specified.
func SettingsFromUpdate(update SettingsUpdate) Settings {
	view := SettingsView(update)
	out := Settings{
		SchemaVersion:    view.SchemaVersion,
		HTTP:             view.HTTP,
		MCP:              view.MCP,
		Log:              view.Log,
		RemoteDefaults:   view.RemoteDefaults,
		ProbeDefaults:    view.ProbeDefaults,
		ScriptDefaults:   view.ScriptDefaults,
		Appearance:       view.Appearance,
		Subscriptions:    view.Subscriptions,
		ScheduledRefresh: view.ScheduledRefresh,
	}
	out.SpecifyCacheDefaults(view.CacheDefaults)
	return out
}

type ScheduledRefreshStatus struct {
	Enabled          bool       `json:"enabled"`
	Running          bool       `json:"running"`
	NextRunAt        *time.Time `json:"next_run_at,omitzero"`
	LastStartedAt    *time.Time `json:"last_started_at,omitzero"`
	LastCompletedAt  *time.Time `json:"last_completed_at,omitzero"`
	LastSuccessCount int        `json:"last_success_count"`
	LastFailureCount int        `json:"last_failure_count"`
	SkippedCount     int        `json:"skipped_count"`
	LastSkippedAt    *time.Time `json:"last_skipped_at,omitzero"`
}

type SettingsSnapshot struct {
	Settings        SettingsView      `json:"settings"`
	Effective       SettingsView      `json:"effective"`
	Overrides       map[string]string `json:"overrides"`
	RestartRequired []string          `json:"restart_required"`
}
