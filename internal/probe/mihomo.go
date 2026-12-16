//go:build probe_mihomo

package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"maps"
	"net"
	"net/netip"
	"sync"
	"time"

	mihomoadapter "github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/component/ca"
	mihomoconstant "github.com/metacubex/mihomo/constant"
	"github.com/sagernet/sing/common/control"
	"gopkg.in/yaml.v3"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func init() {
	builtinBackendFactories = append(builtinBackendFactories, func(e *Engine) Backend {
		return &MihomoBackend{now: e.now}
	})
}

type MihomoBackend struct {
	now func() time.Time
}

type mihomoURLTestDialer struct {
	proxy mihomoconstant.Proxy
}

func (d mihomoURLTestDialer) DialContext(ctx context.Context, _ string, address string) (net.Conn, error) {
	var metadata mihomoconstant.Metadata
	if err := metadata.SetRemoteAddress(address); err != nil {
		return nil, err
	}
	return d.proxy.DialContext(ctx, &metadata)
}

func (b *MihomoBackend) Method() domain.ProbeMethod { return domain.ProbeURLTest }

func (b *MihomoBackend) Core() string { return "mihomo" }

func (b *MihomoBackend) Name() string { return "mihomo_url_test" }

func (b *MihomoBackend) Version() string { return mihomoconstant.Version }

func (b *MihomoBackend) Probe(ctx context.Context, backendReq BackendRequest, nodes []domain.NodeIR) (*domain.ProbeResult, error) {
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
	proxies, err := mihomoProxyMaps(backendReq.Payload)
	if err != nil {
		return nil, err
	}
	skipped := rendererSkippedNodeMessages(backendReq.Payload, "mihomo-proxies", len(nodes))
	if len(proxies) != len(nodes)-len(skipped) {
		return nil, domain.NewError(domain.CodeProbeInvalidTarget, "mihomo probe payload count does not match nodes")
	}
	proxyByNode := make([]map[string]any, len(nodes))
	proxyIndex := 0
	for nodeIndex := range nodes {
		if _, ok := skipped[nodeIndex]; ok {
			continue
		}
		proxyByNode[nodeIndex] = proxies[proxyIndex]
		proxyIndex++
	}

	attempts := attemptsFromRequest(req)
	timeout := timeoutFromRequest(req)
	connectTimeout := connectTimeoutFromRequest(req)
	concurrency := concurrencyFromRequest(req)
	var physicalInterfaceName string
	if autoDetectInterfaceFromRequest(req) {
		if iface, ok := detectPhysicalInterface(); ok && iface != nil {
			physicalInterfaceName = iface.Name
		}
	}
	results := make([]domain.NodeProbeResult, len(nodes))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, node := range nodes {
		wg.Go(func() {
			defer recoverProbeWorkerPanic(&results[i], req, node, string(domain.CodeProbeCoreAPIFailed))
			if proxyByNode[i] == nil {
				message := skipped[i]
				if message == "" {
					message = "mihomo proxy was skipped by renderer"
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
			mapping := proxyByNode[i]
			if physicalInterfaceName != "" && shouldBindHostToPhysicalInterface(node.Server) {
				mapping = maps.Clone(mapping)
				mapping["interface-name"] = physicalInterfaceName
			}
			results[i] = b.probeNode(ctx, req, node, mapping, target, expectedStatus, timeout, connectTimeout, attempts)
		})
	}
	wg.Wait()

	report := ReportForResults(b.Name(), b.Version(), string(req.Method), req.Core, nodes, results)
	for i := range results {
		results[i].Backend = b.Name()
	}
	return &domain.ProbeResult{Results: results, Report: report}, nil
}

func (b *MihomoBackend) probeNode(ctx context.Context, req domain.ProbeRequest, node domain.NodeIR, mapping map[string]any, target urlTestTarget, expectedStatus expectedStatusMatcher, timeout, connectTimeout time.Duration, attempts int) domain.NodeProbeResult {
	proxy, err := mihomoadapter.ParseProxy(mapping)
	if err != nil {
		return resultForError(req, node, string(domain.CodeProbeInvalidTarget), err, b.now())
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		mihomoTLSClientConfig, err := ca.GetTLSConfig(ca.Option{})
		if err == nil {
			// Mihomo's TLS fork is not assignable to crypto/tls. An empty
			// ca.Option configures only these two fields.
			tlsClientConfig := &tls.Config{
				Time:    mihomoTLSClientConfig.Time,
				RootCAs: mihomoTLSClientConfig.RootCAs,
			}
			var delay time.Duration
			delay, err = runURLTest(ctx, target, urlTestOptions{
				dialer:          mihomoURLTestDialer{proxy: proxy},
				timeout:         timeout,
				connectTimeout:  connectTimeout,
				expectedStatus:  expectedStatus,
				tlsClientConfig: tlsClientConfig,
			})
			if err == nil {
				return successResult(req, node, int(delay/time.Millisecond), b.now())
			}
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return resultForError(req, node, errorCodeForURLTest(lastErr), lastErr, b.now())
}

func mihomoProxyMaps(payload *Payload) ([]map[string]any, error) {
	if payload == nil || len(payload.Body) == 0 {
		return nil, domain.NewError(domain.CodeProbeInvalidTarget, "mihomo probe payload is missing")
	}
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(payload.Body, &doc); err != nil {
		return nil, domain.WrapError(domain.CodeProbeInvalidTarget, "decode mihomo probe payload", err)
	}
	if doc.Proxies == nil {
		return nil, domain.NewError(domain.CodeProbeInvalidTarget, "mihomo probe payload has no proxies")
	}
	return doc.Proxies, nil
}

func shouldBindHostToPhysicalInterface(host string) bool {
	if host == "" {
		return false
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return true
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsUnspecified() {
		return false
	}
	finder := control.NewDefaultInterfaceFinder()
	if err := finder.Update(); err == nil {
		if _, findErr := finder.ByAddr(addr); findErr == nil {
			return false
		}
	}
	return true
}
