//go:build probe_singbox

package cli

import (
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/pkg/sandrone"
)

func TestBatchConvertThroughProxyWithScriptHTTP(t *testing.T) {
	var requests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "exit.invalid:80" {
			http.Error(w, "unexpected proxy request", http.StatusBadRequest)
			return
		}
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		req, err := http.ReadRequest(rw.Reader)
		if err != nil {
			return
		}
		defer req.Body.Close()
		if req.Method != http.MethodGet || req.URL.Path != "/trace" {
			return
		}
		requests.Add(1)
		body := "proxied"
		_, _ = fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
		_ = rw.Flush()
	}))
	defer proxy.Close()
	host, port, err := net.SplitHostPort(strings.TrimPrefix(proxy.URL, "http://"))
	require.NoError(t, err)
	portValue, err := strconv.Atoi(port)
	require.NoError(t, err)
	nodes := []map[string]any{
		{"name": "original", "type": "http", "server": host, "port": portValue},
		{"name": "invalid-vmess", "type": "vmess", "server": "proxy.example", "port": 443, "uuid": "11111111-1111-4111-8111-111111111111", "cipher": "null"},
		{"name": "unsupported-plugin", "type": "ss", "server": "proxy.example", "port": 443, "cipher": "aes-128-gcm", "password": "fixture-password", "plugin": "gost-plugin"},
		{"name": "invalid-core-key", "type": "ss", "server": "proxy.example", "port": 443, "cipher": "2022-blake3-aes-128-gcm", "password": "not-a-base64-key"},
	}
	nodeBody, err := json.Marshal(nodes)
	require.NoError(t, err)
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(nodeBody) }))
	defer source.Close()
	const script = `function main(input, api) {
		api.http.request(input.nodes, {url: input.args.url}).forEach(function (result) {
			input.nodes[result.index].meta = {http: result.error ? "failed" : result.status_code + ":" + result.body};
		});
		return input;
	}`
	processors, err := json.Marshal([]map[string]any{
		{"type": "dedup", "stage": "nodes", "params": []map[string]any{{"key": "strategy", "value": "connection", "enabled": true}}},
		{"type": "script", "stage": "nodes", "params": []map[string]any{
			{"key": "timeout_ms", "value": 10000, "enabled": true},
			{"key": "args", "value": []map[string]any{{"key": "url", "value": "http://exit.invalid/trace", "enabled": true}}, "enabled": true},
			{"key": "source", "value": map[string]any{"type": "inline", "content": script}, "enabled": true},
		}},
	})
	require.NoError(t, err)
	dir := t.TempDir()
	processorsPath, outputPath, reportPath := filepath.Join(dir, "pipeline.json"), filepath.Join(dir, "nodes.json"), filepath.Join(dir, "report.json")
	require.NoError(t, os.WriteFile(processorsPath, processors, 0o600))
	code, stdout, stderr := runCLI(t, []string{
		"--data-dir", filepath.Join(dir, "data"), "convert", "--input-urls", "-", "--from", "json-nodes",
		"--processors", processorsPath, "--to", "json-nodes", "--output", outputPath, "--report-output", reportPath,
	}, source.URL+"\n"+source.URL+"\n")
	require.Equal(t, 0, code, stderr)
	require.Empty(t, stdout)
	body, err := os.ReadFile(outputPath)
	require.NoError(t, err)
	var result []sandrone.NodeIR
	require.NoError(t, json.Unmarshal(body, &result))
	require.Len(t, result, 3, "a failed HTTP request must not remove a node")
	require.Equal(t, "original", result[0].Name)
	require.Equal(t, "200:proxied", result[0].Meta["http"])
	require.Equal(t, "unsupported-plugin", result[1].Name)
	require.Equal(t, "failed", result[1].Meta["http"])
	require.Equal(t, "invalid-core-key", result[2].Name)
	require.Equal(t, "failed", result[2].Meta["http"])
	require.EqualValues(t, 1, requests.Load(), "cross-source deduplication must precede the single GET")
	body, err = os.ReadFile(reportPath)
	require.NoError(t, err)
	var report sandrone.Report
	require.NoError(t, json.Unmarshal(body, &report))
	require.Len(t, report.SourceResults, 2)
	require.Equal(t, 4, report.SourceResults[0].NodeCount)
	require.Equal(t, 4, report.SourceResults[1].NodeCount)
	var dropped int
	for _, warning := range report.Warnings {
		if warning.Code == "node_validation_dropped" && warning.Field == "cipher" {
			dropped++
		}
	}
	require.Equal(t, 2, dropped, "invalid VMess nodes must be removed before starting the HTTP core")
}
