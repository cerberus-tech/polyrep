package graph

import (
	"cmp"
	"fmt"
	"io"
	"strings"
)

// RenderASCII prints the graph grouped by execution level.
//
//	Level 0
//	  proto
//	Level 1
//	  go-common ──▶ proto
func RenderASCII[T cmp.Ordered](w io.Writer, g *Graph[T]) error {
	levels, err := g.Levels()
	if err != nil {
		return err
	}
	width := 0
	for _, n := range g.Nodes() {
		width = max(width, len(fmt.Sprint(n)))
	}
	for i, level := range levels {
		if _, err := fmt.Fprintf(w, "Level %d\n", i); err != nil {
			return err
		}
		for _, n := range level {
			deps := g.Deps(n)
			if len(deps) == 0 {
				if _, err := fmt.Fprintf(w, "  %v\n", n); err != nil {
					return err
				}
				continue
			}
			if _, err := fmt.Fprintf(w, "  %-*v ──▶ %s\n", width, n, join(deps, ", ")); err != nil {
				return err
			}
		}
	}
	return nil
}

// RenderMermaid prints a Mermaid flowchart where arrows point from a node to
// the nodes it depends on.
func RenderMermaid[T cmp.Ordered](w io.Writer, g *Graph[T]) error {
	if _, err := fmt.Fprintln(w, "flowchart TD"); err != nil {
		return err
	}
	for _, n := range g.Nodes() {
		if _, err := fmt.Fprintf(w, "    %s[\"%v\"]\n", mermaidID(n), n); err != nil {
			return err
		}
	}
	for _, n := range g.Nodes() {
		for _, d := range g.Deps(n) {
			if _, err := fmt.Fprintf(w, "    %s --> %s\n", mermaidID(n), mermaidID(d)); err != nil {
				return err
			}
		}
	}
	return nil
}

// RenderDOT prints a Graphviz digraph.
func RenderDOT[T cmp.Ordered](w io.Writer, g *Graph[T]) error {
	if _, err := fmt.Fprintln(w, "digraph polyrep {"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "  rankdir=BT;"); err != nil {
		return err
	}
	for _, n := range g.Nodes() {
		if _, err := fmt.Fprintf(w, "  %q;\n", fmt.Sprint(n)); err != nil {
			return err
		}
	}
	for _, n := range g.Nodes() {
		for _, d := range g.Deps(n) {
			if _, err := fmt.Fprintf(w, "  %q -> %q;\n", fmt.Sprint(n), fmt.Sprint(d)); err != nil {
				return err
			}
		}
	}
	_, err := fmt.Fprintln(w, "}")
	return err
}

func mermaidID[T any](n T) string {
	var b strings.Builder
	for _, r := range fmt.Sprint(n) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

func join[T any](items []T, sep string) string {
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = fmt.Sprint(it)
	}
	return strings.Join(parts, sep)
}
