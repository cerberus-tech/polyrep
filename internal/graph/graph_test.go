package graph

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func build(edges ...[2]string) *Graph[string] {
	g := New[string]()
	for _, e := range edges {
		if e[1] == "" {
			g.AddNode(e[0])
			continue
		}
		g.AddEdge(e[0], e[1])
	}
	return g
}

// demo models: api -> common -> proto, web -> ui -> proto, worker (isolated)
func demo() *Graph[string] {
	return build(
		[2]string{"api", "common"},
		[2]string{"common", "proto"},
		[2]string{"web", "ui"},
		[2]string{"ui", "proto"},
		[2]string{"api", "proto"},
		[2]string{"worker", ""},
	)
}

func TestFindCycle(t *testing.T) {
	tests := []struct {
		name  string
		g     *Graph[string]
		want  string
		cycle bool
	}{
		{"acyclic", demo(), "", false},
		{"self loop", build([2]string{"a", "a"}), "cycle detected: a -> a", true},
		{"two nodes", build([2]string{"web", "ui"}, [2]string{"ui", "web"}), "cycle detected: ui -> web -> ui", true},
		{
			"long cycle behind a prefix",
			build(
				[2]string{"app", "a"},
				[2]string{"a", "b"},
				[2]string{"b", "c"},
				[2]string{"c", "a"},
			),
			"cycle detected: a -> b -> c -> a", true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.g.FindCycle()
			if !tt.cycle {
				if c != nil {
					t.Fatalf("unexpected cycle %v", c)
				}
				return
			}
			_, err := tt.g.TopoSort()
			var ce *CycleError[string]
			if !errors.As(err, &ce) {
				t.Fatalf("TopoSort error = %v, want CycleError", err)
			}
			if err.Error() != tt.want {
				t.Errorf("got %q, want %q", err.Error(), tt.want)
			}
			if ce.Path[0] != ce.Path[len(ce.Path)-1] {
				t.Errorf("cycle path should be closed: %v", ce.Path)
			}
		})
	}
}

func TestTopoSortDeterministicAndValid(t *testing.T) {
	g := demo()
	want := []string{"proto", "worker", "common", "ui", "api", "web"}
	for i := 0; i < 50; i++ {
		got, err := g.TopoSort()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d: got %v, want %v", i, got, want)
		}
	}
	pos := map[string]int{}
	for i, n := range want {
		pos[n] = i
	}
	for _, n := range g.Nodes() {
		for _, d := range g.Deps(n) {
			if pos[d] >= pos[n] {
				t.Errorf("%s ordered before its dependency %s", n, d)
			}
		}
	}
}

func TestLevels(t *testing.T) {
	got, err := demo().Levels()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"proto", "worker"}, {"common", "ui"}, {"api", "web"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestReverseAndReachability(t *testing.T) {
	g := demo()
	r := g.Reverse()
	if got := r.Deps("proto"); !reflect.DeepEqual(got, []string{"api", "common", "ui"}) {
		t.Errorf("reverse deps of proto = %v", got)
	}
	if got := keys(g.Downstream("common")); !reflect.DeepEqual(got, []string{"api", "common"}) {
		t.Errorf("downstream(common) = %v", got)
	}
	if got := keys(g.Downstream("proto")); !reflect.DeepEqual(got, []string{"api", "common", "proto", "ui", "web"}) {
		t.Errorf("downstream(proto) = %v", got)
	}
	if got := keys(g.Upstream("web")); !reflect.DeepEqual(got, []string{"proto", "ui", "web"}) {
		t.Errorf("upstream(web) = %v", got)
	}
	if got := keys(g.Downstream("missing")); len(got) != 0 {
		t.Errorf("unknown root should yield nothing, got %v", got)
	}
}

func TestSubgraph(t *testing.T) {
	s := demo().Subgraph(map[string]bool{"api": true, "common": true})
	if s.Len() != 2 || !reflect.DeepEqual(s.Deps("api"), []string{"common"}) {
		t.Errorf("unexpected subgraph: nodes=%v deps(api)=%v", s.Nodes(), s.Deps("api"))
	}
}

func TestRenderers(t *testing.T) {
	g := build([2]string{"web", "ui-kit"}, [2]string{"ui-kit", "proto"})

	var ascii bytes.Buffer
	if err := RenderASCII(&ascii, g); err != nil {
		t.Fatal(err)
	}
	wantASCII := "Level 0\n  proto\nLevel 1\n  ui-kit ──▶ proto\nLevel 2\n  web    ──▶ ui-kit\n"
	if ascii.String() != wantASCII {
		t.Errorf("ascii:\n%s\nwant:\n%s", ascii.String(), wantASCII)
	}

	var mm bytes.Buffer
	_ = RenderMermaid(&mm, g)
	for _, s := range []string{"flowchart TD", `ui_kit["ui-kit"]`, "web --> ui_kit", "ui_kit --> proto"} {
		if !strings.Contains(mm.String(), s) {
			t.Errorf("mermaid output missing %q:\n%s", s, mm.String())
		}
	}

	var dot bytes.Buffer
	_ = RenderDOT(&dot, g)
	if !strings.Contains(dot.String(), `"web" -> "ui-kit";`) {
		t.Errorf("dot output:\n%s", dot.String())
	}

	cyclic := build([2]string{"a", "b"}, [2]string{"b", "a"})
	if err := RenderASCII(&bytes.Buffer{}, cyclic); err == nil {
		t.Error("ASCII render of cyclic graph should fail")
	}
}

func keys(m map[string]bool) []string {
	g := New[string]()
	for k := range m {
		g.AddNode(k)
	}
	return g.Nodes()
}
