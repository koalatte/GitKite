// Package graph converts topologically ordered commits to independent row segments.
package graph

import "slices"

type Link struct {
	Lane   int
	Shared bool // The parent already has a vertical line through this row.
}

type Row struct {
	Lane                      int
	Incoming, Outgoing, Merge bool
	Through                   []int
	Links                     []Link
}

// Layout reserves at most one active column per pending parent, across pages.
type Layout struct{ lanes []string }

func (g *Layout) reserve(id string) int {
	for i, pending := range g.lanes {
		if pending == "" {
			g.lanes[i] = id
			return i
		}
	}
	g.lanes = append(g.lanes, id)
	return len(g.lanes) - 1
}

func (g *Layout) Next(id string, parents []string) Row {
	row := Row{Lane: -1, Merge: len(parents) > 1}
	for lane, pending := range g.lanes {
		if pending == "" {
			continue
		}
		if pending != id {
			row.Through = append(row.Through, lane)
			continue
		}
		row.Lane = lane
		row.Incoming = true
	}
	if row.Lane < 0 {
		row.Lane = g.reserve(id)
	}
	// Hold the node's column until all parents have been routed. A new
	// secondary parent must not take it when the first one joins a trunk.
	for i, parent := range parents {
		if slices.Contains(parents[:i], parent) {
			continue
		}
		if lane := slices.Index(g.lanes, parent); lane >= 0 {
			row.Links = append(row.Links, Link{Lane: lane, Shared: true})
		} else if i == 0 {
			row.Outgoing = true
			g.lanes[row.Lane] = parent
		} else {
			row.Links = append(row.Links, Link{Lane: g.reserve(parent)})
		}
	}
	if !row.Outgoing {
		g.lanes[row.Lane] = ""
	}
	return row
}
