package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cerberus-tech/polyrep/internal/graph"
	"github.com/cerberus-tech/polyrep/internal/planner"
)

func newGraphCmd(opts *options) *cobra.Command {
	var (
		format string
		tasks  string
	)
	cmd := &cobra.Command{
		Use:   "graph",
		Short: "Visualize the project or task dependency graph",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ws, err := loadWorkspace(opts)
			if err != nil {
				return err
			}
			var g *graph.Graph[string]
			if tasks != "" {
				plan, err := planner.Build(ws, parseCSV(tasks), nil)
				if err != nil {
					return err
				}
				g = plan.Graph
			} else {
				g = ws.Graph()
				if c := g.FindCycle(); c != nil {
					return &graph.CycleError[string]{Path: c}
				}
			}
			switch strings.ToLower(format) {
			case "ascii", "":
				return graph.RenderASCII(opts.out(), g)
			case "mermaid":
				return graph.RenderMermaid(opts.out(), g)
			case "dot":
				return graph.RenderDOT(opts.out(), g)
			default:
				return fmt.Errorf("unknown format %q (ascii|mermaid|dot)", format)
			}
		},
	}
	cmd.Flags().StringVar(&format, "format", "ascii", "output format: ascii, mermaid, or dot")
	cmd.Flags().StringVar(&tasks, "tasks", "", "comma-separated task names; renders the task graph")
	return cmd
}
