package buildinfo

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyVercelAssetsRequiresWebAndCatalog(t *testing.T) {
	t.Parallel()
	root := newVercelAssetFixture(t)
	verify := filepath.Join(root, "scripts", "vercel-assets.sh")

	output, err := runCommand(root, "sh", verify, "verify")
	if err == nil || !strings.Contains(string(output), "static/index.html is missing or empty") {
		t.Fatalf("missing Web UI check: err=%v\n%s", err, output)
	}

	writeTestFile(t, filepath.Join(root, "internal", "entry", "webui", "static", "index.html"), "<!doctype html>\n")
	output, err = runCommand(root, "sh", verify, "verify")
	if err == nil || !strings.Contains(string(output), "catalog.json.gz is missing or empty") {
		t.Fatalf("missing catalog check: err=%v\n%s", err, output)
	}

	writeTestFile(t, filepath.Join(root, "internal", "service", "catalog_builtin", "catalog.json.gz"), "not gzip\n")
	output, err = runCommand(root, "sh", verify, "verify")
	if err == nil || !strings.Contains(string(output), "catalog.json.gz is not valid gzip") {
		t.Fatalf("invalid catalog check: err=%v\n%s", err, output)
	}
}

func TestBuildVercelAssetsGeneratesAndVerifiesBothAssets(t *testing.T) {
	t.Parallel()
	root := newVercelAssetFixture(t)
	makeLog := filepath.Join(root, "make.log")
	catalogFixture := filepath.Join(root, "catalog-fixture.json.gz")
	writeTestGzip(t, catalogFixture, []byte(`{"mihomo":[],"sing-box":[],"shadowrocket":[]}`))

	makeStub := filepath.Join(root, "make-stub.sh")
	writeTestFile(t, makeStub, `#!/bin/sh
set -eu
printf '%s\n' "$*" > "$MAKE_LOG"
mkdir -p internal/entry/webui/static internal/service/catalog_builtin
printf '%s\n' '<!doctype html>' > internal/entry/webui/static/index.html
cp "$CATALOG_FIXTURE" internal/service/catalog_builtin/catalog.json.gz
`)
	if err := os.Chmod(makeStub, 0o700); err != nil {
		t.Fatal(err)
	}

	output, err := runCommandEnv(root, []string{
		"MAKE=" + makeStub,
		"MAKE_LOG=" + makeLog,
		"CATALOG_FIXTURE=" + catalogFixture,
	}, "sh", filepath.Join(root, "scripts", "vercel-assets.sh"), "build")
	if err != nil {
		t.Fatalf("build Vercel assets: %v\n%s", err, output)
	}
	logBody, err := os.ReadFile(makeLog)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(logBody)), "ruleset-catalog build-webui"; got != want {
		t.Fatalf("make targets = %q, want %q", got, want)
	}

	writeTestFile(t, catalogFixture, "not gzip\n")
	output, err = runCommandEnv(root, []string{
		"MAKE=" + makeStub,
		"MAKE_LOG=" + makeLog,
		"CATALOG_FIXTURE=" + catalogFixture,
	}, "sh", filepath.Join(root, "scripts", "vercel-assets.sh"), "build")
	if err == nil || !strings.Contains(string(output), "catalog.json.gz is not valid gzip") {
		t.Fatalf("build must reject invalid generated assets: err=%v\n%s", err, output)
	}
}

func newVercelAssetFixture(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fixture := t.TempDir()
	for _, name := range []string{
		filepath.Join("scripts", "vercel-assets.sh"),
	} {
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(fixture, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, body, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return fixture
}

func writeTestFile(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeTestGzip(t *testing.T, name string, body []byte) {
	t.Helper()
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	compressed := gzip.NewWriter(file)
	if _, err := compressed.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
