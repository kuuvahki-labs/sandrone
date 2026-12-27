package singbox

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/kuuvahki-labs/sandrone/internal/adapter/shared"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

var singBoxPluginOptionReplacer = strings.NewReplacer(`\`, `\\`, `;`, `\;`, `=`, `\=`)

func renderSingBoxSSPlugin(plugin string, options map[string]any) (string, string, error) {
	if plugin == "" {
		return "", pluginOptionsRaw(options), nil
	}
	if shared.IsSimpleObfsPlugin(plugin) {
		return "obfs-local", simpleObfsPluginOptionsRaw(options), nil
	}
	if strings.EqualFold(strings.TrimSpace(plugin), "v2ray-plugin") {
		normalized, err := singBoxV2RayPluginOptionsRaw(options)
		return "v2ray-plugin", normalized, err
	}
	// The embedded SIP003 registry only provides these two plugins. Passing
	// other names through would fail initialization of the entire core.
	return "", "", domain.NewError(domain.CodeRenderFailed, "sing-box Shadowsocks supports only obfs-local and v2ray-plugin")
}

func singBoxV2RayPluginOptionsRaw(options map[string]any) (string, error) {
	if len(options) == 0 {
		return "", nil
	}
	if raw, ok := options["raw"]; ok {
		return fmt.Sprint(raw), nil
	}

	normalized := make(map[string]any, len(options))
	maps.Copy(normalized, options)
	if value, ok := normalized["skip-cert-verify"]; ok {
		enabled, valid := pluginBoolValue(value)
		if !valid {
			return "", domain.NewError(domain.CodeRenderFailed, "sing-box v2ray-plugin skip-cert-verify must be boolean")
		}
		delete(normalized, "skip-cert-verify")
		if enabled {
			return "", domain.NewError(domain.CodeRenderFailed, "sing-box v2ray-plugin cannot express skip-cert-verify")
		}
	}
	if value, ok := normalized["mux"]; ok {
		if enabled, valid := pluginBoolValue(value); valid {
			if enabled {
				normalized["mux"] = 1
			} else {
				normalized["mux"] = 0
			}
		}
	}
	if value, ok := normalized["tls"]; ok {
		if enabled, valid := pluginBoolValue(value); valid && !enabled {
			delete(normalized, "tls")
		}
	}
	return pluginOptionsRaw(normalized), nil
}

func pluginBoolValue(value any) (bool, bool) {
	return shared.ParseStrictBool(fmt.Sprint(value))
}

func simpleObfsPluginOptionsRaw(options map[string]any) string {
	if len(options) == 0 {
		return ""
	}
	if raw, ok := options["raw"]; ok {
		parsed := parsePluginOptionsRaw(fmt.Sprint(raw))
		if len(parsed) == 0 {
			return fmt.Sprint(raw)
		}
		return simpleObfsPluginOptionsRaw(parsed)
	}
	mapped := map[string]any{}
	if mode, ok := shared.FirstNonEmptyOption(options, "obfs", "mode"); ok {
		mapped["obfs"] = mode
	}
	if host, ok := shared.FirstNonEmptyOption(options, "obfs-host", "host"); ok {
		mapped["obfs-host"] = host
	}
	return pluginOptionsRaw(mapped)
}

func parsePluginOptionsRaw(raw string) map[string]any {
	out := map[string]any{}
	for part := range strings.SplitSeq(raw, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key != "" && value != "" {
			out[key] = value
		}
	}
	return out
}

func pluginOptionsRaw(options map[string]any) string {
	if len(options) == 0 {
		return ""
	}
	if raw, ok := options["raw"]; ok {
		return fmt.Sprint(raw)
	}
	keys := slices.Sorted(maps.Keys(options))
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, escapePluginOption(key)+"="+escapePluginOption(fmt.Sprint(options[key])))
	}
	return strings.Join(parts, ";")
}

func escapePluginOption(value string) string {
	return singBoxPluginOptionReplacer.Replace(value)
}
