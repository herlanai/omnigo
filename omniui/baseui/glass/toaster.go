package glass

import (
	"fmt"
	"math"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// ToasterState uses ToastManager's UI clock. Add with the same ID to
// replace a pending notification with a result without changing its order.
type ToasterState struct {
	ui.ToastManager
	Expanded bool
	scroll   ui.ScrollState
	drag     string
	start    float64
}

// Toaster is a passive notification viewport. It never requests focus on
// arrival. Press the newest message to expand, or swipe a card to dismiss.
func Toaster(id string, s *ToasterState) *ui.Element {
	if s == nil {
		panic("glass: nil toaster state")
	}
	return ui.NotificationViewport(id, &s.ToastManager, func(cards []*ui.Element) []*ui.Element {
		n := len(cards)
		if n == 0 {
			s.Expanded = false
			s.drag = ""
			return nil
		}
		expand := func() {
			if n > 1 {
				s.Expanded = !s.Expanded
				s.scroll.Y = 0
			}
		}
		for i, card := range cards {
			key := strings.TrimPrefix(card.ID(), id+"/")
			card.CornerRadius(20).Padding(14).AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				if a.Kind != ui.CardKind {
					return paint(p, a)
				}
				a.Kind = ui.PopupKind
				return paint(p, a)
			}, true)
			card.OnActivate(expand).OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
				switch ev.Kind {
				case "down":
					s.drag, s.start = key, ev.X
				case "move":
					if s.drag == key {
						s.Offset(key, ev.X-s.start)
					}
				case "up", "cancel":
					if s.drag != key {
						return
					}
					s.drag = ""
					s.Offset(key, 0)
					if ev.Kind == "up" {
						dx := math.Abs(ev.X - s.start)
						if dx > r.W*.28 {
							s.Dismiss(key)
						} else if dx < 5 && r.Contains(ev.X, ev.Y) {
							expand()
						}
					}
				}
			})
			if i == n-1 && n > 1 && !s.Expanded {
				card.Description(fmt.Sprintf("%d notifications. Activate to expand.", n))
			}
		}
		newest := cards[n-1]
		if n == 1 {
			s.Expanded = false
			return []*ui.Element{newest}
		}
		if !s.Expanded {
			return []*ui.Element{
				Button(id+"/expand", fmt.Sprintf("%d notifications", n), expand).Height(28).FontSize(12).Width(154), newest,
			}
		}
		header := ui.Row(id+"/header", Button(id+"/collapse", "Show less", expand), Button(id+"/clear", "Clear all", func() { s.Clear(); s.Expanded = false })).Gap(6)
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			cards[i], cards[j] = cards[j], cards[i]
		}
		list := ui.ScrollArea(id+"/list", &s.scroll, cards...).Height(min(280, float64(n)*88)).Gap(8).OverlayScrollbars(true).AutoHideScrollbars(true)
		return []*ui.Element{header, list}
	}).Gap(6).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if !s.Expanded && s.Count() > 1 {
			r := a.Bounds
			for i := min(2, s.Count()-1); i > 0; i-- {
				pad := float64(i) * 9
				optics.Lens{Radius: 20, Bend: 7, Tint: tint(p.Theme().Surface, 130)}.Paint(p, ui.Rect{X: r.X + pad, Y: r.Y + 34 - float64(i)*4, W: r.W - 2*pad, H: r.H - 34})
			}
		}
		return true
	}, false)
}
