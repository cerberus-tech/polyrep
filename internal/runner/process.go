package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cerberus-tech/polyrep/internal/cache"
	"github.com/cerberus-tech/polyrep/internal/hasher"
	"github.com/cerberus-tech/polyrep/internal/planner"
)

func (r *Runner) process(ctx context.Context, j job, global map[string]string) (res Result) {
	t := j.task
	res = Result{TaskID: t.ID}
	if ctx.Err() != nil {
		res.Status = StatusCancelled
		return res
	}
	start := time.Now()
	defer func() { res.Duration = time.Since(start) }()

	dir := r.WS.AbsDir(t.Project)
	hash, err := r.hash(t, dir, j.upstream, global)
	if err != nil {
		res.Status, res.Err = StatusFailed, err
		r.status(t, "error", err.Error())
		return res
	}
	res.Hash = hash
	short := hash[:12]
	useCache := r.Cache != nil && !r.Opts.NoCache && t.Config.Cacheable()

	if r.Opts.DryRun {
		if useCache && r.Cache.Has(hash) {
			res.Status = StatusCacheHit
		} else {
			res.Status = StatusWouldRun
		}
		r.status(t, res.Status.String(), short+"  "+t.Config.Command)
		return res
	}

	if useCache && r.Cache.Has(hash) {
		log, _, err := r.Cache.Restore(hash, dir)
		if err == nil {
			r.status(t, "cache hit", "replaying logs "+short)
			lw := r.Out.Writer(t.Project.Name, t.ID)
			_, _ = lw.Write(log)
			_ = lw.Close()
			res.Status = StatusCacheHit
			return res
		}
		r.status(t, "warning", "cache restore failed, executing: "+err.Error())
	}

	r.status(t, "cache miss", "executing "+short)
	lw := r.Out.Writer(t.Project.Name, t.ID)
	err = r.Exec.Execute(ctx, Spec{
		TaskID:  t.ID,
		Command: t.Config.Command,
		Dir:     dir,
		Env:     r.commandEnv(t),
	}, lw)
	_ = lw.Close()

	switch {
	case errors.Is(err, context.Canceled):
		res.Status, res.Err = StatusCancelled, err
		return res
	case err != nil:
		res.Status, res.Err = StatusFailed, err
		r.status(t, "failed", err.Error())
		return res
	}
	res.Status = StatusSuccess
	if useCache {
		meta := cache.Meta{Task: t.ID, Duration: time.Since(start)}
		if err := r.Cache.Save(hash, dir, t.Config.Outputs, lw.Captured(), meta); err != nil {
			r.status(t, "warning", "could not write cache: "+err.Error())
		}
	}
	return res
}

func (r *Runner) hash(t *planner.Task, dir string, upstream, global map[string]string) (string, error) {
	files, err := hasher.HashFiles(os.DirFS(dir), t.Config.Inputs, t.Config.Outputs)
	if err != nil {
		return "", fmt.Errorf("hash inputs: %w", err)
	}
	names := append(append([]string(nil), t.Config.Env...), r.WS.Config.GlobalEnv...)
	env := map[string]string{}
	for _, n := range names {
		if v, ok := r.LookupEnv(n); ok {
			env[n] = v
		}
	}
	return hasher.Compute(hasher.Input{
		Project:  t.Project.Dir,
		Task:     t.Name,
		Command:  t.Config.Command,
		Env:      env,
		EnvNames: names,
		Files:    files,
		Global:   global,
		Upstream: upstream,
	}), nil
}

func (r *Runner) commandEnv(t *planner.Task) []string {
	return append(os.Environ(),
		"POLYREP_ROOT="+r.WS.Root,
		"POLYREP_PROJECT="+t.Project.Name,
		"POLYREP_TASK="+t.Name,
	)
}

func (r *Runner) status(t *planner.Task, label, msg string) {
	r.Out.Printf("%s %s %s\n",
		r.Out.Colorize(t.Project.Name, fmt.Sprintf("%-*s", r.width+2, "▸ "+t.ID)),
		r.Out.Dim(fmt.Sprintf("%-10s", strings.ToUpper(label))),
		msg)
}
