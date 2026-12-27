//go:build probe_singbox

package probe

import (
	"context"
	"crypto/tls"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net"
	"sync"
	"time"

	box "github.com/sagernet/sing-box"
	boxadapter "github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func init() {
	builtinBackendFactories = append(builtinBackendFactories, func(e *Engine) Backend {
		return &SingBoxBackend{now: e.now}
	})
	builtinBackendFactories = append(builtinBackendFactories, func(e *Engine) Backend {
		return &SingBoxNTPBackend{now: e.now}
	})
}

type SingBoxBackend struct {
	now         func() time.Time
	probeNodeFn func(ctx context.Context, req domain.ProbeRequest, node domain.NodeIR, instance *box.Box, target urlTestTarget, expectedStatus expectedStatusMatcher, tlsClientConfig *tls.Config, timeout, connectTimeout time.Duration, attempts int) domain.NodeProbeResult
}

type singBoxURLTestDialer struct {
	outbound N.Dialer
}

func (d singBoxURLTestDialer) DialContext(ctx context.Context, networkName, address string) (net.Conn, error) {
	return d.outbound.DialContext(ctx, networkName, M.ParseSocksaddr(address))
}

func (b *SingBoxBackend) Method() domain.ProbeMethod { return domain.ProbeURLTest }

func (b *SingBoxBackend) Core() string { return "sing-box" }

func (b *SingBoxBackend) Name() string { return "singbox_url_test" }

func (b *SingBoxBackend) Version() string { return constant.Version }

func (b *SingBoxBackend) Probe(ctx context.Context, backendReq BackendRequest, nodes []domain.NodeIR) (*domain.ProbeResult, error) {
	req := backendReq.Probe
	testURL := URLTestTarget(req)
	target, err := parseURLTestTarget(testURL)
	if err != nil {
		return nil, domain.WrapError(domain.CodeProbeInvalidTarget, "invalid url_test url", err)
	}
	expectedStatus, err := parseExpectedStatus(req.ExpectedStatus)
	if err != nil {
		return nil, domain.WrapError(domain.CodeProbeInvalidTarget, "invalid expected_status", err)
	}
	if backendReq.Payload == nil || len(backendReq.Payload.Body) == 0 {
		return nil, domain.NewError(domain.CodeProbeInvalidTarget, "sing-box probe payload is missing")
	}
	boxCtx, cancel := context.WithCancel(include.Context(ctx))
	defer cancel()
	tlsClientConfig := &tls.Config{
		Time:    ntp.TimeFuncFromContext(boxCtx),
		RootCAs: boxadapter.RootPoolFromContext(boxCtx),
	}
	timeout := timeoutFromRequest(req)
	connectTimeout := connectTimeoutFromRequest(req)
	attempts := attemptsFromRequest(req)
	concurrency := concurrencyFromRequest(req)
	options, err := singBoxOptions(boxCtx, backendReq.Payload, singBoxRuntimeOptions{
		autoDetectInterface: autoDetectInterfaceFromRequest(req),
		connectTimeout:      connectTimeout,
	})
	if err != nil {
		return nil, err
	}
	skipped := rendererSkippedNodeMessages(backendReq.Payload, "sing-box-outbounds", len(nodes))
	instance, err := startSingBox(boxCtx, options)
	if err != nil {
		return nil, err
	}
	defer func() { _ = instance.Close() }()

	results := make([]domain.NodeProbeResult, len(nodes))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, node := range nodes {
		wg.Go(func() {
			defer recoverProbeWorkerPanic(&results[i], req, node, string(domain.CodeProbeCoreAPIFailed))
			if message, ok := skipped[i]; ok {
				if message == "" {
					message = "sing-box outbound was skipped by renderer"
				}
				results[i] = resultForError(req, node, string(domain.CodeProbeNodeUnsupported), errors.New(message), b.now())
				return
			}
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[i] = resultForError(req, node, "probe_context_canceled", ctx.Err(), b.now())
				return
			}
			probeNode := b.probeNode
			if b.probeNodeFn != nil {
				probeNode = b.probeNodeFn
			}
			results[i] = probeNode(ctx, req, node, instance, target, expectedStatus, tlsClientConfig, timeout, connectTimeout, attempts)
		})
	}
	wg.Wait()

	report := ReportForResults(b.Name(), b.Version(), string(req.Method), req.Core, nodes, results)
	for i := range results {
		results[i].Backend = b.Name()
	}
	return &domain.ProbeResult{Results: results, Report: report}, nil
}

