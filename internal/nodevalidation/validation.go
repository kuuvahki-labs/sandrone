// Package nodevalidation validates normalized NodeIR semantics at service boundaries.
package nodevalidation

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"uuid"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

type Stage string

const (
	realityMLDSA65VerifyKeySize = 1952

	StageNormalized Stage = "normalized"
	StageProcessed  Stage = "processed"
	StageRender     Stage = "render"
	StageProbe      Stage = "probe"
)

type Result struct {
	Nodes  []domain.NodeIR
	Issues []domain.ValidationIssue
	Counts domain.ValidationCounts
}

func Validate(nodes []domain.NodeIR, stage Stage, target string) Result {
	result := Result{
		Nodes:  make([]domain.NodeIR, 0, len(nodes)),
		Counts: domain.ValidationCounts{Input: len(nodes)},
	}
	for index, node := range nodes {
		issues := validateNode(node, index, stage, target)
		if len(issues) == 0 {
			result.Nodes = append(result.Nodes, node)
			result.Counts.Valid++
			continue
		}
		result.Counts.Invalid++
		for _, issue := range issues {
			if issue.Severity == "warning" {
				result.Counts.Warnings++
			} else {
				result.Counts.Errors++
			}
		}
		result.Issues = append(result.Issues, issues...)
	}
	return result
}

