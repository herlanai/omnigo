package game

import "time"

// Node holds local scene data. Construct a root with new(Node[T]) and use
// Add for owned children. Keep topology stable during Step and Walk.
type Node[T any] struct {
	Local    T
	Update   func(*T, time.Duration)
	children []*Node[T]
}

func (n *Node[T]) Add(local T) *Node[T] {
	child := &Node[T]{Local: local}
	n.children = append(n.children, child)
	return child
}

// Remove detaches a direct child and preserves sibling order.
func (n *Node[T]) Remove(child *Node[T]) bool {
	for i, c := range n.children {
		if c == child {
			copy(n.children[i:], n.children[i+1:])
			n.children[len(n.children)-1] = nil
			n.children = n.children[:len(n.children)-1]
			return true
		}
	}
	return false
}

// Step runs local behaviors in stable parent-before-child order.
func (n *Node[T]) Step(dt time.Duration) {
	if n.Update != nil {
		n.Update(&n.Local, dt)
	}
	for _, child := range n.children {
		child.Step(dt)
	}
}

// Walk composes parent and local coordinates and visits in draw order.
func (n *Node[T]) Walk(parent T, compose func(T, T) T, visit func(*Node[T], T)) {
	world := compose(parent, n.Local)
	visit(n, world)
	for _, child := range n.children {
		child.Walk(world, compose, visit)
	}
}

func (p Point) Add(q Point) Point { return Point{p.X + q.X, p.Y + q.Y} }

// Box is a 2D axis-aligned rectangle with its origin at the top left.
type Box struct{ Min, Size Point }

func (b Box) Overlaps(other Box) bool {
	return b.Size.X > 0 && b.Size.Y > 0 && other.Size.X > 0 && other.Size.Y > 0 &&
		b.Min.X < other.Min.X+other.Size.X && other.Min.X < b.Min.X+b.Size.X &&
		b.Min.Y < other.Min.Y+other.Size.Y && other.Min.Y < b.Min.Y+b.Size.Y
}