func (b *SingBoxBackend) probeNode(ctx context.Context, req domain.ProbeRequest, node domain.NodeIR, instance *box.Box, target urlTestTarget, expectedStatus expectedStatusMatcher, tlsClientConfig *tls.Config, timeout, connectTimeout time.Duration, attempts int) domain.NodeProbeResult {
	if node.Name == "" {
		return resultForError(req, node, string(domain.CodeProbeInvalidTarget), errors.New("node name is required for sing-box outbound lookup"), b.now())
	}
	outbound, ok := instance.Outbound().Outbound(node.Name)
	if !ok {
		return resultForError(req, node, string(domain.CodeProbeInvalidTarget), errors.New("sing-box outbound was not found"), b.now())
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		delay, err := runURLTest(ctx, target, urlTestOptions{
			dialer:          singBoxURLTestDialer{outbound: outbound},
			timeout:         timeout,
			connectTimeout:  connectTimeout,
			expectedStatus:  expectedStatus,
			tlsClientConfig: tlsClientConfig,
			resetStartAfterDial: func(conn net.Conn) bool {
				return N.NeedHandshakeForWrite(conn)
			},
		})
		if err == nil {
			return successResult(req, node, int(delay/time.Millisecond), b.now())
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return resultForError(req, node, errorCodeForURLTest(lastErr), lastErr, b.now())
}

type singBoxRuntimeOptions struct {
	autoDetectInterface bool
	connectTimeout      time.Duration
}

func singBoxOptions(ctx context.Context, payload *Payload, runtimeOpts singBoxRuntimeOptions) (option.Options, error) {
	var doc map[string]jsontext.Value
	if err := json.Unmarshal(payload.Body, &doc); err != nil {
		return option.Options{}, domain.WrapError(domain.CodeProbeInvalidTarget, "decode sing-box probe payload", err)
	}
	logConfig, _ := json.Marshal(map[string]any{"disabled": true})
	doc["log"] = logConfig
	if runtimeOpts.autoDetectInterface {
		routeConfig, _ := json.Marshal(map[string]any{"auto_detect_interface": true})
		doc["route"] = routeConfig
	}
	body, err := json.Marshal(doc)
	if err != nil {
		return option.Options{}, domain.WrapError(domain.CodeProbeInvalidTarget, "encode sing-box probe config", err)
	}
	var options option.Options
	if err := options.UnmarshalJSONContext(ctx, body); err != nil {
		return option.Options{}, domain.WrapError(domain.CodeProbeInvalidTarget, "decode sing-box probe config", err)
	}
	if runtimeOpts.connectTimeout > 0 {
		for i := range options.Outbounds {
			if wrapper, ok := options.Outbounds[i].Options.(option.DialerOptionsWrapper); ok {
				dialerOpts := wrapper.TakeDialerOptions()
				if dialerOpts.ConnectTimeout == 0 {
					dialerOpts.ConnectTimeout = badoption.Duration(runtimeOpts.connectTimeout)
					wrapper.ReplaceDialerOptions(dialerOpts)
				}
			}
		}
		for i := range options.Endpoints {
			if wrapper, ok := options.Endpoints[i].Options.(option.DialerOptionsWrapper); ok {
				dialerOpts := wrapper.TakeDialerOptions()
				if dialerOpts.ConnectTimeout == 0 {
					dialerOpts.ConnectTimeout = badoption.Duration(runtimeOpts.connectTimeout)
					wrapper.ReplaceDialerOptions(dialerOpts)
				}
			}
		}
	}
	return options, nil
}

type SingBoxNTPBackend struct {
	now func() time.Time
}

func (b *SingBoxNTPBackend) Method() domain.ProbeMethod { return domain.ProbeUDPNTP }

func (b *SingBoxNTPBackend) Core() string { return "sing-box" }

func (b *SingBoxNTPBackend) Name() string { return "singbox_udp_ntp" }

func (b *SingBoxNTPBackend) Version() string { return constant.Version }

func (b *SingBoxNTPBackend) Probe(ctx context.Context, backendReq BackendRequest, nodes []domain.NodeIR) (*domain.ProbeResult, error) {
	req := backendReq.Probe
	if backendReq.Payload == nil || len(backendReq.Payload.Body) == 0 {
		return nil, domain.NewError(domain.CodeProbeInvalidTarget, "sing-box probe payload is missing")
	}
	boxCtx, cancel := context.WithCancel(include.Context(ctx))
	defer cancel()
	timeout := timeoutFromRequest(req)
	connectTimeout := connectTimeoutFromRequest(req)
	attempts := attemptsFromRequest(req)
	concurrency := concurrencyFromRequest(req)
	options, err := singBoxOptions(boxCtx, backendReq.Payload, singBoxRuntimeOptions{
		autoDetectInterface: autoDetectInterfaceFromRequest(req),
		connectTimeout:      connectTimeout,
	})
	if err != nil {
		return nil, err
	}
	skipped := rendererSkippedNodeMessages(backendReq.Payload, "sing-box-outbounds", len(nodes))
	instance, err := startSingBox(boxCtx, options)
	if err != nil {
		return nil, err
	}
	defer func() { _ = instance.Close() }()

	results := make([]domain.NodeProbeResult, len(nodes))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, node := range nodes {
		wg.Go(func() {
			defer recoverProbeWorkerPanic(&results[i], req, node, string(domain.CodeProbeUDPNTPFailed))
			if message, ok := skipped[i]; ok {
				if message == "" {
					message = "sing-box outbound was skipped by renderer"
				}
				results[i] = resultForError(req, node, string(domain.CodeProbeNodeUnsupported), errors.New(message), b.now())
				return
			}
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[i] = resultForError(req, node, "probe_context_canceled", ctx.Err(), b.now())
				return
			}
			results[i] = b.probeNode(ctx, req, node, instance, timeout, connectTimeout, attempts)
		})
	}
	wg.Wait()

	report := ReportForResults(b.Name(), b.Version(), string(req.Method), req.Core, nodes, results)
	for i := range results {
		results[i].Backend = b.Name()
	}
	return &domain.ProbeResult{Results: results, Report: report}, nil
}

func (b *SingBoxNTPBackend) probeNode(ctx context.Context, req domain.ProbeRequest, node domain.NodeIR, instance *box.Box, timeout, connectTimeout time.Duration, attempts int) domain.NodeProbeResult {
	if node.Name == "" {
		return resultForError(req, node, string(domain.CodeProbeInvalidTarget), errors.New("node name is required for sing-box outbound lookup"), b.now())
	}
	outbound, ok := instance.Outbound().Outbound(node.Name)
	if !ok {
		return resultForError(req, node, string(domain.CodeProbeInvalidTarget), errors.New("sing-box outbound was not found"), b.now())
	}
	destination := M.ParseSocksaddrHostPort(NTPServerFromRequest(req), 123)
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		reqCtx := ctx
		var cancelReq context.CancelFunc
		if connectTimeout <= 0 {
			reqCtx, cancelReq = context.WithTimeout(ctx, timeout)
		}
		duration, err := b.ntpRoundTripStage(reqCtx, outbound, destination, timeout, connectTimeout)
		if cancelReq != nil {
			cancelReq()
		}
		if err == nil {
			return successResult(req, node, int(duration/time.Millisecond), b.now())
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return resultForError(req, node, errorCodeForUDPNTP(lastErr), lastErr, b.now())
}

func (b *SingBoxNTPBackend) ntpRoundTrip(ctx context.Context, outbound interface {
	ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error)
}, destination M.Socksaddr, connectTimeout time.Duration) (time.Duration, error) {
	return b.ntpRoundTripStage(ctx, outbound, destination, 0, connectTimeout)
}

func (b *SingBoxNTPBackend) ntpRoundTripStage(ctx context.Context, outbound interface {
	ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error)
}, destination M.Socksaddr, timeout, connectTimeout time.Duration) (time.Duration, error) {
	start := b.now()
	listenCtx := ctx
	var cancelListen context.CancelFunc
	if connectTimeout > 0 {
		listenCtx, cancelListen = context.WithTimeout(ctx, connectTimeout)
	}
	conn, err := outbound.ListenPacket(listenCtx, destination)
	if cancelListen != nil {
		cancelListen()
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	ioCtx := ctx
	var cancelIO context.CancelFunc
	if connectTimeout > 0 && timeout > 0 {
		ioCtx, cancelIO = context.WithTimeout(ctx, timeout)
		defer cancelIO()
	}
	if deadline, ok := ioCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	packet := make([]byte, 48)
	packet[0] = 0x1B
	if writer, ok := conn.(interface{ Write([]byte) (int, error) }); ok {
		if _, err := writer.Write(packet); err != nil {
			return 0, err
		}
	} else if _, err := conn.WriteTo(packet, destination); err != nil {
		return 0, err
	}
	buf := make([]byte, 512)
	if _, _, err := conn.ReadFrom(buf); err != nil {
		return 0, err
	}
	return b.now().Sub(start), nil
}

func errorCodeForUDPNTP(err error) string {
	if err == nil {
		return string(domain.CodeProbeUDPNTPFailed)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return string(domain.CodeProbeTimeout)
	}
	if errors.Is(err, context.Canceled) {
		return "probe_context_canceled"
	}
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return string(domain.CodeProbeTimeout)
	}
	return string(domain.CodeProbeUDPNTPFailed)
}

// startSingBox is shared by probe and script HTTP execution.
func startSingBox(ctx context.Context, options option.Options) (*box.Box, error) {
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	if err != nil {
		return nil, domain.WrapError(domain.CodeProbeCoreStartFailed, "create sing-box instance", err)
	}
	if err := instance.Start(); err != nil {
		_ = instance.Close()
		return nil, domain.WrapError(domain.CodeProbeCoreStartFailed, "start sing-box instance", err)
	}
	return instance, nil
}