func validateNode(node domain.NodeIR, index int, stage Stage, target string) []domain.ValidationIssue {
	issues := make([]domain.ValidationIssue, 0, 4)
	add := func(code, field, message string) {
		nodeIndex := index
		issues = append(issues, domain.ValidationIssue{
			Severity:  "error",
			Stage:     string(stage),
			Code:      code,
			Message:   message,
			NodeIndex: &nodeIndex,
			RuntimeID: strings.ToValidUTF8(domain.NodeRuntimeID(node), "\uFFFD"),
			NodeName:  strings.ToValidUTF8(node.Name, "\uFFFD"),
			NodeType:  domain.NodeType(strings.ToValidUTF8(string(node.Type), "\uFFFD")),
			Field:     field,
			Target:    target,
		})
	}
	// Percent escapes and Base64 can decode arbitrary bytes from valid inputs.
	// Check the complete serialization boundary instead of enumerating strings.
	// Never repair credentials or expose encoding errors that may contain them.
	if _, err := json.Marshal(node); err != nil {
		add("node_validation_invalid", "encoding", "node fields must be representable as valid UTF-8 JSON")
		return issues
	}
	required := func(field, value string) {
		if strings.TrimSpace(value) == "" {
			add("node_validation_required", field, field+" is required")
		}
	}

	required("name", node.Name)
	endpointOnlyProbe := stage == StageProbe && node.Type == ""
	if !endpointOnlyProbe && !knownNodeType(node.Type) {
		add("node_validation_invalid", "type", "node type is not supported")
	}
	hysteria2RealmOnly := node.Type == domain.NodeTypeHysteria2 && hysteria2RealmEnabled(node.Hysteria) && node.Server == "" && node.Port == 0
	outerEndpointOptional := node.Type == domain.NodeTypeWireGuard && node.WireGuard != nil && len(node.WireGuard.Peers) > 0 || hysteria2RealmOnly
	if !outerEndpointOptional && !validServer(node.Server) {
		add("node_validation_invalid", "server", "server must be a host or IP address without a scheme or path")
	}
	portRangeConfigured := node.Type == domain.NodeTypeMieru && node.Mieru != nil && strings.TrimSpace(node.Mieru.PortRange) != "" ||
		node.Type == domain.NodeTypeHysteria2 && node.Hysteria != nil && len(node.Hysteria.ServerPorts) > 0
	if !outerEndpointOptional && !portRangeConfigured && node.Port == 0 {
		add("node_validation_invalid", "port", "port must be between 1 and 65535")
	}
	if node.Network != "" && node.Network != "tcp" && node.Network != "udp" {
		add("node_validation_invalid", "network", "network must be tcp or udp")
	}

	switch node.Type {
	case domain.NodeTypeShadowsocks:
		required("cipher", node.Cipher)
		required("password", node.Password)
	case domain.NodeTypeShadowsocksR:
		required("cipher", node.Cipher)
		required("password", node.Password)
		if node.ShadowsocksR == nil {
			add("node_validation_required", "shadowsocksr", "shadowsocksr options are required")
		}
	case domain.NodeTypeVMess, domain.NodeTypeVLESS:
		if !validUUID(node.UUID) {
			add("node_validation_invalid", "uuid", "uuid must be a valid UUID")
		}
		if node.Type == domain.NodeTypeVLESS {
			validateVLESS(node, add)
		} else {
			switch node.Cipher {
			case "", "auto", "none", "zero", "aes-128-cfb", "aes-128-gcm", "chacha20-poly1305":
			default:
				add("node_validation_invalid", "cipher", "VMess cipher must be auto, none, zero, aes-128-cfb, aes-128-gcm or chacha20-poly1305")
			}
		}
	case domain.NodeTypeTrojan:
		required("password", node.Password)
	case domain.NodeTypeHysteria, domain.NodeTypeHysteria2:
		if node.TLS == nil || !node.TLS.Enabled {
			add("node_validation_required", "tls", "TLS must be enabled")
		}
		if node.Type == domain.NodeTypeHysteria2 {
			validateHysteria2(node, add)
		}
	case domain.NodeTypeTUIC:
		validateTUIC(node, add)
		if node.TLS == nil || !node.TLS.Enabled {
			add("node_validation_required", "tls", "TLS must be enabled")
		}
	case domain.NodeTypeMieru:
		required("username", node.Username)
		required("password", node.Password)
		if node.Mieru == nil {
			add("node_validation_required", "mieru", "mieru options are required")
		}
	case domain.NodeTypeSOCKS, domain.NodeTypeHTTP:
		if node.Password != "" && node.Username == "" {
			add("node_validation_conflict", "username", "username is required when password is set")
		}
	case domain.NodeTypeWireGuard:
		if node.WireGuard == nil {
			add("node_validation_required", "wireguard", "wireguard options are required")
		} else {
			validateWireGuard(node.WireGuard, add)
		}
	case domain.NodeTypeSnell:
		required("password", node.Password)
		switch {
		case node.Snell == nil:
			add("node_validation_required", "snell", "snell options are required")
		case node.Snell.Version < 1 || node.Snell.Version > 5:
			add("node_validation_invalid", "snell.version", "snell version must be between 1 and 5")
		default:
			validateSnell(node.Snell, add)
		}
	case domain.NodeTypeAnyTLS:
		required("password", node.Password)
		if node.TLS == nil || !node.TLS.Enabled {
			add("node_validation_required", "tls", "TLS must be enabled")
		}
		if node.AnyTLS == nil {
			add("node_validation_required", "anytls", "anytls options are required")
		} else {
			validateAnyTLSDuration(node.AnyTLS.IdleSessionCheckInterval, "anytls.idle_session_check_interval", add)
			validateAnyTLSDuration(node.AnyTLS.IdleSessionTimeout, "anytls.idle_session_timeout", add)
			if node.AnyTLS.MinIdleSession < 0 {
				add("node_validation_invalid", "anytls.min_idle_session", "minimum idle sessions must not be negative")
			}
		}
	}
	validateTLS(node.TLS, "tls", add)
	validateTransport(node.Transport, add)
	return issues
}

func hysteria2RealmEnabled(options *domain.HysteriaOptions) bool {
	return options != nil && options.Realm != nil && options.Realm.Enabled
}

