package service

import (
	"strings"

	"github.com/kuuvahki-labs/sandrone/internal/buildinfo"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func (s *Service) remoteInputWithDefaults(input domain.RemoteInput) domain.RemoteInput {
	settings := s.currentSettings()
	defaults := settings.RemoteDefaults
	out := input
	if strings.TrimSpace(out.UserAgent) == "" {
		out.UserAgent = defaults.UserAgent
	}
	if strings.TrimSpace(out.UserAgent) == "" {
		out.UserAgent = buildinfo.UserAgent()
	}
	if strings.TrimSpace(out.Proxy) == "" {
		out.Proxy = defaults.Proxy
	}
	if out.TimeoutMS <= 0 {
		out.TimeoutMS = defaults.TimeoutMS
	}
	if out.CacheTTLSeconds <= 0 {
		out.CacheTTLSeconds = settings.CacheDefaults.FetchTTLSeconds
	}
	return out
}

func (s *Service) probeRequestWithDefaults(req domain.ProbeRequest) domain.ProbeRequest {
	settings := s.currentSettings()
	return settings.ProbeDefaults.ApplyTo(req, settings.CacheDefaults.ProbeTTLSeconds)
}
