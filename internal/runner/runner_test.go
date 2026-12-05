package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cerberus-tech/polyrep/internal/cache"
	"github.com/cerberus-tech/polyrep/internal/config"
	"github.com/cerberus-tech/polyrep/internal/logstream"
	"github.com/cerberus-tech/polyrep/internal/planner"
	"github.com/cerberus-tech/polyrep/internal/workspace"
)

type fakeExec struct {
	mu     sync.Mutex
	starts map[string]time.Time
	ends   map[string]time.Time
	active atomic.Int32
	peak   atomic.Int32
	delay  time.Duration
	fail   map[string]bool
	writes map[string]string // taskID -> output file relative to Dir
	ran    []string
}

func newFake(delay time.Duration) *fakeExec {
	return &fakeExec{
		starts: map[string]time.Time{},
		ends:   map[string]time.Time{},
		delay:  delay,
		fail:   map[string]bool{},
		writes: map[string]string{},
	}
}

func (f *fakeExec) Execute(_ context.Context, spec Spec, out io.Writer) error {
	n := f.active.Add(1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	defer f.active.Add(-1)

	f.mu.Lock()
	f.starts[spec.TaskID] = time.Now()
	f.ran = append(f.ran, spec.TaskID)
	f.mu.Unlock()

	fmt.Fprintf(out, "running %s\n", spec.TaskID)
	time.Sleep(f.delay)

	if rel, ok := f.writes[spec.TaskID]; ok {
		p := filepath.Join(spec.Dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("artifact:"+spec.TaskID), 0o644)
	}

	f.mu.Lock()
	f.ends[spec.TaskID] = time.Now()
	fail := f.fail[spec.TaskID]
	f.mu.Unlock()
	if fail {
		return &ExitError{Code: 1}
	}
	return nil
}

func setupWS(t *testing.T, projects map[string]struct {
	deps  []string
	tasks map[string]config.TaskConfig
}) (*workspace.Workspace, *planner.Plan) {
	t.Helper()
	root := t.TempDir()
	ws := &workspace.Workspace{
		Root:     root,
		Config:   &config.Workspace{Cache: config.CacheConfig{Dir: ".polyrep/cache"}},
		Projects: map[string]*workspace.Project{},
	}
	for name, p := range projects {
		dir := name
		abs := filepath.Join(root, dir)
		if err := os.MkdirAll(abs, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(abs, "src.txt"), []byte(name), 0o644)
		ws.Projects[name] = &workspace.Project{
			Name:  name,
			Dir:   dir,
			Deps:  p.deps,
			Tasks: p.tasks,
		}
	}
	plan, err := planner.Build(ws, []string{"build"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return ws, plan
}

func runWith(t *testing.T, ws *workspace.Workspace, plan *planner.Plan, exec Executor, opts Options) *Summary {
	t.Helper()
	var buf bytes.Buffer
	r := &Runner{
		WS: ws, Plan: plan, Exec: exec, Out: logstream.New(&buf, false), Opts: opts,
		Cache:     cache.New(filepath.Join(ws.Root, ".polyrep", "cache")),
		LookupEnv: func(string) (string, bool) { return "", false },
	}
	sum, err := r.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func TestDependencyOrderRespected(t *testing.T) {
	ws, plan := setupWS(t, map[string]struct {
		deps  []string
		tasks map[string]config.TaskConfig
	}{
		"proto": {tasks: map[string]config.TaskConfig{"build": {Command: "echo proto", Inputs: []string{"src.txt"}}}},
		"lib":   {deps: []string{"proto"}, tasks: map[string]config.TaskConfig{"build": {Command: "echo lib", DependsOn: []string{"^build"}, Inputs: []string{"src.txt"}}}},
		"app":   {deps: []string{"lib"}, tasks: map[string]config.TaskConfig{"build": {Command: "echo app", DependsOn: []string{"^build"}, Inputs: []string{"src.txt"}}}},
	})
	f := newFake(20 * time.Millisecond)
	sum := runWith(t, ws, plan, f, Options{Parallelism: 4})
	if sum.Count(StatusSuccess) != 3 {
		t.Fatalf("results = %+v", sum.Results)
	}
	if !f.ends["proto:build"].Before(f.starts["lib:build"]) {
		t.Error("proto must finish before lib starts")
	}
	if !f.ends["lib:build"].Before(f.starts["app:build"]) {
		t.Error("lib must finish before app starts")
	}
}

func TestParallelismLimit(t *testing.T) {
	projects := map[string]struct {
		deps  []string
		tasks map[string]config.TaskConfig
	}{}
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("p%d", i)
		projects[name] = struct {
			deps  []string
			tasks map[string]config.TaskConfig
		}{tasks: map[string]config.TaskConfig{"build": {Command: "echo " + name, Inputs: []string{"src.txt"}}}}
	}
	ws, plan := setupWS(t, projects)
	f := newFake(50 * time.Millisecond)
	sum := runWith(t, ws, plan, f, Options{Parallelism: 2})
	if sum.Count(StatusSuccess) != 8 {
		t.Fatalf("got %d successes", sum.Count(StatusSuccess))
	}
	if f.peak.Load() > 2 {
		t.Errorf("peak concurrency = %d, want <= 2", f.peak.Load())
	}
}
