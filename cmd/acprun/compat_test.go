//go:build compat && !windows

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLICompatibility(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old")
	current := filepath.Join(dir, "current")
	archive := filepath.Join(dir, "baseline.tar")
	for _, cmd := range []*exec.Cmd{
		exec.Command("git", "-C", "../..", "archive", "-o", archive, "f7ed8aa"),
		exec.Command("tar", "-xf", archive, "-C", dir),
		exec.Command("go", "-C", dir, "build", "-buildvcs=false", "-o", old, "./cmd/acprun"),
		exec.Command("go", "build", "-buildvcs=false", "-o", current, "."),
	} {
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", cmd, err, output)
		}
	}
	zip := createTestZipBytes(t, map[string]string{"demo": "#!/bin/sh\nexit 0\n"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/demo.zip" {
			_, _ = w.Write(zip)
			return
		}
		_, _ = w.Write([]byte(`{"version":"1","agents":[
			{"id":"binary","name":"Binary","version":"1","distribution":{"binary":{"linux-x86_64":{"archive":"http://` + r.Host + `/demo.zip","cmd":"./demo"}}}},
			{"id":"registry","name":"Example","version":"1","distribution":{"npx":{"package":"example"}}},
			{"id":"demo","name":"Demo","version":"1","distribution":{"npx":{"package":"demo` + r.URL.Path + `"}}}
		]}`))
	}))
	defer server.Close()
	if err := os.WriteFile(filepath.Join(dir, "npx"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\nexit 17\n"), 0700); err != nil {
		t.Fatal(err)
	}
	type result struct {
		out, stderr string
		code        int
	}
	run := func(binary, cache string, args ...string) result {
		t.Helper()
		cmd := exec.Command(binary, args...)
		cmd.Env = []string{"PATH=" + dir, "HOME=" + dir, "ACP_CACHE_DIR=" + cache, "ACP_REGISTRY_URL=" + server.URL + "/default"}
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
			t.Fatal(err)
		}
		return result{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
	}
	for _, input := range []string{
		"list --format json", "info demo --json", "resolve demo --json", "cache path",
		"resolve -r " + server.URL + "/other demo --json", "info missing",
		"demo", "registry", "run demo -- --test", "exec demo", "start demo", "serve demo",
	} {
		t.Run(input, func(t *testing.T) {
			cache := t.TempDir()
			args := strings.Fields(input)
			want := run(old, cache, args...)
			got := run(current, cache, args...)
			if got != want || (want.code != 0 && want.code != 17 && input != "info missing") {
				t.Fatalf("old %+v, new %+v", want, got)
			}
		})
	}
	cache := t.TempDir()
	binaryArgs := []string{"resolve", "binary", "--platform", "linux-x86_64"}
	if got := run(old, cache, binaryArgs...); got.code != 0 {
		t.Fatalf("legacy binary: %+v", got)
	}
	before := run(old, cache, "resolve", "demo", "--json")
	if got := run(current, cache, "resolve", "demo", "--offline"); got.code == 0 || !strings.Contains(got.stderr, "acprun resolve") {
		t.Fatalf("missing recovery instructions: %+v", got)
	}
	if run(current, cache, "resolve", "demo", "--json") != before ||
		run(current, cache, "resolve", "demo", "--offline", "--json") != before ||
		run(old, cache, "resolve", "demo", "--offline", "--json") != before {
		t.Fatal("upgrade or rollback changed resolution")
	}
	offline := append(binaryArgs, "--offline")
	if got := run(current, cache, offline...); got.code == 0 || !strings.Contains(got.stderr, "--platform") {
		t.Fatalf("legacy binary reused or missing recovery: %+v", got)
	}
	if run(current, cache, binaryArgs...).code != 0 || run(current, cache, offline...).code != 0 || run(old, cache, offline...).code != 0 {
		t.Fatal("binary refresh or rollback failed")
	}
}
