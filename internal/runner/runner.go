// Package runner executes a task plan concurrently while respecting
// dependency order, using the cache to skip work whose inputs are unchanged.
//
// Scheduling model: a single coordinator goroutine owns all mutable state
// (in-degrees, hashes, results). It dispatches ready tasks over a channel to
// a fixed pool of workers and receives their results on another channel, so
// no locks are needed around scheduling state.
package runner

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/cerberus-tech/polyrep/internal/hasher"
)

// Run executes the plan and returns a summary. The returned error is non-nil
// only for setup problems; task failures are reported in the summary.
func (r *Runner) Run(ctx context.Context) (*Summary, error) {
	start := time.Now()
	if r.Exec == nil {
		r.Exec = ShellExecutor{}
	}
	if r.LookupEnv == nil {
		r.LookupEnv = os.LookupEnv
	}
	global, err := hasher.HashPaths(r.WS.Root, r.WS.Config.GlobalInputs)
	if err != nil {
		return nil, fmt.Errorf("hash global inputs: %w", err)
	}

	order := r.Plan.Order()
	width := 0
	for _, id := range order {
		width = max(width, len(id))
	}
	r.width = width
	r.Out.SetPrefixWidth(width)

	workers := r.Opts.Parallelism
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	workers = min(workers, max(len(order), 1))

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan job, len(order))
	results := make(chan Result, len(order))
	for i := 0; i < workers; i++ {
		go func() {
			for j := range jobs {
				results <- r.process(ctx, j, global)
			}
		}()
	}

	g := r.Plan.Graph
	indeg := make(map[string]int, len(order))
	final := make(map[string]Result, len(order))
	hashes := map[string]string{}
	inflight := 0
	halted := false

	dispatch := func(id string) {
		up := map[string]string{}
		for _, d := range g.Deps(id) {
			up[d] = hashes[d]
		}
		inflight++
		jobs <- job{task: r.Plan.Tasks[id], upstream: up}
	}
	var skipDownstream func(id string)
	skipDownstream = func(id string) {
		for _, dep := range g.Dependents(id) {
			if _, ok := final[dep]; ok {
				continue
			}
			final[dep] = Result{TaskID: dep, Status: StatusSkipped, Err: fmt.Errorf("upstream %s failed", id)}
			skipDownstream(dep)
		}
	}

	for _, id := range order {
		indeg[id] = len(g.Deps(id))
		if indeg[id] == 0 {
			dispatch(id)
		}
	}

	// Every dispatch happens in response to a result, so once nothing is in
	// flight no further task can become ready.
	for inflight > 0 {
		res := <-results
		inflight--
		final[res.TaskID] = res

		switch res.Status {
		case StatusSuccess, StatusCacheHit, StatusWouldRun:
			hashes[res.TaskID] = res.Hash
			if halted {
				continue
			}
			for _, dep := range g.Dependents(res.TaskID) {
				indeg[dep]--
				if _, skipped := final[dep]; indeg[dep] == 0 && !skipped {
					dispatch(dep)
				}
			}
		default:
			if r.Opts.ContinueOnError && res.Status == StatusFailed {
				skipDownstream(res.TaskID)
				continue
			}
			if !halted {
				halted = true
				cancel()
			}
		}
	}
	close(jobs)

	sum := &Summary{Duration: time.Since(start)}
	for _, id := range order {
		res, ok := final[id]
		if !ok {
			res = Result{TaskID: id, Status: StatusSkipped}
		}
		sum.Results = append(sum.Results, res)
	}
	return sum, nil
}
