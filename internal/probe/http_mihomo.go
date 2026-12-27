//go:build probe_mihomo

package probe

import (
	"context"
	"maps"

	mihomoadapter "github.com/metacubex/mihomo/adapter"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func init() { nodeHTTPBackends["mihomo"] = requestNodeHTTPMihomo }

func requestNodeHTTPMihomo(ctx context.Context, nodes []domain.NodeIR, opts domain.NodeHTTPOptions, payload Payload) ([]domain.NodeHTTPResult, error) {
	proxyByNode, skipped, err := alignMihomoProxies(&payload, len(nodes), "mihomo HTTP payload count does not match nodes")
	if err != nil {
		return nil, err
	}
	physicalInterfaceName, interfaceFinder := detectMihomoInterfaceBinding(opts.AutoDetectInterface != nil && *opts.AutoDetectInterface)
	tlsConfig, err := mihomoTLSClientConfig()
	if err != nil {
		return nil, domain.WrapError(domain.CodeProbeCoreStartFailed, "initialize Mihomo HTTP TLS", err)
	}
	return executeNodeHTTP(ctx, nodes, opts, skipped, func(_ context.Context, i int, node domain.NodeIR) (nodeHTTPRoute, error) {
		mapping := proxyByNode[i]
		if physicalInterfaceName != "" && shouldBindHostToPhysicalInterface(node.Server, interfaceFinder) {
			mapping = maps.Clone(mapping)
			mapping["interface-name"] = physicalInterfaceName
		}
		proxy, err := mihomoadapter.ParseProxy(mapping)
		if err != nil {
			return nodeHTTPRoute{}, err
		}
		return nodeHTTPRoute{dialer: mihomoURLTestDialer{proxy: proxy}, tlsConfig: tlsConfig, close: proxy.Close}, nil
	})
}
