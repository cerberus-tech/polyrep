// Package cli implements the polyrep command-line interface.
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cerberus-tech/polyrep/internal/cache"
	"github.com/cerberus-tech/polyrep/internal/workspace"
)

// Version is overridden at link time via -ldflags.
var Version = "dev"

type options struct {
	cwd    string
	stdout io.Writer
}

func (o *options) out() io.Writer {
	if o.stdout != nil {
		return o.stdout
	}
	return os.Stdout
}

// NewRoot builds the polyrep command tree.
func NewRoot() *cobra.Command {
	opts := &options{}
	root := &cobra.Command{
		Use:           "polyrep",
		Short:         "Language-agnostic monorepo build orchestrator",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if opts.cwd == "" {
				cwd, err := os.Getwd()
				if err != nil {
					return err
				}
				opts.cwd = cwd
			}
			opts.stdout = cmd.OutOrStdout()
			return nil
		},
	}
	root.PersistentFlags().StringVar(&opts.cwd, "cwd", "", "working directory (defaults to current)")
	root.AddCommand(
		newRunCmd(opts),
		newAffectedCmd(opts),
		newGraphCmd(opts),
		newCacheCmd(opts),
		newVersionCmd(opts),
	)
	return root
}

// Execute runs the CLI against os.Args. Returns a process exit code.
func Execute() int {
	root := NewRoot()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func loadWorkspace(opts *options) (*workspace.Workspace, error) {
	root, err := workspace.Find(opts.cwd)
	if err != nil {
		return nil, err
	}
	return workspace.Load(root)
}

func cacheStore(ws *workspace.Workspace) *cache.Store {
	dir := ws.Config.Cache.Dir
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(ws.Root, dir)
	}
	return cache.New(dir)
}

func parseCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
