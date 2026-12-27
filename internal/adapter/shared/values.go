package shared

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"math"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func StringValue(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case fmt.Stringer:
		return t.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func IntValue(v any) (int, error) {
	switch t := v.(type) {
	case int:
		return t, nil
	case int64:
		return intFromInt64(t)
	case uint64:
		return intFromUint64(t)
	case float64:
		if t > float64(math.MaxInt) || t < float64(math.MinInt) {
			return 0, fmt.Errorf("integer out of range: %v", t)
		}
		return int(t), nil
	case jsontext.Value:
		n, err := strconv.ParseInt(string(t), 10, 64)
		if err != nil {
			return 0, err
		}
		return intFromInt64(n)
	case string:
		if t == "" {
			return 0, nil
		}
		return strconv.Atoi(t)
	default:
		return 0, fmt.Errorf("unsupported number type %T", v)
	}
}

func IntValueZero(v any) int {
	n, err := IntValue(v)
	if err != nil {
		return 0
	}
	return n
}

func Uint8SliceValue(v any) []uint8 {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]uint8, 0, len(items))
	for _, item := range items {
		n, err := IntValue(item)
		if err == nil && n >= 0 && n <= 255 {
			out = append(out, uint8(n))
		}
	}
	return out
}

func intFromInt64(value int64) (int, error) {
	if value > math.MaxInt || value < math.MinInt {
		return 0, fmt.Errorf("integer out of range: %d", value)
	}
	return int(value), nil
}

func intFromUint64(value uint64) (int, error) {
	if value > uint64(math.MaxInt) {
		return 0, fmt.Errorf("integer out of range: %d", value)
	}
	return int(value), nil
}

func Uint16Value(v any) (uint16, error) {
	n, err := IntValue(v)
	if err != nil {
		return 0, err
	}
	if n < 0 || n > 65535 {
		return 0, fmt.Errorf("port out of range: %d", n)
	}
	return uint16(n), nil
}

func Uint64Value(v any) (uint64, error) {
	switch value := v.(type) {
	case uint64:
		return value, nil
	case int:
		if value < 0 {
			return 0, fmt.Errorf("unsigned integer must not be negative")
		}
		return uint64(value), nil
	case int64:
		if value < 0 {
			return 0, fmt.Errorf("unsigned integer must not be negative")
		}
		return uint64(value), nil
	case float64:
		if value < 0 || value > math.MaxUint64 || math.Trunc(value) != value {
			return 0, fmt.Errorf("invalid unsigned integer: %v", value)
		}
		return uint64(value), nil
	case jsontext.Value:
		return strconv.ParseUint(string(value), 10, 64)
	case string:
		if value == "" {
			return 0, nil
		}
		return strconv.ParseUint(value, 10, 64)
	default:
		return 0, fmt.Errorf("unsupported unsigned number type %T", v)
	}
}

func ParseStrictBool(value string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "y", "on":
		return true, true
	case "false", "0", "no", "n", "off":
		return false, true
	default:
		return false, false
	}
}

func SplitCommaList(s string) []string {
	out := make([]string, 0, strings.Count(s, ",")+1)
	for part := range strings.SplitSeq(s, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func IsDefaultTCPTransport(transport *domain.TransportOptions) bool {
	if transport == nil {
		return false
	}
	typeName := strings.TrimSpace(strings.ToLower(transport.Type))
	if typeName != "tcp" && typeName != "raw" {
		return false
	}
	return !TransportHasDetails(transport)
}

func TransportHasDetails(transport *domain.TransportOptions) bool {
	return transport != nil && (transport.HeaderType != "" ||
		transport.Method != "" ||
		transport.Path != "" ||
		transport.Host != "" ||
		len(transport.Hosts) > 0 ||
		len(transport.Headers) > 0 ||
		transport.ServiceName != "" ||
		transport.MaxEarlyData != 0 ||
		transport.EarlyDataHeaderName != "" ||
		transport.V2RayHTTPUpgrade ||
		transport.V2RayHTTPUpgradeFastOpen ||
		transport.XHTTP != nil)
}

func BoolValue(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		parsed, ok := ParseStrictBool(t)
		return ok && parsed
	case int:
		return t != 0
	case float64:
		return t != 0
	default:
		return false
	}
}

func StringSliceValue(v any) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case []string:
		return slices.Clone(t)
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s := StringValue(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if t == "" {
			return nil
		}
		return []string{t}
	default:
		s := StringValue(v)
		if s == "" {
			return nil
		}
		return []string{s}
	}
}

