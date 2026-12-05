package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/cerberus-tech/polyrep/internal/logstream"
	"github.com/cerberus-tech/polyrep/internal/planner"
	"github.com/cerberus-tech/polyrep/internal/runner"
	"github.com/cerberus-tech/polyrep/internal/workspace"
)

type runFlags struct {
	projects string
	parallel int
	noCache  bool
	cont     bool
	dryRun   bool
}

func newRunCmd(opts *options) *cobra.Command {
	f := &runFlags{}
	cmd := &cobra.Command{
		Use:   "run <task>",
		Short: "Run a task across the workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := loadWorkspace(opts)
			if err != nil {
				return err
			}
			return runTask(cmd.Context(), opts, ws, args[0], parseCSV(f.projects), f)
		},
	}
	cmd.Flags().StringVar(&f.projects, "projects", "", "comma-separated project names (default: all)")
	cmd.Flags().IntVar(&f.parallel, "parallel", 0, "max concurrent tasks (0 = NumCPU)")
	cmd.Flags().BoolVar(&f.noCache, "no-cache", false, "ignore the local cache")
	cmd.Flags().BoolVar(&f.cont, "continue", false, "continue after a task failure")
	cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "show what would run without executing")
	return cmd
}

func runTask(ctx context.Context, opts *options, ws *workspace.Workspace, task string, projects []string, f *runFlags) error {
	plan, err := planner.Build(ws, []string{task}, projects)
	if err != nil {
		return err
	}
	out := logstream.New(opts.out(), logstream.ColorEnabled(os.Stdout))
	r := &runner.Runner{
		WS:   ws,
		Plan: plan,
		Out:  out,
		Opts: runner.Options{
			Parallelism:     f.parallel,
			NoCache:         f.noCache || !ws.Config.Cache.IsEnabled(),
			ContinueOnError: f.cont,
			DryRun:          f.dryRun,
		},
	}
	if !r.Opts.NoCache {
		r.Cache = cacheStore(ws)
	}
	if f.parallel == 0 && ws.Config.Parallelism > 0 {
		r.Opts.Parallelism = ws.Config.Parallelism
	}

	fmt.Fprintf(opts.out(), "polyrep %s  %d task(s)  %s\n\n", Version, len(plan.Tasks), ws.Root)
	sum, err := r.Run(ctx)
	if err != nil {
		return err
	}
	printSummary(opts.out(), sum)
	if sum.Failed() {
		return fmt.Errorf("%d task(s) failed", sum.Count(runner.StatusFailed))
	}
	return nil
}

func printSummary(w interface{ Write([]byte) (int, error) }, sum *runner.Summary) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Summary")
	fmt.Fprintln(w, strings.Repeat("─", 56))
	for _, r := range sum.Results {
		line := fmt.Sprintf("  %-28s %-10s %s", r.TaskID, r.Status.String(), formatDur(r.Duration))
		if r.Hash != "" {
			line += "  " + r.Hash[:12]
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintln(w, strings.Repeat("─", 56))
	fmt.Fprintf(w, "  executed=%d  cache_hit=%d  failed=%d  skipped=%d  total=%s\n",
		sum.Count(runner.StatusSuccess),
		sum.Count(runner.StatusCacheHit),
		sum.Count(runner.StatusFailed),
		sum.Count(runner.StatusSkipped)+sum.Count(runner.StatusCancelled),
		formatDur(sum.Duration),
	)
	if n := sum.Count(runner.StatusWouldRun); n > 0 {
		fmt.Fprintf(w, "  would_run=%d (dry-run)\n", n)
	}
}

func formatDur(d time.Duration) string {
	if d < time.Millisecond {
		return "0ms"
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}
