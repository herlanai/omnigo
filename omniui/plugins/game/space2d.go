package game

import (
	"errors"
	"image"
	"math"
	"time"
)

// Collider2D occupies the bits in Layer. A query considers it when any
// occupied bit is in the query mask. ID is application-defined.
type Collider2D struct {
	ID     uint64
	Bounds Box
	Layer  uint32
}

// TileLayer2D maps nonempty tile indices to collision bits. Each solid
// cell fills its rectangle. Changes to Map take effect on the next query.
type TileLayer2D struct {
	Map              *TileMap
	Origin, CellSize Point
	Layers           map[int]uint32
}

// Space2D borrows static geometry for each query. Edit it between steps.
// Solids are scanned in order, followed by layers in row-major cell order.
type Space2D struct {
	Solids []Collider2D
	Tiles  []TileLayer2D
}

// Hit2D describes first contact. Position is the ray point or moving box
// origin. Fraction is in [0,1]. TileLayer is -1 for a non-tile solid.
type Hit2D struct {
	Collider         Collider2D
	TileLayer        int
	Cell             image.Point
	Position, Normal Point
	Fraction         float64
}

func finitePoint(p Point) bool {
	return !math.IsNaN(p.X) && !math.IsNaN(p.Y) && !math.IsInf(p.X, 0) && !math.IsInf(p.Y, 0)
}

func validBox(b Box) bool {
	end := b.Min.Add(b.Size)
	return finitePoint(b.Min) && finitePoint(end) && end.X > b.Min.X && end.Y > b.Min.Y
}

// Include both cells at an exact boundary, even for zero-width rays.
func cellRange(lo, hi, origin, size float64, count int) (int, int) {
	first := math.Floor((lo-origin)/size) - 1
	last := math.Floor((hi-origin)/size) + 2
	return int(max(0, min(first, float64(count)))), int(max(0, min(last, float64(count))))
}

func (s Space2D) visit(b Box, delta Point, mask uint32, visit func(Hit2D)) {
	if mask == 0 {
		return
	}
	for _, c := range s.Solids {
		if mask&c.Layer != 0 && validBox(c.Bounds) {
			visit(Hit2D{Collider: c, TileLayer: -1})
		}
	}
	lo := b.Min.Add(Point{min(0, delta.X), min(0, delta.Y)})
	hi := b.Min.Add(b.Size).Add(Point{max(0, delta.X), max(0, delta.Y)})
	for i, l := range s.Tiles {
		if !l.Map.Valid() || !validBox(Box{l.Origin, l.CellSize}) {
			continue
		}
		x0, x1 := cellRange(lo.X, hi.X, l.Origin.X, l.CellSize.X, l.Map.Cols)
		y0, y1 := cellRange(lo.Y, hi.Y, l.Origin.Y, l.CellSize.Y, l.Map.Rows)
		l.Map.Visit(image.Rect(x0, y0, x1, y1), func(x, y, t int) {
			if layer := l.Layers[t]; layer&mask != 0 {
				p := l.Origin.Add(Point{float64(x) * l.CellSize.X, float64(y) * l.CellSize.Y})
				c := Collider2D{Bounds: Box{p, l.CellSize}, Layer: layer}
				if validBox(c.Bounds) {
					visit(Hit2D{Collider: c, TileLayer: i, Cell: image.Pt(x, y)})
				}
			}
		})
	}
}

// Raycast returns the closest surface entered along the segment. Starting
// inside a solid returns a hit with zero normal. Grazing an edge is a miss.
func (s Space2D) Raycast(from, to Point, mask uint32) (Hit2D, bool) {
	d := Point{to.X - from.X, to.Y - from.Y}
	if !finitePoint(from) || !finitePoint(d) {
		return Hit2D{}, false
	}
	return s.cast(Box{Min: from}, d, mask)
}

// Sweep casts a box along a displacement, with the same contact rules as Raycast.
func (s Space2D) Sweep(b Box, delta Point, mask uint32) (Hit2D, bool) {
	if !validBox(b) || !finitePoint(delta) || !finitePoint(b.Min.Add(delta).Add(b.Size)) {
		return Hit2D{}, false
	}
	return s.cast(b, delta, mask)
}