func validateHysteria2(node domain.NodeIR, add func(string, string, string)) {
	options := node.Hysteria
	if options == nil {
		return
	}
	if options.Obfs != "" && strings.TrimSpace(options.ObfsPassword) == "" {
		add("node_validation_required", "hysteria.obfs_password", "obfuscation password is required when obfuscation is enabled")
	}
	if options.Obfs == "" && options.ObfsPassword != "" {
		add("node_validation_conflict", "hysteria.obfs_password", "obfuscation password requires an obfuscation type")
	}
	switch options.Obfs {
	case "", "salamander", "gecko":
	default:
		add("node_validation_invalid", "hysteria.obfs", "Hysteria2 obfuscation must be salamander or gecko")
	}
	if options.Obfs == "gecko" {
		minimum := options.GeckoMinPacketSize
		if minimum == 0 {
			minimum = 512
		}
		maximum := options.GeckoMaxPacketSize
		if maximum == 0 {
			maximum = 1200
		}
		if minimum <= 0 || minimum > maximum || maximum > 2048 {
			add("node_validation_invalid", "hysteria.gecko_packet_size", "Gecko packet size must satisfy 0 < min <= max <= 2048")
		}
	} else if options.GeckoMinPacketSize != 0 || options.GeckoMaxPacketSize != 0 {
		add("node_validation_conflict", "hysteria.gecko_packet_size", "Gecko packet sizes require gecko obfuscation")
	}
	switch options.BBRProfile {
	case "", "standard", "conservative", "aggressive":
	default:
		add("node_validation_invalid", "hysteria.bbr_profile", "BBR profile must be standard, conservative, or aggressive")
	}
	validateOptionalPositiveDuration(options.HopInterval, "hysteria.hop_interval", add)
	validateOptionalPositiveDuration(options.HopIntervalMax, "hysteria.hop_interval_max", add)
	if options.HopInterval == "" && options.HopIntervalMax != "" {
		add("node_validation_conflict", "hysteria.hop_interval_max", "maximum hop interval requires a minimum hop interval")
	}
	if options.HopInterval != "" && options.HopIntervalMax != "" {
		minimum, minimumErr := time.ParseDuration(options.HopInterval)
		maximum, maximumErr := time.ParseDuration(options.HopIntervalMax)
		if minimumErr == nil && maximumErr == nil && maximum < minimum {
			add("node_validation_invalid", "hysteria.hop_interval_max", "maximum hop interval must not be smaller than the minimum")
		}
	}
	if len(options.ServerPorts) > 0 && options.HopInterval != "" {
		minimum, err := time.ParseDuration(options.HopInterval)
		if err == nil && minimum < 5*time.Second {
			add("node_validation_invalid", "hysteria.hop_interval", "port hopping interval must be at least 5 seconds")
		}
	}
	for _, value := range options.ServerPorts {
		if !validHysteria2PortRange(value) {
			add("node_validation_invalid", "hysteria.server_ports", "server ports must contain ports or ascending port ranges")
			break
		}
	}
	if options.HandshakeTimeout != "" {
		validatePositiveWholeSeconds(options.HandshakeTimeout, "hysteria.handshake_timeout", add)
	}
	if options.CWND < 0 {
		add("node_validation_invalid", "hysteria.cwnd", "congestion window must be positive")
	}
	if options.UDPMTU < 0 {
		add("node_validation_invalid", "hysteria.udp_mtu", "UDP MTU must be positive")
	}
	validateHysteria2QUIC(options.QUIC, add)
	validateHysteria2Identity(options.TLSIdentity, "hysteria.tls_identity", add)
	validateHysteria2Realm(node, options.Realm, add)
}

func validateHysteria2Realm(node domain.NodeIR, realm *domain.HysteriaRealmOptions, add func(string, string, string)) {
	if realm == nil || !realm.Enabled {
		return
	}
	if strings.TrimSpace(realm.ServerURL) == "" {
		add("node_validation_required", "hysteria.realm.server_url", "Realm server URL is required")
	} else if parsed, err := url.Parse(realm.ServerURL); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		add("node_validation_invalid", "hysteria.realm.server_url", "Realm server URL must be an HTTP or HTTPS URL with a host")
	}
	if strings.TrimSpace(realm.RealmID) == "" {
		add("node_validation_required", "hysteria.realm.realm_id", "Realm ID is required")
	}
	if len(realm.STUNServers) == 0 {
		add("node_validation_required", "hysteria.realm.stun_servers", "at least one Realm STUN server is required")
	} else {
		for _, server := range realm.STUNServers {
			if strings.TrimSpace(server) == "" {
				add("node_validation_invalid", "hysteria.realm.stun_servers", "Realm STUN servers must not contain empty entries")
				break
			}
		}
	}
	if len(node.Hysteria.ServerPorts) > 0 {
		add("node_validation_conflict", "hysteria.server_ports", "Realm and port hopping are mutually exclusive")
	}
	switch realm.IPVersion {
	case 0, 4, 6:
	default:
		add("node_validation_invalid", "hysteria.realm.ip_version", "Realm IP version must be 4 or 6")
	}
	if mapping := realm.PortMapping; mapping != nil && mapping.Enabled {
		if realm.IPVersion == 6 {
			add("node_validation_conflict", "hysteria.realm.port_mapping", "Realm port mapping requires IPv4")
		}
		validateOptionalPositiveDuration(mapping.Timeout, "hysteria.realm.port_mapping.timeout", add)
		validateOptionalPositiveDuration(mapping.Lifetime, "hysteria.realm.port_mapping.lifetime", add)
	}
	validateHysteria2Identity(realm.TLSIdentity, "hysteria.realm.tls_identity", add)
	validateTLS(realm.TLS, "hysteria.realm.tls", add)
}

