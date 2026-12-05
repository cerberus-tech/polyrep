package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cerberus-tech/polyrep/internal/affected"
)

func newAffectedCmd(opts *options) *cobra.Command {
	var (
		base  string
		head  string
		list  bool
		flags runFlags
	)
	cmd := &cobra.Command{
		Use:   "affected <task>",
		Short: "Run a task only on projects affected by git changes",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := loadWorkspace(opts)
			if err != nil {
				return err
			}
			res, err := affected.FindChanged(ws, nil, base, head)
			if err != nil {
				return err
			}
			if len(res.Affected) == 0 {
				fmt.Fprintln(opts.out(), "No affected projects.")
				return nil
			}
			fmt.Fprintf(opts.out(), "Changed files (%d):\n", len(res.Changed))
			for _, f := range res.Changed {
				fmt.Fprintf(opts.out(), "  %s\n", f)
			}
			fmt.Fprintf(opts.out(), "Affected projects (%d)%s:\n  %s\n\n",
				len(res.Affected),
				map[bool]string{true: " [global input]", false: ""}[res.Global],
				strings.Join(res.Affected, ", "),
			)
			if list {
				return nil
			}
			return runTask(cmd.Context(), opts, ws, args[0], res.Affected, &flags)
		},
	}
	cmd.Flags().StringVar(&base, "base", "main", "git ref to diff against")
	cmd.Flags().StringVar(&head, "head", "HEAD", "git ref for the tip of the diff")
	cmd.Flags().BoolVar(&list, "list", false, "list affected projects without running")
	cmd.Flags().IntVar(&flags.parallel, "parallel", 0, "max concurrent tasks (0 = NumCPU)")
	cmd.Flags().BoolVar(&flags.noCache, "no-cache", false, "ignore the local cache")
	cmd.Flags().BoolVar(&flags.cont, "continue", false, "continue after a task failure")
	cmd.Flags().BoolVar(&flags.dryRun, "dry-run", false, "show what would run without executing")
	return cmd
}
