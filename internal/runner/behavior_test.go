package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cerberus-tech/polyrep/internal/config"
)

func TestFailureCancelsDownstream(t *testing.T) {
	ws, plan := setupWS(t, map[string]struct {
		deps  []string
		tasks map[string]config.TaskConfig
	}{
		"a": {tasks: map[string]config.TaskConfig{"build": {Command: "echo a", Inputs: []string{"src.txt"}}}},
		"b": {deps: []string{"a"}, tasks: map[string]config.TaskConfig{"build": {Command: "echo b", DependsOn: []string{"^build"}, Inputs: []string{"src.txt"}}}},
		"c": {deps: []string{"b"}, tasks: map[string]config.TaskConfig{"build": {Command: "echo c", DependsOn: []string{"^build"}, Inputs: []string{"src.txt"}}}},
	})
	f := newFake(5 * time.Millisecond)
	f.fail["a:build"] = true
	sum := runWith(t, ws, plan, f, Options{Parallelism: 2})
	if sum.Count(StatusFailed) != 1 || !sum.Failed() {
		t.Fatalf("expected one failure: %+v", sum.Results)
	}
	for _, id := range []string{"b:build", "c:build"} {
		found := false
		for _, r := range sum.Results {
			if r.TaskID == id && (r.Status == StatusSkipped || r.Status == StatusCancelled) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s should be skipped/cancelled", id)
		}
	}
}

func TestContinueOnErrorSkipsDependents(t *testing.T) {
	ws, plan := setupWS(t, map[string]struct {
		deps  []string
		tasks map[string]config.TaskConfig
	}{
		"bad":  {tasks: map[string]config.TaskConfig{"build": {Command: "echo bad", Inputs: []string{"src.txt"}}}},
		"good": {tasks: map[string]config.TaskConfig{"build": {Command: "echo good", Inputs: []string{"src.txt"}}}},
		"dep":  {deps: []string{"bad"}, tasks: map[string]config.TaskConfig{"build": {Command: "echo dep", DependsOn: []string{"^build"}, Inputs: []string{"src.txt"}}}},
	})
	f := newFake(10 * time.Millisecond)
	f.fail["bad:build"] = true
	sum := runWith(t, ws, plan, f, Options{Parallelism: 4, ContinueOnError: true})
	statuses := map[string]Status{}
	for _, r := range sum.Results {
		statuses[r.TaskID] = r.Status
	}
	if statuses["bad:build"] != StatusFailed {
		t.Errorf("bad = %v", statuses["bad:build"])
	}
	if statuses["good:build"] != StatusSuccess {
		t.Errorf("good = %v", statuses["good:build"])
	}
	if statuses["dep:build"] != StatusSkipped {
		t.Errorf("dep = %v", statuses["dep:build"])
	}
}

func TestCacheHitOnSecondRun(t *testing.T) {
	ws, plan := setupWS(t, map[string]struct {
		deps  []string
		tasks map[string]config.TaskConfig
	}{
		"app": {tasks: map[string]config.TaskConfig{
			"build": {Command: "echo app", Inputs: []string{"src.txt"}, Outputs: []string{"dist/**"}},
		}},
	})
	f := newFake(5 * time.Millisecond)
	f.writes["app:build"] = "dist/out.txt"
	sum1 := runWith(t, ws, plan, f, Options{Parallelism: 1})
	if sum1.Count(StatusSuccess) != 1 {
		t.Fatalf("first: %+v", sum1.Results)
	}
	sum2 := runWith(t, ws, plan, f, Options{Parallelism: 1})
	if sum2.Count(StatusCacheHit) != 1 {
		t.Fatalf("second should be cache hit: %+v", sum2.Results)
	}
	got, err := os.ReadFile(filepath.Join(ws.Root, "app", "dist", "out.txt"))
	if err != nil || string(got) != "artifact:app:build" {
		t.Errorf("restored = %q, %v", got, err)
	}
}

func TestDryRun(t *testing.T) {
	ws, plan := setupWS(t, map[string]struct {
		deps  []string
		tasks map[string]config.TaskConfig
	}{
		"app": {tasks: map[string]config.TaskConfig{"build": {Command: "echo app", Inputs: []string{"src.txt"}}}},
	})
	f := newFake(0)
	sum := runWith(t, ws, plan, f, Options{DryRun: true})
	if sum.Count(StatusWouldRun) != 1 || len(f.ran) != 0 {
		t.Fatalf("dry-run should not execute: %+v ran=%v", sum.Results, f.ran)
	}
}
