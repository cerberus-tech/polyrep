package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newCacheCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Inspect or clear the local task cache",
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "info",
			Short: "Show cache size and entry count",
			RunE: func(_ *cobra.Command, _ []string) error {
				ws, err := loadWorkspace(opts)
				if err != nil {
					return err
				}
				store := cacheStore(ws)
				st, err := store.Info()
				if err != nil {
					return err
				}
				fmt.Fprintf(opts.out(), "dir:     %s\nentries: %d\nsize:    %s\n",
					store.Dir, st.Entries, humanBytes(st.Bytes))
				return nil
			},
		},
		&cobra.Command{
			Use:   "clean",
			Short: "Delete every cache entry",
			RunE: func(_ *cobra.Command, _ []string) error {
				ws, err := loadWorkspace(opts)
				if err != nil {
					return err
				}
				store := cacheStore(ws)
				if err := store.Clean(); err != nil {
					return err
				}
				fmt.Fprintf(opts.out(), "cleared %s\n", store.Dir)
				return nil
			},
		},
	)
	return cmd
}

func newVersionCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the polyrep version",
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Fprintln(opts.out(), Version)
		},
	}
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
