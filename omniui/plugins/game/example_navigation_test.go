package game_test

import (
	"fmt"
	"image"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/game"
)

func ExampleSpace2D() {
	const wall, player = 1, 2
	m, err := game.NewTileMap(5, 2)
	if err != nil {
		panic(err)
	}
	m.Set(2, 0, 0)
	unit := game.Point{X: 1, Y: 1}
	space := game.Space2D{Tiles: []game.TileLayer2D{{
		Map: m, CellSize: unit, Layers: map[int]uint32{0: wall},
	}}}
	body := game.CharacterBody2D{Bounds: game.Box{Size: unit}, Mask: wall}
	goal := game.Area2D{Bounds: game.Box{Min: game.Point{X: 4}, Size: unit}, Mask: player}
	var grid game.AStarGrid2D
	path := grid.FindPath(m, image.Pt(0, 0), image.Pt(4, 0), func(tile int) uint16 {
		if tile == 0 {
			return 0
		}
		return 1
	})
	fmt.Println(path)
	for i := 1; i < len(path); i++ {
		step := path[i].Sub(path[i-1])
		body.Velocity = game.Point{X: 20 * float64(step.X), Y: 20 * float64(step.Y)}
		if err := body.MoveAndSlide(space, 50*time.Millisecond); err != nil {
			panic(err)
		}
		entered, _ := goal.Update([]game.Collider2D{{ID: 42, Bounds: body.Bounds, Layer: player}})
		if len(entered) != 0 {
			fmt.Println("arrived", entered)
		}
	}
	// Output:
	// [(0,0) (1,0) (1,1) (2,1) (3,1) (4,1) (4,0)]
	// arrived [42]
}
