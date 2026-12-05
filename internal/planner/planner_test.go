package planner

import (
	"reflect"
	"strings"
	"testing"

	"github.com/cerberus-tech/polyrep/internal/config"
	"github.com/cerberus-tech/polyrep/internal/workspace"
)

type proj struct {
	deps  []string
	tasks map[string][]string // task -> dependsOn
}

func makeWS(projects map[string]proj) *workspace.Workspace {
	ws := &workspace.Workspace{Config: &config.Workspace{}, Projects: map[string]*workspace.Project{}}
	for name, p := range projects {
		tasks := map[string]config.TaskConfig{}
		for tn, deps := range p.tasks {
			tasks[tn] = config.TaskConfig{Command: "echo " + tn, DependsOn: deps}
		}
		ws.Projects[name] = &workspace.Project{Name: name, Dir: name, Deps: p.deps, Tasks: tasks}
	}
	return ws
}

func edges(p *Plan) map[string][]string {
	out := map[string][]string{}
	for _, n := range p.Graph.Nodes() {
		out[n] = p.Graph.Deps(n)
	}
	return out
}

func TestBuildUpstreamAndSameProjectDeps(t *testing.T) {
	ws := makeWS(map[string]proj{
		"proto": {tasks: map[string][]string{"build": {"^build"}}},
		"lib":   {deps: []string{"proto"}, tasks: map[string][]string{"build": {"^build", "codegen"}, "codegen": nil, "test": {"build"}}},
		"app":   {deps: []string{"lib"}, tasks: map[string][]string{"build": {"^build"}, "test": {"build"}}},
	})

	plan, err := Build(ws, []string{"test"}, []string{"app"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"app:test":    {"app:build"},
		"app:build":   {"lib:build"},
		"lib:build":   {"lib:codegen", "proto:build"},
		"lib:codegen": {},
		"proto:build": {},
	}
	if got := edges(plan); !reflect.DeepEqual(got, want) {
		t.Errorf("edges:\n got %v\nwant %v", got, want)
	}
	if _, ok := plan.Tasks["lib:test"]; ok {
		t.Error("lib:test should not be planned when only app is requested")
	}
	if got := plan.Order(); got[len(got)-1] != "app:test" {
		t.Errorf("order = %v", got)
	}
}

func TestBuildLooksThroughProjectsWithoutTask(t *testing.T) {
	ws := makeWS(map[string]proj{
		"proto":  {tasks: map[string][]string{"build": nil}},
		"config": {deps: []string{"proto"}, tasks: map[string][]string{"lint": nil}},
		"app":    {deps: []string{"config"}, tasks: map[string][]string{"build": {"^build"}}},
	})
	plan, err := Build(ws, []string{"build"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Graph.Deps("app:build"); !reflect.DeepEqual(got, []string{"proto:build"}) {
		t.Errorf("app:build deps = %v", got)
	}
}

func TestBuildCycles(t *testing.T) {
	t.Run("project level", func(t *testing.T) {
		ws := makeWS(map[string]proj{
			"a": {deps: []string{"b"}, tasks: map[string][]string{"build": nil}},
			"b": {deps: []string{"a"}, tasks: map[string][]string{"build": nil}},
		})
		_, err := Build(ws, []string{"build"}, nil)
		if err == nil || err.Error() != "project graph: cycle detected: a -> b -> a" {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("task level", func(t *testing.T) {
		ws := makeWS(map[string]proj{
			"a": {tasks: map[string][]string{"build": {"test"}, "test": {"build"}}},
		})
		_, err := Build(ws, []string{"build"}, nil)
		if err == nil || err.Error() != "task graph: cycle detected: a:build -> a:test -> a:build" {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestBuildErrors(t *testing.T) {
	ws := makeWS(map[string]proj{"a": {tasks: map[string][]string{"build": nil}}})
	if _, err := Build(ws, []string{"build"}, []string{"ghost"}); err == nil || !strings.Contains(err.Error(), `unknown project "ghost"`) {
		t.Errorf("err = %v", err)
	}
	if _, err := Build(ws, []string{"deploy"}, nil); err == nil || !strings.Contains(err.Error(), "no project defines") {
		t.Errorf("err = %v", err)
	}
}
