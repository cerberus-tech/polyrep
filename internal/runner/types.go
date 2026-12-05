package runner

import (
	"time"

	"github.com/cerberus-tech/polyrep/internal/cache"
	"github.com/cerberus-tech/polyrep/internal/logstream"
	"github.com/cerberus-tech/polyrep/internal/planner"
	"github.com/cerberus-tech/polyrep/internal/workspace"
)

type Status int

const (
	StatusPending Status = iota
	StatusSuccess
	StatusCacheHit
	StatusFailed
	StatusCancelled
	StatusSkipped
	StatusWouldRun // dry run: cache miss
)

func (s Status) String() string {
	return [...]string{"pending", "executed", "cache hit", "failed", "cancelled", "skipped", "would run"}[s]
}

type Result struct {
	TaskID   string
	Status   Status
	Hash     string
	Duration time.Duration
	Err      error
}

type Summary struct {
	Results  []Result // in deterministic topological order
	Duration time.Duration
}

// Count returns how many results have status s.
func (s *Summary) Count(st Status) int {
	n := 0
	for _, r := range s.Results {
		if r.Status == st {
			n++
		}
	}
	return n
}

// Failed reports whether any task failed.
func (s *Summary) Failed() bool { return s.Count(StatusFailed) > 0 }

type Options struct {
	Parallelism     int  // <= 0 means runtime.NumCPU()
	NoCache         bool // ignore cache reads and writes
	ContinueOnError bool // keep running tasks that don't depend on a failure
	DryRun          bool // compute hashes and report cache status only
}

type Runner struct {
	WS        *workspace.Workspace
	Plan      *planner.Plan
	Cache     *cache.Store // nil disables caching
	Exec      Executor
	Out       *logstream.Output
	Opts      Options
	LookupEnv func(string) (string, bool)

	width int
}

type job struct {
	task     *planner.Task
	upstream map[string]string
}
