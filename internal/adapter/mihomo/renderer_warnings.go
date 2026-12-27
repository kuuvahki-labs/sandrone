package mihomo

import (
	"github.com/kuuvahki-labs/sandrone/internal/adapter/shared"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func mihomoStructuredLossWarnings(node domain.NodeIR, target string) []domain.Warning {
	warnings := []domain.Warning{}
	add := func(field, message string) {
		warnings = append(warnings, shared.RenderLossyWarning(node, target, field, message))
	}
	if node.Network != "" {
		add("network", "mihomo network is a transport selector and cannot represent the canonical tcp/udp protocol selector")
	}
	if node.Dialer != nil && node.Dialer.UDPRelay != nil && !mihomoSupportsUDPRelay(node.Type) {
		add("dialer.udp_relay", "mihomo proxy schema for "+string(node.Type)+" does not expose a udp relay field")
	}
	if isHTTPHeaderTransport(node.Transport) && !mihomoSupportsHTTPHeaderTransport(node.Type, node.Transport) {
		add("transport.header_type", "mihomo proxy schema for "+string(node.Type)+" does not support TCP HTTP header obfuscation")
	} else if node.Transport != nil && node.Transport.Type != "" && !mihomoSupportsTransport(node.Type, node.Transport.Type) && !shared.IsDefaultTCPTransport(node.Transport) && !mihomoSupportsHTTPHeaderTransport(node.Type, node.Transport) {
		add("transport.type", "mihomo proxy schema for "+string(node.Type)+" does not support "+node.Transport.Type+" transport")
	}
	if node.TLS != nil {
		if _, lossy := resolveMihomoClientFingerprint(node.Type, node.TLS); lossy {
			add("tls.client_fingerprint", "mihomo does not recognize this uTLS client fingerprint")
		}
		if node.TLS.ECH != nil && node.TLS.ECH.Enabled {
			if node.TLS.ECH.DNS != "" {
				add("tls.ech.dns", "mihomo ECH discovery uses the configured DNS instead of a per-node ECH resolver")
			}
			if node.TLS.ECH.ForceQuery != "" {
				add("tls.ech.force_query", "mihomo ECH options do not expose a force-query mode")
			}
		}
	}
	if node.TLS != nil && node.TLS.Reality != nil {
		if node.TLS.Reality.MLDSA65Verify != "" {
			add("tls.reality.mldsa65_verify", "mihomo Reality options do not expose ML-DSA-65 certificate verification")
		}
		if node.TLS.Reality.SpiderX != "" {
			add("tls.reality.spider_x", "mihomo Reality options do not expose the SpiderX fallback path")
		}
	}
	if node.Transport != nil && node.Transport.XHTTP != nil && node.Transport.XHTTP.DownloadSettings != nil {
		tls := node.Transport.XHTTP.DownloadSettings.TLS
		if tls != nil {
			if _, lossy := resolveMihomoClientFingerprint(domain.NodeTypeVLESS, tls); lossy {
				add("transport.xhttp.download_settings.tls.client_fingerprint", "mihomo does not recognize this uTLS client fingerprint")
			}
			if tls.ECH != nil && tls.ECH.Enabled {
				if tls.ECH.DNS != "" {
					add("transport.xhttp.download_settings.tls.ech.dns", "mihomo ECH discovery uses the configured DNS instead of a per-node ECH resolver")
				}
				if tls.ECH.ForceQuery != "" {
					add("transport.xhttp.download_settings.tls.ech.force_query", "mihomo ECH options do not expose a force-query mode")
				}
			}
			if tls.Reality != nil {
				if tls.Reality.MLDSA65Verify != "" {
					add("transport.xhttp.download_settings.tls.reality.mldsa65_verify", "mihomo Reality options do not expose ML-DSA-65 certificate verification")
				}
				if tls.Reality.SpiderX != "" {
					add("transport.xhttp.download_settings.tls.reality.spider_x", "mihomo Reality options do not expose the SpiderX fallback path")
				}
			}
		}
	}
	switch node.Type {
	case domain.NodeTypeVMess, domain.NodeTypeVLESS, domain.NodeTypeTrojan:
		if node.Multiplex != nil {
			add("multiplex", "mihomo proxy schema has no general multiplex field; only selected grpc options can be emitted")
		}
	case domain.NodeTypeHysteria:
		if node.Hysteria != nil && node.Hysteria.QUIC != nil && !node.Hysteria.QUIC.IsZero() {
			add("hysteria.quic", "mihomo hysteria proxy schema has no stable QUIC tuning fields represented by NodeIR")
		}
	case domain.NodeTypeHysteria2:
		if node.Hysteria != nil {
			if node.Hysteria.BrutalDebug {
				add("hysteria.brutal_debug", "mihomo hysteria2 proxy schema has no brutal_debug field")
			}
			if node.Hysteria.DisableChromeParrot {
				add("hysteria.disable_chrome_parrot", "mihomo hysteria2 proxy schema has no disable_chrome_parrot field")
			}
			if realm := node.Hysteria.Realm; realm != nil && realm.Enabled {
				if realm.IPVersion != 0 {
					add("hysteria.realm.ip_version", "mihomo Realm options do not expose an IP version preference")
				}
				if mapping := realm.PortMapping; mapping != nil && (mapping.Enabled || mapping.Timeout != "" || mapping.Lifetime != "") {
					add("hysteria.realm.port_mapping", "mihomo Realm options do not expose local port mapping")
				}
			}
			quic := node.Hysteria.QUIC
			if quic != nil && (quic.IdleTimeout != "" || quic.KeepAlivePeriod != "" || quic.MaxConcurrentStreams != 0 || quic.InitialPacketSize != 0 || quic.DisablePathMTUDiscovery || len(quic.Unknown) > 0) {
				add("hysteria.quic", "mihomo hysteria2 proxy schema cannot represent all sing-box QUIC tuning fields")
			}
		}
	case domain.NodeTypeTUIC:
		if node.TUIC != nil {
			if node.TUIC.ZeroRTTHandshake {
				add("tuic.zero_rtt_handshake", "mihomo tuic proxy schema has no zero_rtt_handshake field")
			}
			if node.TUIC.Heartbeat != "" {
				add("tuic.heartbeat", "mihomo tuic proxy schema uses heartbeat-interval, which is not emitted from NodeIR heartbeat")
			}
		}
	case domain.NodeTypeSOCKS:
		if node.UDPOverTCP != nil {
			add("udp_over_tcp", "mihomo socks5 proxy schema has no udp-over-tcp field")
		}
	case domain.NodeTypeHTTP:
		if node.Path != "" {
			add("path", "mihomo http proxy schema has no path field")
		}
	case domain.NodeTypeWireGuard:
		if node.WireGuard != nil {
			for _, peer := range node.WireGuard.Peers {
				if peer.PersistentKeepalive != 0 {
					add("wireguard.peers.persistent_keepalive", "mihomo wireguard peer schema has no persistent-keepalive field")
					break
				}
			}
		}
	}
	return warnings
}
