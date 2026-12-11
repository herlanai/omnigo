// Package gameui provides game controls for OmniGo's Go window layouts.
package gameui

import (
	"errors"
	"image"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

// Viewer owns a fitted, flat-shaded CPU preview. Retain one per control
// across View calls. All methods run on the UI goroutine.
type Viewer struct {
	renderer         s.Renderer
	triangles        []s.Triangle
	frame            *image.NRGBA
	yaw, pitch, zoom float64
	lastX, lastY     float64
	dragging         bool
}

// SetMesh fits the visible geometry to a unit sphere. Use nil to clear.
// Shading affects only this preview, never the shared mesh.
func (v *Viewer) SetMesh(m *s.Mesh) error {
	if m == nil {
		*v = Viewer{}
		return nil
	}
	if m.FaceCount() == 0 || m.FaceCount() > 1000000 {
		return errors.New("gameui: invalid triangle count")
	}
	tris := m.AppendTo(nil, s.Identity())
	lo, hi := tris[0].A, tris[0].A
	for _, t := range tris {
		for _, p := range [3]s.Vec3{t.A, t.B, t.C} {
			lo = s.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
			hi = s.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
	}
	mid := lo.Scale(.5).Add(hi.Scale(.5))
	d := hi.Sub(mid)
	radius := math.Hypot(d.X, math.Hypot(d.Y, d.Z))
	if radius == 0 || math.IsInf(radius, 0) || math.IsInf(1/radius, 0) {
		return errors.New("gameui: invalid mesh extent")
	}
	light := s.Vec3{X: -.36, Y: .8, Z: .48}
	for i := range tris {
		t := &tris[i]
		t.A = t.A.Sub(mid).Scale(1 / radius)
		t.B = t.B.Sub(mid).Scale(1 / radius)
		t.C = t.C.Sub(mid).Scale(1 / radius)
		n := t.B.Sub(t.A).Cross(t.C.Sub(t.A))
		intensity := .38 + .62*math.Abs(n.Dot(light))/max(1e-20, math.Sqrt(n.Dot(n)))
		c := &t.Color
		c.R = uint8(float64(c.R) * intensity)
		c.G = uint8(float64(c.G) * intensity)
		c.B = uint8(float64(c.B) * intensity)
	}
	v.triangles = tris
	v.Reset()
	return nil
}
func (v *Viewer) Reset() { v.yaw = 0; v.pitch = 0; v.zoom = 1; v.dragging = false; v.frame = nil }

// Orbit changes the viewing angles in radians.
func (v *Viewer) Orbit(dx, dy float64) {
	if math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
		return
	}
	v.yaw = math.Remainder(v.yaw+dx, 2*math.Pi)
	v.pitch = max(-1.54, min(1.54, v.pitch+dy))
	v.frame = nil
}

// Zoom multiplies the current magnification.
func (v *Viewer) Zoom(factor float64) {
	if factor > 0 {
		v.zoom = max(.25, min(4, v.zoom*factor))
		v.frame = nil
	}
}
func (v *Viewer) preview(w, h int) (*image.NRGBA, error) {
	if v.frame != nil && v.frame.Rect.Dx() == w && v.frame.Rect.Dy() == h {
		return v.frame, nil
	}
	cam := s.DefaultCamera()
	sy, cy := math.Sincos(v.yaw)
	sp, cp := math.Sincos(v.pitch)
	cam.Position = s.Vec3{X: sy * cp, Y: sp, Z: cy * cp}.Scale(2.2)
	cam.FOV = 2 * math.Atan(.56*max(1, float64(h)/float64(w))/v.zoom)
	img, _, err := v.renderer.Render(s.Scene{Triangles: v.triangles}, cam, w, h)
	if err == nil {
		v.frame = img
	}
	return img, err
}

// View supports drag, arrow keys, PageUp/PageDown zoom and Home reset.
func (v *Viewer) View(id, label string) *ui.Element {
	return ui.Canvas(id, label, func(p *ui.Painter, r ui.Rect) {
		if r.W < 1 || r.H < 1 {
			return
		}
		p.Fill(r, p.Theme().Muted, 8)
		if len(v.triangles) == 0 {
			return
		}
		scale := min(1, 1024/r.W, 1024/r.H)
		img, err := v.preview(max(1, int(r.W*scale)), max(1, int(r.H*scale)))
		if err != nil {
			p.Text(r.X+8, r.Y+22, err.Error(), p.Theme().Danger)
			return
		}
		p.Image(r, img, 8)
	}).Height(260).OnPointer(func(e ui.PointerEvent, r ui.Rect) {
		switch e.Kind {
		case "down":
			v.dragging = true
		case "move":
			if v.dragging {
				v.Orbit((v.lastX-e.X)*.012, (e.Y-v.lastY)*.012)
			}
		case "up", "cancel":
			v.dragging = false
		}
		v.lastX, v.lastY = e.X, e.Y
	}).OnKey(func(e ui.KeyEvent) bool {
		if e.Up || e.Ctrl || e.Alt || e.Command {
			return false
		}
		switch e.Key {
		case "Left":
			v.Orbit(-.15, 0)
		case "Right":
			v.Orbit(.15, 0)
		case "Up":
			v.Orbit(0, .15)
		case "Down":
			v.Orbit(0, -.15)
		case "PageUp":
			v.Zoom(1.2)
		case "PageDown":
			v.Zoom(1 / 1.2)
		case "Home":
			v.Reset()
		default:
			return false
		}
		return true
	})
}