func validateHysteria2QUIC(options *domain.HysteriaQUICOptions, add func(string, string, string)) {
	if options == nil {
		return
	}
	validateOptionalPositiveDuration(options.IdleTimeout, "hysteria.quic.idle_timeout", add)
	validateOptionalPositiveDuration(options.KeepAlivePeriod, "hysteria.quic.keep_alive_period", add)
	if options.MaxConcurrentStreams < 0 {
		add("node_validation_invalid", "hysteria.quic.max_concurrent_streams", "maximum concurrent streams must not be negative")
	}
	if options.InitialPacketSize < 0 || options.InitialPacketSize > 65535 {
		add("node_validation_invalid", "hysteria.quic.initial_packet_size", "initial packet size must be between 0 and 65535")
	}
}

func validateHysteria2Identity(identity *domain.Hysteria2TLSIdentity, prefix string, add func(string, string, string)) {
	if identity == nil {
		return
	}
	if (identity.Certificate == "") != (identity.PrivateKey == "") {
		add("node_validation_conflict", prefix+".certificate", "TLS client certificate and private key must be configured together")
	}
	if identity.CertificateName != "" && !validServer(identity.CertificateName) {
		add("node_validation_invalid", prefix+".certificate_name", "certificate verification name must be a host or IP address")
	}
	if identity.MihomoFingerprint != "" {
		fingerprint := strings.ReplaceAll(strings.TrimSpace(identity.MihomoFingerprint), ":", "")
		decoded, err := hex.DecodeString(fingerprint)
		if err != nil || len(decoded) != 32 {
			add("node_validation_invalid", prefix+".mihomo_fingerprint", "Mihomo certificate fingerprint must be a SHA-256 hex digest")
		}
	}
	for _, pin := range identity.CertificatePublicKeySHA256 {
		decoded, err := base64.StdEncoding.DecodeString(pin)
		if err != nil || len(decoded) != 32 {
			add("node_validation_invalid", prefix+".certificate_public_key_sha256", "sing-box public-key pins must be base64-encoded SHA-256 digests")
			break
		}
	}
}

func validatePositiveWholeSeconds(value, field string, add func(string, string, string)) {
	if strings.TrimSpace(value) == "" {
		return
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 || duration%time.Second != 0 {
		add("node_validation_invalid", field, "duration must be a positive whole number of seconds")
	}
}

func validateOptionalPositiveDuration(value, field string, add func(string, string, string)) {
	if strings.TrimSpace(value) == "" {
		return
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		add("node_validation_invalid", field, "duration must be positive")
	}
}

func validHysteria2PortRange(value string) bool {
	parts := strings.FieldsFunc(strings.TrimSpace(value), func(r rune) bool { return r == '-' || r == ':' })
	if len(parts) < 1 || len(parts) > 2 {
		return false
	}
	ports := make([]uint64, len(parts))
	for index, part := range parts {
		port, err := strconv.ParseUint(strings.TrimSpace(part), 10, 16)
		if err != nil || port == 0 {
			return false
		}
		ports[index] = port
	}
	return len(ports) == 1 || ports[0] <= ports[1]
}

func validateVLESS(node domain.NodeIR, add func(string, string, string)) {
	switch node.Flow {
	case "", domain.VLESSFlowVision:
	default:
		add("node_validation_invalid", "flow", "VLESS flow is not supported")
	}
}

func validateTLS(options *domain.TLSOptions, prefix string, add func(string, string, string)) {
	if options == nil {
		return
	}
	if !validTLSClientFingerprint(options.ClientFingerprint) {
		add("node_validation_invalid", prefix+".client_fingerprint", "TLS client fingerprint is not supported")
	}
	if (options.Certificate == "") != (options.PrivateKey == "") {
		add("node_validation_conflict", prefix+".certificate", "TLS certificate and private key must be configured together")
	}
	if reality := options.Reality; reality != nil {
		field := prefix + ".reality.public_key"
		if strings.TrimSpace(reality.PublicKey) == "" {
			add("node_validation_required", field, "Reality public key is required")
		} else if publicKey, err := base64.RawURLEncoding.DecodeString(reality.PublicKey); err != nil || len(publicKey) != 32 {
			add("node_validation_invalid", field, "Reality public key must be a 32-byte URL-safe base64 value without padding")
		}
		if reality.MLDSA65Verify != "" {
			field = prefix + ".reality.mldsa65_verify"
			if verifyKey, err := base64.RawURLEncoding.DecodeString(reality.MLDSA65Verify); err != nil || len(verifyKey) != realityMLDSA65VerifyKeySize {
				add("node_validation_invalid", field, "Reality ML-DSA-65 verify key must be a 1952-byte URL-safe base64 value without padding")
			}
		}
		if reality.SpiderX != "" && !strings.HasPrefix(reality.SpiderX, "/") {
			add("node_validation_invalid", prefix+".reality.spider_x", "Reality SpiderX path must start with /")
		}
	}
	if options.ECH != nil {
		switch options.ECH.ForceQuery {
		case "", "none", "half", "full":
		default:
			add("node_validation_invalid", prefix+".ech.force_query", "ECH force query must be none, half, or full")
		}
	}
}

func validTLSClientFingerprint(value string) bool {
	if value == "" {
		return true
	}
	for _, r := range value {
		if !isTLSClientFingerprintRune(r) {
			return false
		}
	}
	return true
}

func isTLSClientFingerprintRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.'
}

