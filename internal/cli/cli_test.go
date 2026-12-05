package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cerberus-tech/polyrep/internal/cli"
)

func writeTinyWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"polyrep.yaml": `
version: 1
projects: ["apps/*", "libs/*"]
cache: { dir: .polyrep/cache }
pipeline:
  build: { dependsOn: ["^build"], outputs: ["dist/**"] }
`,
		"libs/core/project.yaml": `
name: core
tasks:
  build:
    command: "mkdir -p dist && echo CORE > dist/core.txt"
    inputs: ["src.txt"]
    outputs: ["dist/**"]
`,
		"libs/core/src.txt": "core-src",
		"apps/svc/project.yaml": `
name: svc
dependsOn: [core]
tasks:
  build:
    command: "mkdir -p dist && cat \"$POLYREP_ROOT/libs/core/dist/core.txt\" > dist/svc.txt && echo SVC >> dist/svc.txt"
    inputs: ["src.txt"]
    outputs: ["dist/**"]
`,
		"apps/svc/src.txt": "svc-src",
	}
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func runCLI(t *testing.T, cwd string, args ...string) (string, error) {
	t.Helper()
	root := cli.NewRoot()
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs(append([]string{"--cwd", cwd}, args...))
	err := root.Execute()
	return buf.String(), err
}

func TestRunCacheHitAndGraph(t *testing.T) {
	root := writeTinyWorkspace(t)

	out, err := runCLI(t, root, "run", "build")
	if err != nil {
		t.Fatalf("first run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "executed=2") || !strings.Contains(out, "cache_hit=0") {
		t.Fatalf("first summary unexpected:\n%s", out)
	}
	got, err := os.ReadFile(filepath.Join(root, "apps", "svc", "dist", "svc.txt"))
	if err != nil || !strings.Contains(string(got), "CORE") || !strings.Contains(string(got), "SVC") {
		t.Fatalf("artifact = %q, %v", got, err)
	}

	out, err = runCLI(t, root, "run", "build")
	if err != nil {
		t.Fatalf("second run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "cache_hit=2") || !strings.Contains(out, "executed=0") {
		t.Fatalf("second run should be all cache hits:\n%s", out)
	}

	out, err = runCLI(t, root, "graph", "--format", "mermaid")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"flowchart TD", "svc --> core"} {
		if !strings.Contains(out, want) {
			t.Errorf("graph missing %q:\n%s", want, out)
		}
	}

	out, err = runCLI(t, root, "graph", "--tasks", "build", "--format", "ascii")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "svc:build") || !strings.Contains(out, "core:build") {
		t.Errorf("task graph:\n%s", out)
	}

	out, err = runCLI(t, root, "cache", "info")
	if err != nil || !strings.Contains(out, "entries: 2") {
		t.Errorf("cache info: %v\n%s", err, out)
	}

	out, err = runCLI(t, root, "version")
	if err != nil || strings.TrimSpace(out) == "" {
		t.Errorf("version: %v %q", err, out)
	}
}

func TestDryRunAndProjectFilter(t *testing.T) {
	root := writeTinyWorkspace(t)
	out, err := runCLI(t, root, "run", "build", "--projects", "core", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "would_run=1") || strings.Contains(out, "svc:build") {
		t.Fatalf("unexpected dry-run output:\n%s", out)
	}
}
