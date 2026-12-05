package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadWorkspace(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, WorkspaceFile, `
version: 1
projects: ["apps/*", "libs/*"]
globalInputs: ["go.work"]
pipeline:
  build: { dependsOn: ["^build"], outputs: ["dist/**"] }
  test: { dependsOn: ["build"], cache: false }
`)
	ws, err := LoadWorkspace(p)
	if err != nil {
		t.Fatal(err)
	}
	if ws.Cache.Dir != DefaultCacheDir || !ws.Cache.IsEnabled() {
		t.Errorf("cache defaults not applied: %+v", ws.Cache)
	}
	if got := ws.Pipeline["build"].DependsOn; len(got) != 1 || got[0] != "^build" {
		t.Errorf("pipeline.build.dependsOn = %v", got)
	}
	if ws.Pipeline["test"].Cacheable() {
		t.Error("pipeline.test should not be cacheable")
	}
}

func TestLoadWorkspaceErrors(t *testing.T) {
	tests := []struct {
		name, yaml, want string
	}{
		{"no projects", "version: 1\n", "projects: at least one glob"},
		{"bad version", "version: 2\nprojects: [a]\n", "unsupported version 2"},
		{"unknown field", "version: 1\nprojects: [a]\nbogus: true\n", "field bogus not found"},
		{"empty dep", "projects: [a]\npipeline:\n  build: { dependsOn: ['^'] }\n", `pipeline.build: dependsOn: invalid entry "^"`},
		{"negative parallelism", "projects: [a]\nparallelism: -1\n", "parallelism"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), WorkspaceFile, tt.yaml)
			_, err := LoadWorkspace(p)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
			if !strings.Contains(err.Error(), WorkspaceFile) {
				t.Errorf("error %q should include the file path", err)
			}
		})
	}
}

func TestLoadProjectErrors(t *testing.T) {
	tests := []struct {
		name, yaml, want string
	}{
		{"missing name", "language: go\n", "name: required"},
		{"bad name", "name: 'a b'\n", "must not contain"},
		{"self dep", "name: a\ndependsOn: [a]\n", "depends on itself"},
		{"dup dep", "name: a\ndependsOn: [b, b]\n", `duplicate dependency "b"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), ProjectFile, tt.yaml)
			_, err := LoadProject(p)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestMerge(t *testing.T) {
	f := false
	base := TaskConfig{DependsOn: []string{"^build"}, Outputs: []string{"dist/**"}, Env: []string{"CI"}}
	override := TaskConfig{Command: "make", Outputs: []string{"out/**"}, Cache: &f}
	got := Merge(base, override)

	if got.Command != "make" {
		t.Errorf("command = %q", got.Command)
	}
	if got.DependsOn[0] != "^build" {
		t.Errorf("dependsOn should be inherited, got %v", got.DependsOn)
	}
	if got.Outputs[0] != "out/**" {
		t.Errorf("outputs should be overridden, got %v", got.Outputs)
	}
	if got.Cacheable() {
		t.Error("cache override not applied")
	}

	cleared := Merge(base, TaskConfig{DependsOn: []string{}})
	if len(cleared.DependsOn) != 0 {
		t.Errorf("explicit empty dependsOn should clear inherited deps, got %v", cleared.DependsOn)
	}
}