func validateTransport(transport *domain.TransportOptions, add func(string, string, string)) {
	if transport == nil || transport.Type != "xhttp" || transport.XHTTP == nil {
		return
	}
	validateXHTTPReuse(transport.XHTTP.ReuseSettings, "transport.xhttp.reuse_settings", add)
	download := transport.XHTTP.DownloadSettings
	if download == nil {
		return
	}
	if download.Server != nil && !validServer(*download.Server) {
		add("node_validation_invalid", "transport.xhttp.download_settings.server", "download server must be a host or IP address")
	}
	if download.Port != nil && *download.Port == 0 {
		add("node_validation_invalid", "transport.xhttp.download_settings.port", "download port must be between 1 and 65535")
	}
	validateTLS(download.TLS, "transport.xhttp.download_settings.tls", add)
	validateXHTTPReuse(download.ReuseSettings, "transport.xhttp.download_settings.reuse_settings", add)
}

func validateXHTTPReuse(options *domain.XHTTPReuseSettings, prefix string, add func(string, string, string)) {
	if options == nil {
		return
	}
	values := []struct {
		field string
		value string
	}{
		{"max_concurrency", options.MaxConcurrency},
		{"max_connections", options.MaxConnections},
		{"c_max_reuse_times", options.CMaxReuseTimes},
		{"h_max_request_times", options.HMaxRequestTimes},
		{"h_max_reusable_secs", options.HMaxReusableSecs},
	}
	for _, item := range values {
		if item.value != "" && !validNonNegativeRange(item.value) {
			add("node_validation_invalid", prefix+"."+item.field, "xHTTP reuse value must be a non-negative integer or ascending range")
		}
	}
	if options.HKeepAlivePeriod < 0 {
		add("node_validation_invalid", prefix+".h_keep_alive_period", "xHTTP keep-alive period must not be negative")
	}
}

func validNonNegativeRange(value string) bool {
	parts := strings.Split(strings.TrimSpace(value), "-")
	if len(parts) < 1 || len(parts) > 2 {
		return false
	}
	numbers := make([]int64, len(parts))
	for index, part := range parts {
		number, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || number < 0 {
			return false
		}
		numbers[index] = number
	}
	return len(numbers) == 1 || numbers[0] <= numbers[1]
}

