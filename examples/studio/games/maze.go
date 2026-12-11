package games

import (
	"fmt"
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

func maze() Session {
	level := []string{"#######", "#.....#", "#.###.#", "#...#.#", "###.#.#", "#...#E#", "#######"}
	scene := scene3d.Scene{Background: color.NRGBA{20, 30, 51, 255}}
	quad := func(a, b, c, d scene3d.Vec3, tint color.NRGBA) {
		scene.Triangles = append(scene.Triangles, scene3d.Triangle{A: a, B: b, C: c, Color: tint}, scene3d.Triangle{A: a, B: c, C: d, Color: tint})
	}
	for z, row := range level {
		for x, tile := range row {
			p := scene3d.Vec3{X: float64(x), Z: float64(z)}
			a := p.Add(scene3d.Vec3{X: 1})
			b := p.Add(scene3d.Vec3{X: 1, Z: 1})
			c := p.Add(scene3d.Vec3{Z: 1})
			up := scene3d.Vec3{Y: 1.25}
			if tile == '#' {
				for i, edge := range [][2]scene3d.Vec3{{p, a}, {a, b}, {b, c}, {c, p}} {
					nx := x + []int{0, 1, 0, -1}[i]
					nz := z + []int{-1, 0, 1, 0}[i]
					if nx < 0 || nz < 0 || nz >= len(level) || nx >= len(row) || level[nz][nx] == '#' {
						continue
					}
					v := uint8(62 + (x+z)%3*8 + i%2*31)
					quad(edge[0], edge[1], edge[1].Add(up), edge[0].Add(up), color.NRGBA{36, 47, 64, 255})
					dir := edge[1].Sub(edge[0])
					offset := scene3d.Vec3{X: float64(nx-x) * .002, Z: float64(nz-z) * .002}
					face := func(l, r, y, h float64, tint color.NRGBA) {
						a := edge[0].Add(dir.Scale(l)).Add(offset)
						a.Y = y
						b := a.Add(dir.Scale(r - l))
						lift := scene3d.Vec3{Y: h}
						quad(a, b, b.Add(lift), a.Add(lift), tint)
					}
					for course := range 5 {
						for brick := -1; brick < 2; brick++ {
							left := float64(brick)*.5 + float64(course%2)*.25
							l, r := max(.008, left+.009), min(.992, left+.49)
							if l >= r {
								continue
							}
							shade := v + uint8((course+brick+2)%3*5)
							face(l, r, float64(course)*.25+.01, .23, color.NRGBA{shade, shade + 14, shade + 27, 255})
						}
					}
					if (x+z+i)%3 == 0 {
						offset = offset.Scale(3)
						face(.45, .55, .52, .25, color.NRGBA{92, 52, 35, 255})
						offset = offset.Scale(2)
						face(.43, .57, .72, .13, color.NRGBA{239, 143, 51, 255})
						offset = offset.Scale(2)
						face(.48, .53, .77, .11, color.NRGBA{255, 226, 117, 255})
					}
				}
			} else {
				v := uint8(48 + (x+z)%2*12)
				tint := color.NRGBA{v, v + 6, v + 10, 255}
				if tile == 'E' {
					tint = color.NRGBA{240, 177, 69, 255}
				}
				quad(p, a, b, c, tint)
			}
		}
	}
	x, z, dir, steps := 1, 1, 0, 0
	dx := [4]int{1, 0, -1, 0}
	dz := [4]int{0, 1, 0, -1}
	advance := func() {
		nx, nz := x+dx[dir], z+dz[dir]
		if level[nz][nx] != '#' {
			x, z = nx, nz
			steps++
		}
	}
	var renderer scene3d.Renderer
	return func() *ui.Element {
		won := level[z][x] == 'E'
		status := fmt.Sprintf("朝向%s · 坐标 (%d, %d) · 已走 %d 步", []string{"东", "南", "西", "北"}[dir], x, z, steps)
		if won {
			status = "已抵达金色出口"
		}
		command := func(key string) bool {
			if won {
				return false
			}
			switch key {
			case "Left":
				dir = (dir + 3) % 4
			case "Right":
				dir = (dir + 1) % 4
			case "Up":
				advance()
			default:
				return false
			}
			return true
		}
		canvas := ui.Canvas("maze", "第一人称迷宫视野", func(p *ui.Painter, r ui.Rect) {
			camera := scene3d.DefaultCamera()
			camera.Position = scene3d.Vec3{X: float64(x) + .5, Y: .56, Z: float64(z) + .5}
			camera.Target = camera.Position.Add(scene3d.Vec3{X: float64(dx[dir]), Y: -.14, Z: float64(dz[dir])})
			scale := min(1, 640/max(1, r.W), 300/max(1, r.H))
			img, _, err := renderer.Render(scene, camera, max(1, int(r.W*scale)), max(1, int(r.H*scale)))
			if err == nil {
				p.Image(r, img, 8)
			}
		}).Height(245).OnKey(func(e ui.KeyEvent) bool { return !e.Up && command(e.Key) })
		return panel(status, canvas, ui.Row("actions", action("left", "左转", func() { command("Left") }), action("forward", "前进", func() { command("Up") }), action("right", "右转", func() { command("Right") })).Disabled(won).Gap(8))
	}
}
