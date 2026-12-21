package scene3d

import (
	"container/heap"
	"errors"
	"math"
	"slices"
)

// NavMesh connects walkable triangles sharing an indexed edge. Geometry
// is immutable after construction, so searches can run concurrently.
type NavMesh struct{ faces []navFace }
type navFace struct {
	a, b, c, center Vec3
	portals         []portal
}
type portal struct {
	face     int
	midpoint Vec3
}

// NewNavMesh takes world-space geometry. Use allow to reject steep slopes,
// obstacles, or areas without sufficient clearance. Nil accepts all faces.
func NewNavMesh(mesh *Mesh, allow func(a, b, c Vec3) bool) (*NavMesh, error) {
	if mesh == nil || len(mesh.faces) > 1000000 {
		return nil, errors.New("scene3d: invalid navigation mesh")
	}
	n := &NavMesh{}
	edges := map[[2]int]int{}
	for _, f := range mesh.faces {
		v := f.Vertices
		a, b, c := mesh.vertices[v[0]], mesh.vertices[v[1]], mesh.vertices[v[2]]
		if allow != nil && !allow(a, b, c) {
			continue
		}
		normal := b.Sub(a).Cross(c.Sub(a))
		if area := normal.Dot(normal); !finite(area) || area < 1e-20 {
			return nil, errors.New("scene3d: degenerate navigation face")
		}
		i := len(n.faces)
		n.faces = append(n.faces, navFace{a: a, b: b, c: c, center: a.Add(b).Add(c).Scale(1.0 / 3)})
		for k, x := range v {
			y := v[(k+1)%3]
			key := [2]int{min(x, y), max(x, y)}
			if j, ok := edges[key]; ok {
				if j < 0 {
					return nil, errors.New("scene3d: non-manifold navigation edge")
				}
				mid := mesh.vertices[x].Add(mesh.vertices[y]).Scale(.5)
				n.faces[i].portals = append(n.faces[i].portals, portal{j, mid})
				n.faces[j].portals = append(n.faces[j].portals, portal{i, mid})
				edges[key] = -1
			} else {
				edges[key] = i
			}
		}
	}
	if len(n.faces) == 0 {
		return nil, errors.New("scene3d: no walkable faces")
	}
	return n, nil
}

func distance(a, b Vec3) float64 { d := a.Sub(b); return math.Sqrt(d.Dot(d)) }

// Project onto the plane if the projection lies within the triangle.
// Otherwise the closest point lies on one of its three edges.
func (f navFace) closest(p Vec3) Vec3 {
	u, v, w := f.b.Sub(f.a), f.c.Sub(f.a), p.Sub(f.a)
	normal := u.Cross(v)
	det := normal.Dot(normal)
	x, y := w.Cross(v).Dot(normal)/det, u.Cross(w).Dot(normal)/det
	if x >= 0 && y >= 0 && x+y <= 1 {
		return f.a.Add(u.Scale(x)).Add(v.Scale(y))
	}
	best := f.a
	for _, edge := range [3][2]Vec3{{f.a, f.b}, {f.b, f.c}, {f.c, f.a}} {
		a, b := edge[0], edge[1]
		d := b.Sub(a)
		q := a.Add(d.Scale(min(1, max(0, p.Sub(a).Dot(d)/d.Dot(d)))))
		if distance(q, p) < distance(best, p) {
			best = q
		}
	}
	return best
}

func (n *NavMesh) nearest(p Vec3, limit float64) (Vec3, int) {
	var best Vec3
	index := -1
	for i, f := range n.faces {
		q := f.closest(p)
		if d := distance(q, p); d <= limit && (index < 0 || d < limit) {
			best, index, limit = q, i, d
		}
	}
	return best, index
}

type navEntry struct {
	face           int
	cost, priority float64
}
type navHeap []navEntry

func (q navHeap) Len() int           { return len(q) }
func (q navHeap) Less(i, j int) bool { return q[i].priority < q[j].priority }
func (q navHeap) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *navHeap) Push(v any)        { *q = append(*q, v.(navEntry)) }
func (q *navHeap) Pop() any          { last := len(*q) - 1; v := (*q)[last]; *q = (*q)[:last]; return v }

// Path snaps endpoints within maxSnap and searches by center-to-portal
// distances. Returned segments follow the surface through edge midpoints.
// This is a point-agent corridor, not a shortest geodesic.
func (n *NavMesh) Path(from, to Vec3, maxSnap float64) []Vec3 {
	if n == nil || !valid(from) || !valid(to) || !finite(maxSnap) || maxSnap < 0 {
		return nil
	}
	a, start := n.nearest(from, maxSnap)
	b, goal := n.nearest(to, maxSnap)
	if start < 0 || goal < 0 {
		return nil
	}
	costs := make([]float64, len(n.faces))
	prev := make([]portal, len(n.faces))
	for i := range costs {
		costs[i] = math.Inf(1)
	}
	costs[start] = 0
	q := navHeap{{face: start}}
	for len(q) > 0 {
		cur := heap.Pop(&q).(navEntry)
		i := cur.face
		if cur.cost != costs[i] {
			continue
		}
		if i == goal {
			path := []Vec3{b}
			for i != start {
				path = append(path, prev[i].midpoint)
				i = prev[i].face
			}
			path = append(path, a)
			slices.Reverse(path)
			return path
		}
		f := n.faces[i]
		for _, link := range f.portals {
			j := link.face
			center := n.faces[j].center
			cost := cur.cost + distance(f.center, link.midpoint) + distance(link.midpoint, center)
			if cost < costs[j] {
				prev[j] = portal{i, link.midpoint}
				costs[j] = cost
				heap.Push(&q, navEntry{j, cost, cost + distance(center, n.faces[goal].center)})
			}
		}
	}
	return nil
}
