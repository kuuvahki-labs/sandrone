package probe

import "github.com/kuuvahki-labs/sandrone/internal/domain"

const maxExpectedStatusAlternatives = domain.MaxProbeExpectedStatusAlternatives

type expectedStatusMatcher = domain.ProbeExpectedStatusMatcher

// NormalizeExpectedStatus validates an expected HTTP status expression and
// returns its canonical slash-separated representation while preserving an
// omitted expression as empty.
func NormalizeExpectedStatus(raw string) (string, error) {
	return domain.NormalizeProbeExpectedStatus(raw)
}

func parseExpectedStatus(raw string) (expectedStatusMatcher, error) {
	return domain.ParseProbeExpectedStatus(raw)
}