func validateSnell(options *domain.SnellOptions, add func(string, string, string)) {
	if options.Reuse != nil {
		switch options.Version {
		case 1, 3:
			add("node_validation_invalid", "snell.reuse", "this Snell version does not support reuse")
		case 2:
			if !*options.Reuse {
				add("node_validation_invalid", "snell.reuse", "Snell v2 always enables reuse")
			}
		}
	}
	if options.ShadowTLS == nil {
		return
	}
	if options.Obfs != "" || options.ObfsHost != "" {
		add("node_validation_conflict", "snell.obfs", "ordinary obfs and ShadowTLS cannot be configured together")
	}
	shadow := options.ShadowTLS
	if strings.TrimSpace(shadow.Password) == "" {
		add("node_validation_required", "snell.shadow_tls.password", "ShadowTLS password is required")
	}
	if strings.TrimSpace(shadow.Host) == "" {
		add("node_validation_required", "snell.shadow_tls.host", "ShadowTLS host is required")
	}
	if shadow.Version < 0 || shadow.Version > 3 {
		add("node_validation_invalid", "snell.shadow_tls.version", "ShadowTLS version must be between 1 and 3, or 0 for the default")
	}
	if (shadow.Certificate == "") != (shadow.PrivateKey == "") {
		add("node_validation_conflict", "snell.shadow_tls.certificate", "ShadowTLS certificate and private key must be configured together")
	}
}

func knownNodeType(nodeType domain.NodeType) bool {
	switch nodeType {
	case domain.NodeTypeShadowsocks, domain.NodeTypeShadowsocksR, domain.NodeTypeVMess,
		domain.NodeTypeVLESS, domain.NodeTypeTrojan, domain.NodeTypeHysteria,
		domain.NodeTypeHysteria2, domain.NodeTypeTUIC, domain.NodeTypeMieru,
		domain.NodeTypeSOCKS, domain.NodeTypeHTTP, domain.NodeTypeWireGuard,
		domain.NodeTypeSnell, domain.NodeTypeAnyTLS:
		return true
	default:
		return false
	}
}

func validateAnyTLSDuration(value string, field string, add func(string, string, string)) {
	if strings.TrimSpace(value) == "" {
		return
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 || duration%time.Second != 0 {
		add("node_validation_invalid", field, "duration must be a positive whole number of seconds")
	}
}

func validServer(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, "://") || strings.ContainsAny(value, "/?#") {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		return net.ParseIP(strings.TrimSuffix(strings.TrimPrefix(value, "["), "]")) != nil
	}
	if strings.Contains(value, ":") {
		return net.ParseIP(value) != nil
	}
	return true
}

func validateTUIC(node domain.NodeIR, add func(string, string, string)) {
	hasToken := strings.TrimSpace(node.Token) != ""
	hasUUID := strings.TrimSpace(node.UUID) != ""
	hasPassword := strings.TrimSpace(node.Password) != ""
	if hasToken == (hasUUID || hasPassword) {
		add("node_validation_conflict", "tuic.credentials", "TUIC requires exactly one credential mode")
	}
	if hasUUID != hasPassword {
		add("node_validation_conflict", "tuic.credentials", "TUIC UUID and password must be provided together")
	}
	if hasUUID && !validUUID(node.UUID) {
		add("node_validation_invalid", "uuid", "uuid must be a valid UUID")
	}
}

func validUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}

func validateWireGuard(options *domain.WireGuardOptions, add func(string, string, string)) {
	if strings.TrimSpace(options.PrivateKey) == "" {
		add("node_validation_required", "wireguard.private_key", "wireguard private key is required")
	}
	if len(options.Address) == 0 && strings.TrimSpace(options.IP) == "" && strings.TrimSpace(options.IPv6) == "" {
		add("node_validation_required", "wireguard.address", "at least one wireguard address is required")
	}
	for _, address := range options.Address {
		if _, _, err := net.ParseCIDR(address); err != nil {
			add("node_validation_invalid", "wireguard.address", "wireguard address must use CIDR notation")
			break
		}
	}
	for _, peer := range options.Peers {
		if strings.TrimSpace(peer.PublicKey) == "" {
			add("node_validation_required", "wireguard.peers.public_key", "wireguard peer public key is required")
		}
		if len(peer.AllowedIPs) == 0 {
			add("node_validation_required", "wireguard.peers.allowed_ips", "wireguard peer allowed IPs are required")
		}
		for _, prefix := range peer.AllowedIPs {
			if _, _, err := net.ParseCIDR(prefix); err != nil {
				add("node_validation_invalid", "wireguard.peers.allowed_ips", "wireguard peer allowed IPs must use CIDR notation")
				break
			}
		}
	}
}
