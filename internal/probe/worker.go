package probe

import (
	"cmp"
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

const probeWorkerPanicMessage = "probe worker panicked"

type probeBatchConfig struct {
	backend            Backend
	req                domain.ProbeRequest
	nodes              []domain.NodeIR
	skipped            map[int]string
	defaultSkipMessage string
	panicErrorCode     string
	now                func() time.Time
}

func runProbeBatch(ctx context.Context, cfg probeBatchConfig, fn func(index int, node domain.NodeIR) domain.NodeProbeResult) *domain.ProbeResult {
	now := cfg.now
	if now == nil {
		now = time.Now
	}
	results := make([]domain.NodeProbeResult, len(cfg.nodes))
	concurrency := min(concurrencyFromRequest(cfg.req), max(1, len(cfg.nodes)))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, node := range cfg.nodes {
		wg.Go(func() {
			defer recoverProbeWorkerPanic(&results[i], cfg.req, node, cfg.panicErrorCode)
			if message, ok := cfg.skipped[i]; ok {
				results[i] = resultForError(
					cfg.req,
					node,
					string(domain.CodeProbeNodeUnsupported),
					errors.New(cmp.Or(message, cfg.defaultSkipMessage)),
					now(),
				)
				return
			}
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[i] = resultForError(cfg.req, node, "probe_context_canceled", ctx.Err(), now())
				return
			}
			results[i] = fn(i, node)
		})
	}
	wg.Wait()

	name := cfg.backend.Name()
	report := ReportForResults(name, cfg.backend.Version(), string(cfg.req.Method), cfg.req.Core, cfg.nodes, results)
	for i := range results {
		results[i].Backend = name
	}
	return &domain.ProbeResult{Results: results, Report: report}
}

func recoverProbeWorkerPanic(result *domain.NodeProbeResult, req domain.ProbeRequest, node domain.NodeIR, code string) {
	if recover() == nil {
		return
	}
	*result = resultForError(req, node, code, errors.New(probeWorkerPanicMessage), time.Now())
}

func classifyProbeError(err error, fallback domain.ErrorCode) string {
	if err == nil {
		return string(fallback)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return string(domain.CodeProbeTimeout)
	}
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return string(domain.CodeProbeTimeout)
	}
	if errors.Is(err, context.Canceled) {
		return "probe_context_canceled"
	}
	return string(fallback)
}