// Cast the origin against each rectangle expanded by the moving box.
// The two open time intervals must intersect, so sliding along a face
// cannot snag a shared edge between neighboring tiles.
func interval(p, d, lo, hi float64) (float64, float64) {
	if d == 0 {
		if lo < p && p < hi {
			return math.Inf(-1), math.Inf(1)
		}
		return math.Inf(1), math.Inf(-1)
	}
	a, b := (lo-p)/d, (hi-p)/d
	return min(a, b), max(a, b)
}

func (s Space2D) cast(b Box, d Point, mask uint32) (Hit2D, bool) {
	var best Hit2D
	bestRank := 0
	s.visit(b, d, mask, func(h Hit2D) {
		target := h.Collider.Bounds
		lo := Point{target.Min.X - b.Size.X, target.Min.Y - b.Size.Y}
		hi := target.Min.Add(target.Size)
		tx, endX := interval(b.Min.X, d.X, lo.X, hi.X)
		ty, endY := interval(b.Min.Y, d.Y, lo.Y, hi.Y)
		entry := max(tx, ty)
		t := max(0, entry)
		if t > 1 || t >= min(endX, endY) {
			return
		}
		// Prefer initial penetration, then a face over a simultaneous
		// corner. Otherwise keep the first collider in traversal order.
		rank := 2
		if entry < 0 {
			rank = 3
		} else if tx == ty {
			rank = 1
		}
		if bestRank != 0 && (t > best.Fraction || t == best.Fraction && rank <= bestRank) {
			return
		}
		h.Fraction = t
		h.Position = b.Min.Add(Point{d.X * t, d.Y * t})
		if entry >= 0 {
			if tx > ty {
				h.Normal.X = -math.Copysign(1, d.X)
				h.Position.X = lo.X
				if d.X < 0 {
					h.Position.X = hi.X
				}
			} else {
				h.Normal.Y = -math.Copysign(1, d.Y)
				h.Position.Y = lo.Y
				if d.Y < 0 {
					h.Position.Y = hi.Y
				}
			}
		}
		best, bestRank = h, rank
	})
	return best, bestRank != 0
}

// CharacterBody2D is a script-driven box. Positive Y is down. Set velocity
// in world units per second, including any gravity, before each fixed step.
type CharacterBody2D struct {
	Bounds                     Box
	Velocity                   Point
	Mask                       uint32
	OnFloor, OnWall, OnCeiling bool
}

// MoveAndSlide sweeps first, then slides the remaining time along the hit
// face. Each hit cancels one velocity component, so at most two are needed.
// Contact flags describe the final pose, including resting contact. An
// invalid step or initial penetration leaves the body unchanged.
func (b *CharacterBody2D) MoveAndSlide(s Space2D, dt time.Duration) error {
	if dt <= 0 || dt > time.Second/10 || !validBox(b.Bounds) || !finitePoint(b.Velocity) {
		return errors.New("game: invalid character step")
	}
	next := *b
	d := Point{b.Velocity.X * dt.Seconds(), b.Velocity.Y * dt.Seconds()}
	if !validBox(Box{b.Bounds.Min.Add(d), b.Bounds.Size}) {
		return errors.New("game: invalid character destination")
	}
	for range 2 {
		h, ok := s.cast(next.Bounds, d, b.Mask)
		if !ok {
			next.Bounds.Min = next.Bounds.Min.Add(d)
			break
		}
		if h.Normal == (Point{}) {
			return errors.New("game: character overlaps a solid")
		}
		next.Bounds.Min = h.Position
		if h.Normal.X != 0 {
			next.Velocity.X = 0
			d = Point{Y: d.Y * (1 - h.Fraction)}
		} else {
			next.Velocity.Y = 0
			d = Point{X: d.X * (1 - h.Fraction)}
		}
		if d == (Point{}) {
			break
		}
	}
	next.OnFloor, next.OnWall, next.OnCeiling = false, false, false
	p := next.Bounds.Min
	s.visit(next.Bounds, Point{}, b.Mask, func(h Hit2D) {
		c := h.Collider.Bounds
		lo := Point{c.Min.X - b.Bounds.Size.X, c.Min.Y - b.Bounds.Size.Y}
		hi := c.Min.Add(c.Size)
		if lo.X < p.X && p.X < hi.X {
			next.OnFloor = next.OnFloor || p.Y == lo.Y
			next.OnCeiling = next.OnCeiling || p.Y == hi.Y
		}
		if lo.Y < p.Y && p.Y < hi.Y {
			next.OnWall = next.OnWall || p.X == lo.X || p.X == hi.X
		}
	})
	*b = next
	return nil
}
