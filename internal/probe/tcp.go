package probe

import (
	"context"
	"errors"
	"net"
	"strconv"
	"time"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

type TCPBackend struct {
	dialer       Dialer
	customDialer bool
	now          func() time.Time
}

func NewTCPBackend(dialer Dialer, now func() time.Time) *TCPBackend {
	customDialer := dialer != nil
	if dialer == nil {
		dialer = &net.Dialer{}
	}
	if now == nil {
		now = time.Now
	}
	return &TCPBackend{dialer: dialer, customDialer: customDialer, now: now}
}

func (b *TCPBackend) Method() domain.ProbeMethod { return domain.ProbeTCPConnect }

func (b *TCPBackend) Name() string { return "tcp_connect" }

func (b *TCPBackend) Version() string { return "" }

func (b *TCPBackend) Probe(ctx context.Context, backendReq BackendRequest, nodes []domain.NodeIR) (*domain.ProbeResult, error) {
	req := backendReq.Probe
	timeout := timeoutFromRequest(req)
	if connectTimeout := connectTimeoutFromRequest(req); connectTimeout > 0 {
		timeout = connectTimeout
	}
	attempts := attemptsFromRequest(req)
	dialer := b.dialer
	if !b.customDialer && autoDetectInterfaceFromRequest(req) {
		dialer = physicalInterfaceDialer()
	}

	result := runProbeBatch(ctx, probeBatchConfig{
		backend:        b,
		req:            req,
		nodes:          nodes,
		panicErrorCode: string(domain.CodeProbeTCPFailed),
		now:            b.now,
	}, func(_ int, node domain.NodeIR) domain.NodeProbeResult {
		return b.probeNode(ctx, req, node, dialer, timeout, attempts)
	})
	if req.ExpectedStatus != "" {
		result.Report.Warnings = append(result.Report.Warnings, domain.Warning{
			Code:    "probe_expected_status_unsupported",
			Message: "expected_status is only meaningful for url_test; tcp_connect ignored it",
		})
	}
	return result, nil
}

func (b *TCPBackend) probeNode(ctx context.Context, req domain.ProbeRequest, node domain.NodeIR, dialer Dialer, timeout time.Duration, attempts int) domain.NodeProbeResult {
	if node.Server == "" {
		return resultForError(req, node, "probe_node_invalid", errors.New("node server is required"), b.now())
	}
	if node.Port == 0 {
		return resultForError(req, node, "probe_node_invalid", errors.New("node port is required"), b.now())
	}
	address := net.JoinHostPort(node.Server, strconv.Itoa(int(node.Port)))
	var lastErr error
	for range attempts {
		attemptCtx, cancel := context.WithTimeout(ctx, timeout)
		start := b.now()
		conn, err := dialer.DialContext(attemptCtx, "tcp", address)
		elapsed := b.now().Sub(start)
		cancel()
		if err == nil {
			_ = conn.Close()
			return successResult(req, node, int(elapsed/time.Millisecond), b.now())
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return resultForError(req, node, errorCodeForDial(lastErr), lastErr, b.now())
}

func errorCodeForDial(err error) string {
	if err == nil {
		return ""
	}
	return classifyProbeError(err, domain.CodeProbeTCPFailed)
}
