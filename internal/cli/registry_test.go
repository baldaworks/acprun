package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/baldaworks/acprun/internal/registry"
)

func TestNamedRegistries(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("ACPRUN_CONFIG", filepath.Join(t.TempDir(), "registries.json"))
	t.Setenv("ACP_CACHE_DIR", cache)
	t.Setenv("ACP_REGISTRY_URL", "")
	catalog := func(pkg string) string {
		return `{"version":"1.0.0","agents":[{"id":"codex-acp","name":"Codex","version":"1","distribution":{"npx":{"package":"` + pkg + `"}}}]}`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(catalog("codex-acp@1.11.0")))
	}))
	defer server.Close()
	run := func(want string, args ...string) {
		t.Helper()
		out, err := executeCommand(args)
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("%v: want %q, got %q, err %v", args, want, out, err)
		}
	}
	fail := func(args ...string) {
		t.Helper()
		if _, err := executeCommand(args); err == nil {
			t.Fatalf("expected %v to fail", args)
		}
	}
	run("", "registry", "add", "baldaworks", server.URL)
	run(server.URL, "registry", "list", "--json")
	fail("registry", "add", "baldaworks", server.URL+"/other")
	fail("registry", "add", "acp", server.URL)
	fail("registry", "add", "../bad", server.URL)
	fail("registry", "add", "bad", "file:///tmp/registry")
	fail("registry", "remove", "acp")
	run("codex-acp@1.11.0", "resolve", "baldaworks/codex-acp", "--json")
	fail("info", "acp/codex-acp", "--offline")
	fail("list", "--all", "-r", "baldaworks")
	if out, err := executeCommand([]string{"list", "--all", "--offline", "--format", "json"}); err == nil || out != "" {
		t.Fatalf("expected failure without partial output, got %q, %v", out, err)
	}
	fail("info", "unknown/codex-acp", "--offline")
	fail("info", "acp/codex-acp", "-r", "baldaworks", "--offline")
	cm := registry.NewClient(registry.ClientOptions{RegistryURL: registry.DefaultRegistryURL, CacheDir: cache}).CacheManager()
	if err := os.MkdirAll(cm.RootDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cm.ManifestPath(), []byte(catalog("@agentclientprotocol/codex-acp")), 0600); err != nil {
		t.Fatal(err)
	}
	run("acp/codex-acp\nbaldaworks/codex-acp", "list", "--all", "--offline", "--format", "ids")
	run("@agentclientprotocol/codex-acp", "resolve", "codex-acp", "--offline", "--json")
	run("baldaworks/codex-acp", "list", "--all", "--offline", "--format", "json")
	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		log := filepath.Join(dir, "args")
		t.Setenv("PATH", dir)
		t.Setenv("ARG_LOG", log)
		if err := os.WriteFile(filepath.Join(dir, "npx"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$ARG_LOG\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		for name, pkg := range map[string]string{"acp": "@agentclientprotocol/codex-acp", "baldaworks": "codex-acp@1.11.0"} {
			run("", name+"/codex-acp", "--offline", "--", "--test", "two words")
			if got, err := os.ReadFile(log); err != nil || string(got) != "-y\n"+pkg+"\n--test\ntwo words\n" {
				t.Fatalf("%s arguments %q, %v", name, got, err)
			}
		}
	}
	run("", "registry", "default", "baldaworks")
	fail("registry", "remove", "baldaworks")
	run("codex-acp@1.11.0", "info", "codex-acp", "--offline", "--json")
	run("@agentclientprotocol/codex-acp", "info", "codex-acp", "--offline", "-r", "acp", "--json")
	t.Setenv("ACP_REGISTRY_URL", server.URL)
	run("@agentclientprotocol/codex-acp", "info", "acp/codex-acp", "--offline", "--json")
	run("", "registry", "default", "acp")
	run("", "registry", "remove", "baldaworks")
	fail("info", "baldaworks/codex-acp", "--offline")
	run("", "registry", "add", "baldaworks", server.URL+"/different")
	fail("info", "baldaworks/codex-acp", "--offline")
}

func TestRegistryDispatch(t *testing.T) {
	cmd := NewRootCmd()
	for input, want := range map[string]string{
		"registry": "run registry",
		"registry -- add": "run registry -- add",
		"-- registry": "run -- registry",
		"registry list": "registry list",
		"registry add demo https://example.org": "registry add demo https://example.org",
	} {
		if got := strings.Join(NormalizeArgs(cmd, strings.Fields(input)), " "); got != want {
			t.Errorf("%s: got %q, want %q", input, got, want)
		}
	}
}

func TestSourceConfig(t *testing.T) {
	t.Setenv("ACPRUN_CONFIG", "")
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AppData", "")
	s, err := loadSources()
	if err != nil || s.Default != "acp" {
		t.Fatalf("missing home: %v, %v", s, err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ACPRUN_CONFIG", path)
	for _, invalid := range []string{"null", "{", `{"default":"missing"}`, `{"registries":{"acp":"https://example.org"}}`} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadSources(); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
}

func TestLegacyCacheUpgrade(t *testing.T) {
	server, scratch := setupTestServer(t)
	defer os.RemoveAll(scratch)
	defer server.Close()
	root := t.TempDir()
	t.Setenv("ACPRUN_CONFIG", filepath.Join(t.TempDir(), "registries.json"))
	t.Setenv("ACP_CACHE_DIR", root)
	t.Setenv("ACP_REGISTRY_URL", server.URL)
	legacy := filepath.Join(root, "manifest.json")
	if err := os.WriteFile(legacy, []byte(sampleRegistryJSON), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := executeCommand([]string{"resolve", "gemini", "--offline"}); err == nil || !strings.Contains(err.Error(), "acprun resolve -- 'gemini'") {
		t.Fatalf("missing refresh instructions: %v", err)
	}
	run := func(args ...string) string {
		t.Helper()
		out, err := executeCommand(args)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	if run("cache", "path") != root {
		t.Fatal("legacy cache path changed")
	}
	run("resolve", "--", "gemini")
	run("resolve", "gemini", "--offline")
	run("list", "-r", server.URL+"/other")
	run("cache", "clean", "-r", server.URL+"/other", "--all")
	run("resolve", "gemini", "--offline")
	if data, err := os.ReadFile(legacy); err != nil || string(data) != sampleRegistryJSON {
		t.Fatal("upgrade modified legacy cache")
	}
	run("cache", "clean", "--manifests-only")
	if _, err := executeCommand([]string{"list", "--offline"}); err == nil {
		t.Fatal("root cleanup missed scoped manifest")
	}
	run("cache", "clean", "--all")
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("cache root still present")
	}
}
