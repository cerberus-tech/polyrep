package hasher

import (
	"reflect"
	"sort"
	"testing"
	"testing/fstest"
)

func base() Input {
	return Input{
		Project:  "apps/api",
		Task:     "build",
		Command:  "go build ./...",
		Env:      map[string]string{"GOOS": "linux"},
		EnvNames: []string{"GOOS", "GOARCH"},
		Files:    map[string]string{"main.go": "aaa", "go.mod": "bbb"},
		Global:   map[string]string{"go.work": "ccc"},
		Upstream: map[string]string{"common:build": "ddd", "proto:build": "eee"},
	}
}

func TestComputeStable(t *testing.T) {
	want := Compute(base())
	for i := 0; i < 100; i++ {
		if got := Compute(base()); got != want {
			t.Fatalf("hash changed between runs: %s vs %s", got, want)
		}
	}
	if len(want) != 64 {
		t.Errorf("expected hex sha256, got %q", want)
	}
}

func TestComputeOrderIndependent(t *testing.T) {
	a := base()
	b := base()
	b.EnvNames = []string{"GOARCH", "GOOS", "GOOS"}
	// Rebuild maps with different insertion order.
	b.Files = map[string]string{}
	b.Files["go.mod"] = "bbb"
	b.Files["main.go"] = "aaa"
	if Compute(a) != Compute(b) {
		t.Error("hash must not depend on discovery or declaration order")
	}
}

func TestComputeSensitivity(t *testing.T) {
	ref := Compute(base())
	mutations := map[string]func(*Input){
		"command":         func(in *Input) { in.Command = "go build -race ./..." },
		"env value":       func(in *Input) { in.Env["GOOS"] = "darwin" },
		"env set":         func(in *Input) { in.Env["GOARCH"] = "arm64" },
		"env unset→empty": func(in *Input) { in.Env["GOARCH"] = "" },
		"file content":    func(in *Input) { in.Files["main.go"] = "zzz" },
		"file added":      func(in *Input) { in.Files["util.go"] = "fff" },
		"file renamed":    func(in *Input) { delete(in.Files, "main.go"); in.Files["cmd.go"] = "aaa" },
		"global input":    func(in *Input) { in.Global["go.work"] = "changed" },
		"upstream hash":   func(in *Input) { in.Upstream["proto:build"] = "changed" },
		"task":            func(in *Input) { in.Task = "test" },
		"project":         func(in *Input) { in.Project = "apps/web" },
		// Records are length-prefixed, so moving bytes across fields must not collide.
		"field boundary": func(in *Input) { in.Project = "apps/apibuild"; in.Task = "" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			in := base()
			mutate(&in)
			if Compute(in) == ref {
				t.Error("hash did not change")
			}
		})
	}
}

func TestHashFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"main.go":                   {Data: []byte("package main")},
		"internal/x.go":             {Data: []byte("package x")},
		"README.md":                 {Data: []byte("docs")},
		"dist/api":                  {Data: []byte("binary")},
		"node_modules/pkg/index.js": {Data: []byte("dep")},
		"sub/__pycache__/m.cpython": {Data: []byte("pyc")},
	}

	all, err := HashFiles(fsys, nil, []string{"dist/**"})
	if err != nil {
		t.Fatal(err)
	}
	if got := sortedKeys(all); !reflect.DeepEqual(got, []string{"README.md", "internal/x.go", "main.go"}) {
		t.Errorf("default inputs = %v", got)
	}

	goOnly, err := HashFiles(fsys, []string{"**/*.go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := sortedKeys(goOnly); !reflect.DeepEqual(got, []string{"internal/x.go", "main.go"}) {
		t.Errorf("go inputs = %v", got)
	}
	if goOnly["main.go"] != all["main.go"] {
		t.Error("same file content must hash identically")
	}
}

func TestHashPathsMissing(t *testing.T) {
	dir := t.TempDir()
	got, err := HashPaths(dir, []string{"package-lock.json"})
	if err != nil {
		t.Fatal(err)
	}
	if got["package-lock.json"] != "missing" {
		t.Errorf("got %v", got)
	}
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
