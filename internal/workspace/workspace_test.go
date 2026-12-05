package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const rootYAML = `
version: 1
projects: ["apps/*", "libs/**"]
pipeline:
  build: { dependsOn: ["^build"], outputs: ["dist/**"] }
  test: { dependsOn: ["build"] }
`

func TestLoad(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"polyrep.yaml": rootYAML,
		"apps/api/project.yaml": `
name: api
language: go
dependsOn: [common]
tasks:
  build: { command: "go build ./...", outputs: ["bin/**"] }
  test: { command: "go test ./..." }
`,
		"libs/go/common/project.yaml": `
name: common
tasks:
  build: { command: "go build ./..." }
`,
		"docs/project.yaml": "name: not-matched\n",
	})

	ws, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := ws.ProjectNames(); !reflect.DeepEqual(got, []string{"api", "common"}) {
		t.Fatalf("projects = %v", got)
	}
	api := ws.Projects["api"]
	if api.Dir != "apps/api" {
		t.Errorf("api dir = %q", api.Dir)
	}
	build := api.Tasks["build"]
	if !reflect.DeepEqual(build.DependsOn, []string{"^build"}) {
		t.Errorf("pipeline dependsOn not inherited: %v", build.DependsOn)
	}
	if !reflect.DeepEqual(build.Outputs, []string{"bin/**"}) {
		t.Errorf("project outputs should override pipeline: %v", build.Outputs)
	}
	if got := ws.Projects["common"].Tasks["build"].Outputs; !reflect.DeepEqual(got, []string{"dist/**"}) {
		t.Errorf("common outputs = %v", got)
	}
	if deps := ws.Graph().Deps("api"); !reflect.DeepEqual(deps, []string{"common"}) {
		t.Errorf("graph deps(api) = %v", deps)
	}
}

func TestLoadValidationErrors(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"polyrep.yaml":          rootYAML,
		"apps/a/project.yaml":   "name: a\ndependsOn: [ghost]\ntasks:\n  build: {}\n",
		"apps/b/project.yaml":   "name: dup\n",
		"apps/c/project.yaml":   "name: dup\n",
		"libs/bad/project.yaml": "name: [oops\n",
	})
	_, err := Load(root)
	if err == nil {
		t.Fatal("expected validation errors")
	}
	for _, want := range []string{
		`apps/a/project.yaml: dependsOn references unknown project "ghost"`,
		`apps/a/project.yaml: task "build" has no command`,
		`apps/c/project.yaml: duplicate project name "dup" (already defined in apps/b/project.yaml)`,
		"libs/bad/project.yaml",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q:\n%v", want, err)
		}
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"polyrep.yaml": rootYAML, "apps/api/x.txt": ""})
	got, err := Find(filepath.Join(root, "apps", "api"))
	if err != nil {
		t.Fatal(err)
	}
	if got != root {
		t.Errorf("Find = %q, want %q", got, root)
	}
}
