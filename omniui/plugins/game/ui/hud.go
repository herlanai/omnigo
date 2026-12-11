package gameui

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"image/color"
	"time"
)

func HealthBar(id string, current, maximum int) *ui.Element {
	maximum = max(1, maximum)
	current = max(0, min(current, maximum))
	label := fmt.Sprintf("HP %d / %d", current, maximum)
	return ui.Column(id, ui.Text(id+"/label", label), ui.Progress(id+"/bar", label, float64(current)/float64(maximum))).Gap(4)
}

type Skill struct {
	Name    string
	ReadyAt time.Duration
}

func SkillBar(id string, skills []Skill, now time.Duration, use func(int)) *ui.Element {
	var buttons []*ui.Element
	for i, s := range skills {
		label := s.Name
		if s.ReadyAt > now {
			label += fmt.Sprintf(" %.1fs", (s.ReadyAt - now).Seconds())
		}
		buttons = append(buttons, ui.Button(fmt.Sprintf("%s/%d", id, i), label, func() {
			if use != nil {
				use(i)
			}
		}).Disabled(use == nil || s.ReadyAt > now))
	}
	return ui.Row(id, buttons...).Gap(6)
}

type Item struct {
	Name, Slot string
	Count      int
}

// Equipment holds one item per named slot. Equip swaps the previous
// item back into the bag and splits a stack when needed.
type Inventory struct {
	Bag       []Item
	Equipment map[string]Item
}

func (b *Inventory) Equip(i int) bool {
	if i < 0 || i >= len(b.Bag) {
		return false
	}
	item := b.Bag[i]
	if item.Slot == "" || item.Count <= 0 {
		return false
	}
	if b.Equipment == nil {
		b.Equipment = make(map[string]Item)
	}
	old, exists := b.Equipment[item.Slot]
	b.Bag[i].Count--
	if b.Bag[i].Count == 0 {
		b.Bag = append(b.Bag[:i], b.Bag[i+1:]...)
	}
	item.Count = 1
	b.Equipment[item.Slot] = item
	if exists {
		b.Bag = append(b.Bag, old)
	}
	return true
}
func (b *Inventory) Unequip(slot string) {
	if item, ok := b.Equipment[slot]; ok {
		delete(b.Equipment, slot)
		b.Bag = append(b.Bag, item)
	}
}
func (b *Inventory) Backpack(id string) *ui.Element {
	var rows []*ui.Element
	for i, item := range b.Bag {
		rows = append(rows, ui.Button(fmt.Sprintf("%s/%d", id, i), fmt.Sprintf("%s ×%d", item.Name, item.Count), func() { b.Equip(i) }).Disabled(item.Slot == "" || item.Count <= 0))
	}
	return ui.Column(id, rows...).Gap(4)
}
func (b *Inventory) EquipmentBar(id string, slots []string) *ui.Element {
	var buttons []*ui.Element
	for i, slot := range slots {
		item, ok := b.Equipment[slot]
		buttons = append(buttons, ui.Button(fmt.Sprintf("%s/%d", id, i), slot+" "+item.Name, func() { b.Unequip(slot) }).Disabled(!ok))
	}
	return ui.Row(id, buttons...).Gap(4)
}

type Marker struct {
	Position game.Point
	Color    color.NRGBA
}

func MiniMap(id, label string, world game.Box, markers []Marker) *ui.Element {
	return ui.Canvas(id, label, func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, p.Theme().Muted, 6)
		if world.Size.X <= 0 || world.Size.Y <= 0 {
			return
		}
		for _, m := range markers {
			x, y := (m.Position.X-world.Min.X)/world.Size.X, (m.Position.Y-world.Min.Y)/world.Size.Y
			if x >= 0 && x <= 1 && y >= 0 && y <= 1 {
				p.Fill(ui.Rect{X: r.X + 4 + x*(r.W-8) - 3, Y: r.Y + 4 + y*(r.H-8) - 3, W: 6, H: 6}, m.Color, 3)
			}
		}
	}).Width(160).Height(100)
}
func DrawEffects(p *ui.Painter, origin game.Point, particles *game.Particles, trail *game.Trail, tint color.NRGBA) {
	if trail != nil {
		trail.Segments(func(a, b game.Point, k float64) {
			c := tint
			c.A = uint8(k * float64(c.A))
			p.Line(origin.X+a.X, origin.Y+a.Y, origin.X+b.X, origin.Y+b.Y, 4*k, c)
		})
	}
	if particles != nil {
		for _, v := range particles.Live() {
			r := v.Radius
			p.Fill(ui.Rect{X: origin.X + v.Position.X - r, Y: origin.Y + v.Position.Y - r, W: 2 * r, H: 2 * r}, v.Color, r)
		}
	}
}
func Profile(id string, p *game.Profiler, budget time.Duration) *ui.Element {
	r := p.Report(budget)
	return ui.Text(id, fmt.Sprintf("Update %.2f ms   Render %.2f ms   P95 %.2f ms   Over %d/%d   Triangles %d", r.Mean.Update.Seconds()*1000, r.Mean.Render.Seconds()*1000, r.P95.Seconds()*1000, r.OverBudget, r.Frames, r.Mean.Triangles)).Wrap(true)
}

// AssetList shows the currently loaded resources in stable name order.
func AssetList[T any](id string, assets *game.Assets[T], selectAsset func(string)) *ui.Element {
	var rows []*ui.Element
	for i, name := range assets.Names() {
		rows = append(rows, ui.Button(fmt.Sprintf("%s/%d", id, i), name, func() {
			if selectAsset != nil {
				selectAsset(name)
			}
		}).Disabled(selectAsset == nil))
	}
	return ui.Column(id, rows...).Gap(4)
}
