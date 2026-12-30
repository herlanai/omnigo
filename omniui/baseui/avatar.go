package baseui

import (
	"image"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
)

// Avatar takes an owned image snapshot. Nil or empty images use up to two
// initials. Images are cropped to a circle; no network or file IO is performed.
func Avatar(id, name string, source image.Image) *Element {
	var snapshot *image.RGBA
	if source != nil && !source.Bounds().Empty() {
		b := source.Bounds()
		if b.Dx() > 4096 || b.Dy() > 4096 {
			panic("baseui: avatar image exceeds 4096 pixels")
		}
		snapshot = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(snapshot, snapshot.Bounds(), source, b.Min, draw.Src)
	}
	initials := ""
	words := strings.Fields(name)
	for _, w := range words {
		r, _ := utf8.DecodeRuneInString(w)
		initials += strings.ToUpper(string(r))
		if utf8.RuneCountInString(initials) >= 2 {
			break
		}
	}
	return Canvas(id, name, func(p *Painter, r Rect) {
		side := min(r.W, r.H)
		if side <= 0 {
			return
		}
		r = Rect{r.X + (r.W-side)/2, r.Y + (r.H-side)/2, side, side}
		p.Fill(r, p.theme.Muted, side/2)
		if snapshot == nil {
			avatarText(p, r, initials)
			return
		}
		if p.batch != nil {
			p.batch.bitmap(snapshot, r, p.clip, p.scale, side/2, true)
			return
		}
		// Nearest-neighbor sampling preserves image alpha and logical clipping.
		scale := p.scale
		if scale == 0 {
			scale = 1
		}
		b := snapshot.Bounds()
		crop := float64(min(b.Dx(), b.Dy()))
		ox, oy := (float64(b.Dx())-crop)/2, (float64(b.Dy())-crop)/2
		area := intersect(r, p.clip)
		for y := max(p.image.Rect.Min.Y, int(math.Floor(area.Y*scale))); y < min(p.image.Rect.Max.Y, int(math.Ceil((area.Y+area.H)*scale))); y++ {
			for x := max(p.image.Rect.Min.X, int(math.Floor(area.X*scale))); x < min(p.image.Rect.Max.X, int(math.Ceil((area.X+area.W)*scale))); x++ {
				px, py := (float64(x)+.5)/scale, (float64(y)+.5)/scale
				coverage := max(0, min(1, .5-roundedDistance(r, side/2, px, py)*scale))
				coverage *= max(0, min(float64(x+1), (p.clip.X+p.clip.W)*scale)-max(float64(x), p.clip.X*scale)) * max(0, min(float64(y+1), (p.clip.Y+p.clip.H)*scale)-max(float64(y), p.clip.Y*scale))
				sx, sy := max(0, min(b.Dx()-1, int(ox+(px-r.X)/side*crop))), max(0, min(b.Dy()-1, int(oy+(py-r.Y)/side*crop)))
				c := snapshot.RGBAAt(sx, sy)
				alpha := float64(c.A) / 255 * coverage
				at := p.image.PixOffset(x, y)
				for i, v := range []uint8{c.R, c.G, c.B} {
					p.image.Pix[at+i] = uint8(math.Round(float64(v)*coverage + float64(p.image.Pix[at+i])*(1-alpha)))
				}
				p.image.Pix[at+3] = uint8(math.Round(255*alpha + float64(p.image.Pix[at+3])*(1-alpha)))
			}
		}
	}).Width(32).Height(32)
}

// Center the actual ink, including bearings, on the physical pixel grid.
func avatarText(p *Painter, r Rect, text string) {
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	ink, _ := font.BoundString(p.face, text)
	x := r.X + r.W/2 - float64(ink.Min.X+ink.Max.X)/(128*scale)
	y := r.Y + r.H/2 - float64(ink.Min.Y+ink.Max.Y)/(128*scale)
	p.Text(x, y, text, p.theme.Text)
}

// AvatarMember supplies an optional local image and accessible name.
type AvatarMember struct {
	Name  string
	Image image.Image
}

// AvatarGroup shows up to limit members and an overflow count. Only visible
// images are snapshotted. A zero limit shows every member.
func AvatarGroup(id string, limit int, members ...AvatarMember) *Element {
	if limit < 0 {
		panic("baseui: negative avatar limit")
	}
	count := len(members)
	if limit > 0 {
		count = min(count, limit)
	}
	children := make([]*Element, 0, count+1)
	add := func(e *Element) {
		paint := e.paint
		e.paint = func(p *Painter, r Rect) {
			p.Fill(r, p.theme.Surface, r.H/2)
			paint(p, r.inset(2))
		}
		children = append(children, e.Width(36).Height(36).BoxLayout(BoxLayout{Absolute: true, Left: float64(len(children)) * 29}))
	}
	for i, m := range members[:count] {
		add(Avatar(id+"/"+strconv.Itoa(i), m.Name, m.Image).FontSize(12).FontWeight(500))
	}
	if remaining := len(members) - count; remaining > 0 {
		text := "+" + strconv.Itoa(remaining)
		if remaining > 99 {
			text = "99+"
		}
		add(Canvas(id+"/more", strconv.Itoa(remaining)+" more", func(p *Painter, r Rect) {
			p.Fill(r, p.theme.Muted, r.H/2)
			avatarText(p, r, text)
		}).FontSize(12))
	}
	width := 0.
	if len(children) > 0 {
		width = 36 + 29*float64(len(children)-1)
	}
	return Row(id, children...).Width(width).Height(36).Role("group").Label(strconv.Itoa(len(members)) + " members")
}
