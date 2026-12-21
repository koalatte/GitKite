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
type Layout struct {
	lanes       []string
	throughSlab []int
	linkSlab    []Link
}

func (g *Layout) appendThrough(row *Row, lane int) {
	if len(row.Through) == 0 {
		if cap(g.throughSlab)-len(g.throughSlab) < len(g.lanes) {
			g.throughSlab = make([]int, 0, max(len(g.lanes)*2, 4096))
		}
		start := len(g.throughSlab)
		g.throughSlab = append(g.throughSlab, lane)
		row.Through = g.throughSlab[start:len(g.throughSlab):len(g.throughSlab)]
		return
	}
	if cap(g.throughSlab) > len(g.throughSlab) && &row.Through[len(row.Through)-1] == &g.throughSlab[len(g.throughSlab)-1] {
		start := len(g.throughSlab) - len(row.Through)
		g.throughSlab = append(g.throughSlab, lane)
		row.Through = g.throughSlab[start:len(g.throughSlab):len(g.throughSlab)]
		return
	}
	row.Through = append(row.Through, lane)
}

func (g *Layout) appendLink(row *Row, link Link) {
	if len(row.Links) == 0 {
		if cap(g.linkSlab)-len(g.linkSlab) < 4 {
			g.linkSlab = make([]Link, 0, 512)
		}
		start := len(g.linkSlab)
		g.linkSlab = append(g.linkSlab, link)
		row.Links = g.linkSlab[start:len(g.linkSlab):len(g.linkSlab)]
		return
	}
	if cap(g.linkSlab) > len(g.linkSlab) && &row.Links[len(row.Links)-1] == &g.linkSlab[len(g.linkSlab)-1] {
		start := len(g.linkSlab) - len(row.Links)
		g.linkSlab = append(g.linkSlab, link)
		row.Links = g.linkSlab[start:len(g.linkSlab):len(g.linkSlab)]
		return
	}
	row.Links = append(row.Links, link)
}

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
			g.appendThrough(&row, lane)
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
			g.appendLink(&row, Link{Lane: lane, Shared: true})
		} else if i == 0 {
			row.Outgoing = true
			g.lanes[row.Lane] = parent
		} else {
			g.appendLink(&row, Link{Lane: g.reserve(parent)})
		}
	}
	if !row.Outgoing {
		g.lanes[row.Lane] = ""
	}
	return row
}
