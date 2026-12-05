package affected

import (
	"reflect"
	"testing"

	"github.com/cerberus-tech/polyrep/internal/config"
	"github.com/cerberus-tech/polyrep/internal/workspace"
)

func demoWS() *workspace.Workspace {
	return &workspace.Workspace{
		Root: "/repo",
		Config: &config.Workspace{
			GlobalInputs: []string{"go.work", "package-lock.json"},
		},
		Projects: map[string]*workspace.Project{
			"proto":  {Name: "proto", Dir: "libs/proto", Deps: nil},
			"common": {Name: "common", Dir: "libs/go-common", Deps: []string{"proto"}},
			"api":    {Name: "api", Dir: "apps/api", Deps: []string{"common", "proto"}},
			"ui":     {Name: "ui", Dir: "libs/ui-kit", Deps: []string{"proto"}},
			"web":    {Name: "web", Dir: "apps/web", Deps: []string{"ui"}},
			"worker": {Name: "worker", Dir: "apps/worker", Deps: nil},
		},
	}
}

func TestResolveDirectAndTransitive(t *testing.T) {
	res := Resolve(demoWS(), []string{"libs/go-common/foo.go", "README.md"})
	if !reflect.DeepEqual(res.Direct, []string{"common"}) {
		t.Errorf("direct = %v", res.Direct)
	}
	if !reflect.DeepEqual(res.Affected, []string{"api", "common"}) {
		t.Errorf("affected = %v", res.Affected)
	}
}

func TestLongestMatchingRootWins(t *testing.T) {
	ws := demoWS()
	ws.Projects["nested"] = &workspace.Project{Name: "nested", Dir: "libs/go-common/nested"}
	res := Resolve(ws, []string{"libs/go-common/nested/x.go"})
	if !reflect.DeepEqual(res.Direct, []string{"nested"}) {
		t.Errorf("direct = %v, want nested (longest match)", res.Direct)
	}
}

func TestGlobalInputAffectsEverything(t *testing.T) {
	res := Resolve(demoWS(), []string{"go.work"})
	if !res.Global {
		t.Error("expected Global=true")
	}
	if !reflect.DeepEqual(res.Affected, []string{"api", "common", "proto", "ui", "web", "worker"}) {
		t.Errorf("affected = %v", res.Affected)
	}
}

func TestProtoChangePropagates(t *testing.T) {
	res := Resolve(demoWS(), []string{"libs/proto/schema.json"})
	if !reflect.DeepEqual(res.Affected, []string{"api", "common", "proto", "ui", "web"}) {
		t.Errorf("affected = %v", res.Affected)
	}
	if reflect.DeepEqual(res.Affected, append(res.Affected, "worker")) {
		t.Error("worker must not be affected")
	}
}

func TestStaticSourceAndFindChanged(t *testing.T) {
	ws := demoWS()
	res, err := FindChanged(ws, StaticSource{Files: []string{"apps/worker/main.py"}}, "main", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Affected, []string{"worker"}) {
		t.Errorf("affected = %v", res.Affected)
	}
}

func TestGitSourceParsesOutput(t *testing.T) {
	calls := 0
	src := &GitSource{Runner: func(_ string, args ...string) ([]byte, error) {
		calls++
		switch args[0] {
		case "merge-base":
			return []byte("abc123\n"), nil
		case "diff":
			if args[3] != "abc123" {
				t.Errorf("diff base = %v", args)
			}
			return []byte("apps/api/main.go\nlibs/go-common/x.go\n"), nil
		case "ls-files":
			return []byte("apps/api/new.go\napps/api/main.go\n"), nil
		}
		t.Fatalf("unexpected %v", args)
		return nil, nil
	}}
	files, err := src.ChangedFiles("/repo", "main", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Errorf("calls = %d", calls)
	}
	if !reflect.DeepEqual(files, []string{"apps/api/main.go", "apps/api/new.go", "libs/go-common/x.go"}) {
		t.Errorf("files = %v", files)
	}
}
