//go:build probe_mihomo

package probe

import (
	"context"
	"crypto/tls"
	"maps"
	"net"
	"net/netip"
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
	proxyByNode, skipped, err := alignMihomoProxies(backendReq.Payload, len(nodes), "mihomo probe payload count does not match nodes")
	if err != nil {
		return nil, err
	}

	attempts := attemptsFromRequest(req)
	timeout := timeoutFromRequest(req)
	connectTimeout := connectTimeoutFromRequest(req)
	physicalInterfaceName, interfaceFinder := detectMihomoInterfaceBinding(autoDetectInterfaceFromRequest(req))
	tlsClientConfig, tlsConfigErr := mihomoTLSClientConfig()
	return runProbeBatch(ctx, probeBatchConfig{
		backend:            b,
		req:                req,
		nodes:              nodes,
		skipped:            skipped,
		defaultSkipMessage: "mihomo proxy was skipped by renderer",
		panicErrorCode:     string(domain.CodeProbeCoreAPIFailed),
		now:                b.now,
	}, func(i int, node domain.NodeIR) domain.NodeProbeResult {
		mapping := proxyByNode[i]
		if physicalInterfaceName != "" && shouldBindHostToPhysicalInterface(node.Server, interfaceFinder) {
			mapping = maps.Clone(mapping)
			mapping["interface-name"] = physicalInterfaceName
		}
		return b.probeNode(ctx, req, node, mapping, target, expectedStatus, tlsClientConfig, tlsConfigErr, timeout, connectTimeout, attempts)
	}), nil
}

func (b *MihomoBackend) probeNode(ctx context.Context, req domain.ProbeRequest, node domain.NodeIR, mapping map[string]any, target urlTestTarget, expectedStatus expectedStatusMatcher, tlsClientConfig *tls.Config, tlsConfigErr error, timeout, connectTimeout time.Duration, attempts int) domain.NodeProbeResult {
	proxy, err := mihomoadapter.ParseProxy(mapping)
	if err != nil {
		return resultForError(req, node, string(domain.CodeProbeInvalidTarget), err, b.now())
	}
	if tlsConfigErr != nil {
		return resultForError(req, node, errorCodeForURLTest(tlsConfigErr), tlsConfigErr, b.now())
	}
	var lastErr error
	for range attempts {
		delay, err := runURLTest(ctx, target, urlTestOptions{
			dialer:          mihomoURLTestDialer{proxy: proxy},
			timeout:         timeout,
			connectTimeout:  connectTimeout,
			expectedStatus:  expectedStatus,
			tlsClientConfig: tlsClientConfig,
			now:             b.now,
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

func alignMihomoProxies(payload *Payload, nodeCount int, mismatchMessage string) ([]map[string]any, map[int]string, error) {
	proxies, err := mihomoProxyMaps(payload)
	if err != nil {
		return nil, nil, err
	}
	skipped := rendererSkippedNodeMessages(payload, "mihomo-proxies", nodeCount)
	if len(proxies) != nodeCount-len(skipped) {
		return nil, nil, domain.NewError(domain.CodeProbeInvalidTarget, mismatchMessage)
	}
	proxyByNode := make([]map[string]any, nodeCount)
	proxyIndex := 0
	for nodeIndex := range nodeCount {
		if _, ok := skipped[nodeIndex]; ok {
			continue
		}
		if proxies[proxyIndex] == nil {
			if skipped == nil {
				skipped = map[int]string{}
			}
			skipped[nodeIndex] = "mihomo proxy was skipped by renderer"
		}
		proxyByNode[nodeIndex] = proxies[proxyIndex]
		proxyIndex++
	}
	return proxyByNode, skipped, nil
}

func mihomoTLSClientConfig() (*tls.Config, error) {
	mihomoTLS, err := ca.GetTLSConfig(ca.Option{})
	if err != nil {
		return nil, err
	}
	// Mihomo's TLS fork is not assignable to crypto/tls. An empty
	// ca.Option configures only these two fields.
	return &tls.Config{
		Time:    mihomoTLS.Time,
		RootCAs: mihomoTLS.RootCAs,
	}, nil
}

func detectMihomoInterfaceBinding(enabled bool) (string, control.InterfaceFinder) {
	if !enabled {
		return "", nil
	}
	iface, ok := detectPhysicalInterface()
	if !ok || iface == nil || iface.Name == "" {
		return "", nil
	}
	finder := control.NewDefaultInterfaceFinder()
	_ = finder.Update()
	return iface.Name, finder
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

func shouldBindHostToPhysicalInterface(host string, finder control.InterfaceFinder) bool {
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
	if finder != nil {
		if _, findErr := finder.ByAddr(addr); findErr == nil {
			return false
		}
	}
	return true
}
