package game

import (
	"container/heap"
	"image"
)

// AStarGrid2D searches a TileMap with cardinal steps (cost 10), optionally
// allowing diagonals (cost 14) between two clear neighbors. It reuses its
// working memory. Use one per concurrent search and don't copy after use.
type AStarGrid2D struct {
	Diagonal bool
	nodes    []pathNode
	open     pathQueue
	search   uint32
}

type pathNode struct {
	cell           image.Point
	parent         *pathNode
	cost, estimate int64
	index          int32 // TileMap has at most 1<<20 cells.
	search         uint32
}

type pathQueue []*pathNode

func (q pathQueue) Len() int { return len(q) }
func (q pathQueue) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.cost+a.estimate != b.cost+b.estimate {
		return a.cost+a.estimate < b.cost+b.estimate
	}
	return a.estimate < b.estimate
}
func (q pathQueue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].index, q[j].index = int32(i), int32(j)
}
func (q *pathQueue) Push(x any) {
	n := x.(*pathNode)
	n.index = int32(len(*q))
	*q = append(*q, n)
}
func (q *pathQueue) Pop() any {
	last := len(*q) - 1
	n := (*q)[last]
	n.index = -1
	(*q)[last] = nil
	*q = (*q)[:last]
	return n
}

func (g *AStarGrid2D) estimate(p, goal image.Point) int64 {
	x, y := max(p.X-goal.X, goal.X-p.X), max(p.Y-goal.Y, goal.Y-p.Y)
	cost := 10 * (x + y)
	if g.Diagonal {
		cost -= 6 * min(x, y)
	}
	return int64(cost)
}

// FindPath returns an owned shortest path including both endpoints, or nil
// for invalid, blocked or disconnected endpoints. Weight returns the cost
// multiplier for entering a tile (including -1 for empty). Zero blocks it.
// Keep the map and weights stable during a call. Edits between calls are live.
func (g *AStarGrid2D) FindPath(m *TileMap, from, to image.Point, weight func(tile int) uint16) []image.Point {
	if !m.Valid() || weight == nil {
		return nil
	}
	bounds := image.Rect(0, 0, m.Cols, m.Rows)
	at := func(p image.Point) uint16 {
		if !p.In(bounds) {
			return 0
		}
		return weight(m.Tiles[p.Y*m.Cols+p.X])
	}
	if at(from) == 0 || at(to) == 0 {
		return nil
	}
	clear(g.open)
	g.open = g.open[:0]
	// Initialize only reached cells. Short routes on a large map should
	// not need a full grid clear between searches.
	g.search++
	if len(g.nodes) < len(m.Tiles) {
		g.nodes = make([]pathNode, len(m.Tiles))
	}
	if g.search == 0 {
		clear(g.nodes)
		g.search++
	}
	node := func(p image.Point) *pathNode {
		n := &g.nodes[p.Y*m.Cols+p.X]
		if n.search != g.search {
			*n = pathNode{cell: p, search: g.search, estimate: g.estimate(p, to)}
		}
		return n
	}
	start := node(from)
	heap.Push(&g.open, start)
	dirs := [...]image.Point{{1, 0}, {0, 1}, {-1, 0}, {0, -1}, {1, 1}, {-1, 1}, {-1, -1}, {1, -1}}
	for len(g.open) > 0 {
		current := heap.Pop(&g.open).(*pathNode)
		if current.cell == to {
			length := 0
			for n := current; n != nil; n = n.parent {
				length++
			}
			path := make([]image.Point, length)
			for n := current; n != nil; n = n.parent {
				length--
				path[length] = n.cell
			}
			return path
		}
		for i, d := range dirs {
			if i >= 4 && !g.Diagonal {
				break
			}
			p := current.cell.Add(d)
			w := at(p)
			if w == 0 {
				continue
			}
			next := node(p)
			// The heuristic is consistent because every open cell costs
			// at least one. A popped node never needs to be reopened.
			if next.index < 0 {
				continue
			}
			step := int64(10)
			if i >= 4 {
				if at(image.Pt(p.X, current.cell.Y)) == 0 || at(image.Pt(current.cell.X, p.Y)) == 0 {
					continue
				}
				step = 14
			}
			cost := current.cost + step*int64(w)
			if next.parent == nil {
				next.parent, next.cost = current, cost
				heap.Push(&g.open, next)
			} else if cost < next.cost {
				next.cost, next.parent = cost, current
				heap.Fix(&g.open, int(next.index))
			}
		}
	}
	return nil
}
