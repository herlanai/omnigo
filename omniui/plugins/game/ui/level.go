package gameui

import (
	"encoding/json"
	"errors"
	"math"

	"github.com/herlanai/omnigo/omniui/plugins/game"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

// Level saves placements in the order of Scene.Bounds. Meshes and sprite
// sheets are owned by the application and are not copied to JSON.
type Level struct {
	Scene *SceneEditor
	Tiles *MapEditor
}
type layout struct {
	Version int
	Objects []s.Transform
	Map     json.RawMessage
}

var errLayout = errors.New("gameui: incompatible level or invalid placement")

func (l Level) ready() bool {
	return l.Scene != nil && l.Scene.World != nil && len(l.Scene.Bounds) <= len(l.Scene.World.Objects) && l.Tiles != nil && l.Tiles.Map.Valid() && !l.Scene.dragging && !l.Tiles.painting
}
func (l Level) Encode() ([]byte, error) {
	if !l.ready() {
		return nil, errLayout
	}
	data, err := json.Marshal(l.Tiles.Map)
	if err != nil {
		return nil, err
	}
	out := layout{Version: 1, Map: data}
	for i := range l.Scene.Bounds {
		out.Objects = append(out.Objects, l.Scene.World.Objects[i].Transform)
	}
	return json.Marshal(out)
}

// Restore requires the same map dimensions and object count. All validation
// happens before replacing map cells or object transforms.
func (l Level) Restore(data []byte) error {
	var x layout
	if !l.ready() || len(data) > 24<<20 || json.Unmarshal(data, &x) != nil || x.Version != 1 || len(x.Objects) != len(l.Scene.Bounds) {
		return errLayout
	}
	m, err := game.DecodeMap(x.Map, l.Tiles.Sheet)
	if err != nil {
		return err
	}
	if m.Cols != l.Tiles.Map.Cols || m.Rows != l.Tiles.Map.Rows {
		return errLayout
	}
	for _, tr := range x.Objects {
		for _, v := range []s.Vec3{tr.X, tr.Y, tr.Z, tr.Origin} {
			if v.Dot(v) > 1e24 {
				return errLayout
			}
		}
		if math.Abs(tr.X.Cross(tr.Y).Dot(tr.Z)) < 1e-12 {
			return errLayout
		}
	}
	for i, t := range x.Objects {
		l.Scene.World.Objects[i].Transform = t
	}
	copy(l.Tiles.Map.Tiles, m.Tiles)
	l.Tiles.history = nil
	return nil
}
