package game

import (
	"encoding/json"
	"errors"
	"image"
)

// SpriteSheet indexes a regular grid in a shared immutable atlas.
type SpriteSheet struct {
	Atlas *image.NRGBA
	Cell  image.Point
}

func (s SpriteSheet) Count() int {
	if s.Atlas == nil || s.Cell.X <= 0 || s.Cell.Y <= 0 {
		return 0
	}
	return (s.Atlas.Rect.Dx() / s.Cell.X) * (s.Atlas.Rect.Dy() / s.Cell.Y)
}
func (s SpriteSheet) Region(index int) (image.Rectangle, bool) {
	if index < 0 || index >= s.Count() {
		return image.Rectangle{}, false
	}
	cols := s.Atlas.Rect.Dx() / s.Cell.X
	p := s.Atlas.Rect.Min.Add(image.Pt(index%cols*s.Cell.X, index/cols*s.Cell.Y))
	return image.Rectangle{Min: p, Max: p.Add(s.Cell)}, true
}

// TileMap stores row-major sheet indices. -1 denotes empty.
type TileMap struct {
	Cols, Rows int
	Tiles      []int
}

func NewTileMap(cols, rows int) (*TileMap, error) {
	if cols <= 0 || rows <= 0 || cols > 4096 || rows > 4096 || cols*rows > 1048576 {
		return nil, errors.New("game: invalid map dimensions")
	}
	m := &TileMap{cols, rows, make([]int, cols*rows)}
	for i := range m.Tiles {
		m.Tiles[i] = -1
	}
	return m, nil
}
func (m *TileMap) Valid() bool {
	return m != nil && m.Cols > 0 && m.Rows > 0 && m.Cols <= 4096 && m.Rows <= 4096 && len(m.Tiles) <= 1048576 && len(m.Tiles) == m.Rows*m.Cols
}
func (m *TileMap) At(x, y int) int {
	if !m.Valid() || x < 0 || x >= m.Cols || y < 0 || y >= m.Rows {
		return -1
	}
	return m.Tiles[y*m.Cols+x]
}
func (m *TileMap) Set(x, y, tile int) bool {
	if !m.Valid() || x < 0 || x >= m.Cols || y < 0 || y >= m.Rows || tile < -1 {
		return false
	}
	m.Tiles[y*m.Cols+x] = tile
	return true
}

// Visit culls tiles outside a half-open grid rectangle.
func (m *TileMap) Visit(area image.Rectangle, draw func(x, y, tile int)) {
	if !m.Valid() || draw == nil {
		return
	}
	area = area.Intersect(image.Rect(0, 0, m.Cols, m.Rows))
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if t := m.Tiles[y*m.Cols+x]; t >= 0 {
				draw(x, y, t)
			}
		}
	}
}
func DecodeMap(data []byte, sheet SpriteSheet) (*TileMap, error) {
	var m TileMap
	if len(data) > 16<<20 || json.Unmarshal(data, &m) != nil || !m.Valid() {
		return nil, errors.New("game: invalid map")
	}
	n := sheet.Count()
	for _, t := range m.Tiles {
		if t < -1 || t >= n {
			return nil, errors.New("game: invalid tile index")
		}
	}
	return &m, nil
}