func StringMapValue(v any) map[string]string {
	switch t := v.(type) {
	case nil:
		return nil
	case map[string]string:
		return maps.Clone(t)
	case map[string]any:
		out := make(map[string]string, len(t))
		for key, value := range t {
			out[key] = StringValue(value)
		}
		return out
	case map[any]any:
		out := make(map[string]string, len(t))
		for key, value := range t {
			out[StringValue(key)] = StringValue(value)
		}
		return out
	default:
		return nil
	}
}

func AnyMapValue(v any) map[string]any {
	switch t := v.(type) {
	case nil:
		return nil
	case map[string]any:
		return maps.Clone(t)
	case map[string]string:
		out := make(map[string]any, len(t))
		for key, value := range t {
			out[key] = value
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(t))
		for key, value := range t {
			out[StringValue(key)] = value
		}
		return out
	default:
		return nil
	}
}

func RawNumberOrString(s string) jsontext.Value {
	if _, err := strconv.Atoi(s); err == nil {
		return jsontext.Value(s)
	}
	return jsontext.Value(strconv.Quote(s))
}

func AddRaw(raw map[string]jsontext.Value, key string, value any) {
	if raw == nil {
		return
	}
	b, err := json.Marshal(value)
	if err != nil {
		b = []byte(strconv.Quote(fmt.Sprint(value)))
	}
	raw[key] = b
}

func AddUnknownRaw(raw map[string]jsontext.Value, prefix string, doc map[string]any, known map[string]bool) {
	if raw == nil {
		return
	}
	for key, value := range doc {
		if !known[key] {
			AddRaw(raw, prefix+key, value)
		}
	}
}

func KnownFields(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	AddKnownFields(out, keys...)
	return out
}

func AddKnownFields(fields map[string]bool, keys ...string) map[string]bool {
	if fields == nil {
		fields = map[string]bool{}
	}
	for _, key := range keys {
		fields[key] = true
	}
	return fields
}

func SplitHostPortLoose(hostPart string) (string, string, error) {
	if rest, ok := strings.CutPrefix(hostPart, "["); ok {
		host, after, found := strings.Cut(rest, "]")
		if !found {
			return "", "", fmt.Errorf("invalid ipv6 host")
		}
		port, hasColon := strings.CutPrefix(after, ":")
		if !hasColon || port == "" {
			return "", "", fmt.Errorf("missing port")
		}
		return host, port, nil
	}
	host, port, err := net.SplitHostPort(hostPart)
	if err == nil {
		return strings.Trim(host, "[]"), port, nil
	}
	if host, port, ok := SplitBareIPv6HostPort(hostPart); ok {
		return host, port, nil
	}
	host, port, ok := strings.Cut(hostPart, ":")
	if !ok {
		return "", "", fmt.Errorf("missing port")
	}
	return host, port, nil
}

func SplitBareIPv6HostPort(hostPart string) (string, string, bool) {
	host, port, found := strings.CutLast(hostPart, ":")
	if !found || host == "" || port == "" {
		return "", "", false
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || !addr.Is6() {
		return "", "", false
	}
	return host, port, true
}

func ParseURLHostPort(u *url.URL, defaultPort string) (string, uint16, error) {
	host := u.Hostname()
	portStr := u.Port()
	if host == "" && u.Host != "" {
		host, portStr, _ = strings.Cut(u.Host, ":")
	}
	if portStr == "" {
		portStr = defaultPort
	}
	if host == "" {
		return "", 0, fmt.Errorf("missing host")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port")
	}
	return host, uint16(port), nil
}

func QueryFirst(values url.Values, keys ...string) string {
	for _, key := range keys {
		if value := values.Get(key); value != "" {
			return value
		}
	}
	return ""
}

func DecodeName(fragment, fallback string) string {
	if fragment != "" {
		if decoded, err := url.QueryUnescape(fragment); err == nil && decoded != "" {
			return decoded
		}
		return fragment
	}
	if fallback != "" {
		return fallback
	}
	return "node"
}

func EnsureRaw(node *domain.NodeIR) {
	if node.Raw == nil {
		node.Raw = map[string]jsontext.Value{}
	}
}

func Warning(code, message, node, field, source, target string) domain.Warning {
	return domain.Warning{
		Code:    code,
		Message: message,
		Node:    node,
		Field:   field,
		Source:  source,
		Target:  target,
	}
}
