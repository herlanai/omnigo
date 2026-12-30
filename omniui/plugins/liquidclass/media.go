package liquidclass

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// MediaState is owned by the UI goroutine. With ExternalClock set, the host
// supplies Position and Playing from a media engine and requests redraws.
// Otherwise the visible player advances on Surface time. OnChange reports
// user actions and the end of playback, not individual frame ticks.
type MediaState struct {
	Duration, Position             time.Duration
	Playing, Muted, Loop, Captions bool
	Volume, Rate                   float64 // 0..1 and .25..4. Zero rate defaults to normal speed.
	ExternalClock                  bool
	OnChange                       func()
	previous                       time.Duration
	running                        bool
	speeds                         ui.MenuState
}

type AudioOptions struct {
	Title, Artist string
	Cover         image.Image
	Waveform      []float64 // regularly spaced peak amplitudes, clamped to 0..1
}

type VideoOptions struct {
	Title  string
	Height float64 // picture height, default 236 DIP, minimum 160 DIP
	// DrawFrame draws an already available frame. Do not block, perform I/O
	// or retain the painter. Use a 26 DIP radius for edge-to-edge images.
	// Captions and fullscreen are optional.
	DrawFrame    func(*ui.Painter, ui.Rect, time.Duration)
	CaptionAt    func(time.Duration) string
	OnFullscreen func()
}

func (s *MediaState) normalize() {
	if s == nil || s.Duration < 0 {
		panic("liquidclass: invalid media state")
	}
	s.Position = max(0, min(s.Duration, s.Position))
	if s.Duration == 0 {
		s.Playing = false
	}
	if s.Rate == 0 || math.IsNaN(s.Rate) {
		s.Rate = 1
	}
	s.Rate = max(.25, min(s.Rate, 4))
	s.Volume = max(0, min(1, chartNumber(s.Volume)))
}

func (s *MediaState) changed() {
	if s.OnChange != nil {
		s.OnChange()
	}
}

func (s *MediaState) seek(at time.Duration) {
	s.Position = max(0, min(at, s.Duration))
	s.changed()
}

func (s *MediaState) toggle() {
	if s.Duration == 0 {
		return
	}
	if !s.Playing && s.Position >= s.Duration {
		s.Position = 0
	}
	s.Playing = !s.Playing
	s.running = false
	s.changed()
}

func (s *MediaState) observe(now time.Duration, active, reduced bool) {
	if !active || s.ExternalClock || !s.Playing || s.Duration <= 0 {
		s.running = false
		return
	}
	dt := now - s.previous
	wasRunning := s.running
	s.previous, s.running = now, true
	if !wasRunning || dt <= 0 {
		return
	}
	delta := float64(dt) * s.Rate
	if delta < float64(s.Duration-s.Position) {
		s.Position += time.Duration(delta)
	} else if s.Loop {
		s.Position = time.Duration(math.Mod(delta-float64(s.Duration-s.Position), float64(s.Duration)))
	} else {
		s.Playing, s.running, s.Position = false, false, s.Duration
		s.changed()
	}
}

func (s *MediaState) player(id, title string, children ...*ui.Element) *ui.Element {
	active := func() bool { return s.Playing && !s.ExternalClock }
	return Card(id, children...).Label(title).Gap(8).Padding(20).CornerRadius(26).
		ObserveFrame(s.observe).AnimateWhile(active).WakeAfter(func(time.Duration) time.Duration {
		if active() {
			return 100 * time.Millisecond
		}
		return 0
	})
}

func mediaClock(d time.Duration) string {
	seconds := int64(d / time.Second)
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func mediaIcon(id, label, icon string, action func()) *ui.Element {
	return IconButton(id, label, lucide.Must(icon), action).Variant(ui.Ghost).Width(34).Height(34)
}

var mediaPlay = icon.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path fill="currentColor" d="M5 4 Q5 1.7 7.2 3 L21 10.9 Q22.7 12 21 13.1 L7.2 21 Q5 22.3 5 20Z"/></svg>`))

func mediaPlayFace(p *ui.Painter, r ui.Rect, pressed bool) {
	f := finish{fill: milk(p.Theme()), radius: r.W / 2, light: .5, shadow: 4}
	if pressed {
		f.shadow = 1
	}
	f.draw(p, r)
	p.ShadeRounded(r, r.W/2, func(u, v, _ float64) color.NRGBA {
		blue := .68 * max(0, 1-math.Hypot((u-.78)/.58, (v-.2)/.5))
		rose := .48 * max(0, 1-math.Hypot((u-.36)/.65, (v-.95)/.5))
		if blue+rose == 0 {
			return color.NRGBA{}
		}
		return alpha(mix(rgb(0x69baff), rgb(0xffa6a9), rose/(blue+rose)), uint8((blue+rose)*255))
	})
}

func (s *MediaState) playButton(id string, large bool) *ui.Element {
	name, source := "Play", ui.IconSource(mediaPlay)
	if s.Playing {
		name, source = "Pause", lucide.Must("pause")
	}
	button := IconButton(id+"/play", name, source, s.toggle).Variant(ui.Ghost).Width(34).Height(34).Disabled(s.Duration == 0)
	if large {
		button.Width(50).Height(50).Variant(ui.Outline).CornerRadius(25).ButtonIcon(source, 24, 0).
			WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				mediaPlayFace(p, a.Bounds, a.Pressed)
				return true
			}, false)
	}
	return button
}

func mediaRail(p *ui.Painter, a ui.SurfaceAppearance) bool {
	r := a.Bounds
	if a.Part == ui.SurfaceThumb {
		capFace(p, centerCap(r.X+r.W/2, r.Y+r.H/2, 14, 14), a.Disabled, a.Pressure)
		return true
	}
	r.Y += (r.H - 4) / 2
	r.H = 4
	col := p.Theme().Text
	if a.Disabled || a.Part == ui.SurfaceTrack {
		col.A = 60
	}
	p.Fill(r, col, 2)
	return true
}

func (s *MediaState) seekSlider(id string) *ui.Element {
	duration := max(time.Millisecond, s.Duration)
	return Slider(id+"/seek", "Playback position", s.Position.Seconds(), 0, duration.Seconds(), .001, func(v float64) {
		if v >= duration.Seconds() {
			s.seek(s.Duration)
			return
		}
		s.seek(time.Duration(v * float64(time.Second)))
	}).Disabled(s.Duration == 0).Height(28).WithSurfacePainter(mediaRail, false).OnKey(func(e ui.KeyEvent) bool {
		switch e.Key {
		case "Left", "Down":
			s.seek(s.Position - 5*time.Second)
		case "Right", "Up":
			s.seek(s.Position + min(s.Duration-s.Position, 5*time.Second))
		default:
			return false
		}
		return true
	})
}

func (s *MediaState) timeline(id string, wave []float64) *ui.Element {
	slider := s.seekSlider(id)
	if len(wave) > 0 {
		duration := max(time.Millisecond, s.Duration)
		peaks := slices.Clone(wave)
		slider.Height(38).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			if a.Part == ui.SurfaceThumb {
				thumb := centerCap(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2, 4, 38)
				p.RaisedShadow(thumb, 2, 2, 1, 42)
				p.Fill(thumb, alpha(p.Theme().Text, 185), 2)
			}
			if a.Part != ui.SurfaceTrack {
				return true
			}
			r := a.Bounds
			center := r.Y + r.H/2
			count := min(len(peaks), max(1, int(r.W/3)))
			dx := r.W / float64(count)
			for i := 0; i < count; i++ {
				amp := peaks[i*len(peaks)/count]
				h := max(3, min(38, chartNumber(amp)*38))
				ink := p.Theme().Text
				if a.Disabled || (float64(i)+.5)/float64(count) > float64(s.Position)/float64(duration) {
					ink.A = 95
				}
				w := min(6, dx*.68)
				p.Fill(ui.Rect{X: r.X + (float64(i)+.5)*dx - w/2, Y: center - h/2, W: w, H: h}, ink, w/2)
			}
			return true
		}, false)
	}
	clock := ui.Canvas(id+"/clock", mediaClock(s.Position)+" / "+mediaClock(s.Duration), func(p *ui.Painter, r ui.Rect) {
		p.WithFont(12, 500, func(q *ui.Painter) {
			end := mediaClock(s.Duration)
			q.Text(r.X+10, r.Y+13, mediaClock(s.Position), q.Theme().MutedText)
			q.Text(r.X+r.W-10-q.TextWidth(end), r.Y+13, end, q.Theme().MutedText)
		})
	}).Height(18)
	return ui.Column(id+"/timeline", slider, clock).Gap(8)
}

func (s *MediaState) volume(id string) *ui.Element {
	icon, name := "volume-2", "Mute"
	volume := s.Volume
	if s.Muted || volume == 0 {
		icon, name, volume = "volume-x", "Unmute", 0
	}
	mute := mediaIcon(id+"/mute", name, icon, func() {
		if s.Volume == 0 {
			s.Volume, s.Muted = 1, false
		} else {
			s.Muted = !s.Muted
		}
		s.changed()
	}).Checked(s.Muted)
	slider := Slider(id+"/volume", "Volume", volume, 0, 1, .01, func(v float64) {
		s.Volume, s.Muted = v, false
		s.changed()
	}).Grow(1).Height(32).WithSurfacePainter(mediaRail, false)
	return mediaRow(id+"/sound", mute, slider).Grow(1)
}

func (s *MediaState) rate(id string) *ui.Element {
	current := fmt.Sprintf("%g×", s.Rate)
	trigger := Button(id+"/rate", current, nil).Width(44).Height(34).
		FontSize(12).ButtonPadding(4).Variant(ui.Ghost).Label("Playback speed " + current)
	var items []ui.MenuItem
	for _, speed := range []float64{.5, .75, 1, 1.25, 1.5, 2} {
		label := fmt.Sprintf("%g×", speed)
		items = append(items, ui.MenuItem{ID: label, Label: label, Radio: &current, Action: func() {
			s.Rate = speed
			s.changed()
		}})
	}
	return DropdownMenu(id+"/speeds", trigger, &s.speeds, items).Width(44)
}

func mediaRow(id string, children ...*ui.Element) *ui.Element {
	return ui.Row(id, children...).Gap(4).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter})
}

// AudioPlayer provides transport, volume, speed, repeat and optional waveform.
// Decoding and audio output belong to the application.
func AudioPlayer(id string, s *MediaState, o AudioOptions) *ui.Element {
	s.normalize()
	var cover *ui.Element
	if o.Cover != nil {
		b := o.Cover.Bounds()
		if b.Empty() || b.Dx() > 4096 || b.Dy() > 4096 || b.Dx()*b.Dy() > 4194304 {
			panic("liquidclass: invalid album art")
		}
		side := min(b.Dx(), b.Dy())
		art := image.NewNRGBA(image.Rect(0, 0, side, side))
		draw.Draw(art, art.Bounds(), o.Cover, b.Min.Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2)), draw.Src)
		cover = ui.Canvas(id+"/cover", o.Title, func(p *ui.Painter, r ui.Rect) {
			p.Image(r, art, r.W*.22)
		}).Role("img")
	} else {
		cover = ui.Canvas(id+"/cover", o.Title, func(p *ui.Painter, r ui.Rect) {
			p.ShadeRounded(r, r.W*.22, func(u, v, _ float64) color.NRGBA {
				t := u*.27 + v*.73
				if t < .5 {
					return mix(rgb(0xfed0ba), rgb(0xaa90e1), t*2)
				}
				return mix(rgb(0xaa90e1), rgb(0x5c83d2), t*2-1)
			})
			_ = p.Icon(lucide.Must("music"), centerCap(r.X+r.W/2, r.Y+r.H/2, 30, 30), rgb(0xffffff), 1.7)
		})
	}
	cover.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		p.RaisedShadow(a.Bounds, a.Bounds.W*.22, 4, 5, 60)
		return true
	}, false)
	info := ui.Column(id+"/info", ui.Text(id+"/title", o.Title).FontSize(18).FontWeight(600), ui.Text(id+"/artist", o.Artist).Muted(true).FontSize(13)).Gap(4).Grow(1)
	meter := ui.Canvas(id+"/meter", "", func(p *ui.Painter, r ui.Rect) {
		for i := 0; i < 5; i++ {
			h := .65 + .3*math.Cos(float64(i)*2-4)
			if s.Playing && !p.Theme().ReduceMotion {
				h = .64 + .36*math.Sin(s.Position.Seconds()*8+float64(i)*2)
			}
			p.Fill(ui.Rect{X: r.X + float64(i)*5, Y: r.Y + 12 - 12*h, W: 3, H: 24 * h}, p.Theme().Text, 2)
		}
	}).Width(24).Height(24)
	header := mediaRow(id+"/header", cover.Width(62).Height(62), info, meter).Gap(11).Height(64)
	repeat := mediaIcon(id+"/loop", "Repeat", "repeat", func() { s.Loop = !s.Loop; s.changed() }).Checked(s.Loop)
	if s.Loop {
		repeat.Variant(ui.Primary)
	}
	back := mediaIcon(id+"/back", "Back 10 seconds", "rotate-ccw", func() { s.seek(s.Position - 10*time.Second) })
	forward := mediaIcon(id+"/forward", "Forward 10 seconds", "rotate-cw", func() { s.seek(s.Position + min(s.Duration-s.Position, 10*time.Second)) })
	actions := mediaRow(id+"/actions", repeat, ui.Row(id+"/left").Grow(1), back, ui.Row(id+"/before").Grow(1), s.playButton(id, true), ui.Row(id+"/after").Grow(1), forward, ui.Row(id+"/right").Grow(1), s.rate(id))
	return s.player(id, o.Title, header, s.timeline(id, o.Waveform), actions, s.volume(id)).Padding(26)
}

// VideoPlayer displays the application's current frame and transport controls.
// Provide CaptionAt and OnFullscreen to make the corresponding buttons available.
func VideoPlayer(id string, s *MediaState, o VideoOptions) *ui.Element {
	s.normalize()
	if o.Height == 0 {
		o.Height = 236
	}

	o.Height = max(160, o.Height)
	picture := ui.Canvas(id+"/picture", o.Title, func(p *ui.Painter, r ui.Rect) {
		if o.DrawFrame != nil {
			o.DrawFrame(p, r, s.Position)
		} else {
			p.Fill(r, rgb(0x101b35), 26)
		}
		if o.Title != "" {
			p.ShadeRounded(r, 26, func(_, v, _ float64) color.NRGBA { return alpha(rgb(0x10142f), uint8(110*max(0, 1-v*3))) })
			p.WithFont(min(22, max(14, r.W*.044)), 600, func(q *ui.Painter) {
				q.Clipped(ui.Rect{X: r.X + 12, Y: r.Y, W: max(0, r.W-24), H: 40}).Text(r.X+16, r.Y+26, o.Title, rgb(0xffffff))
			})
		}
		var line string
		if s.Captions && o.CaptionAt != nil {
			line = o.CaptionAt(s.Position)
		}
		if !s.Playing && s.Duration > 0 && (line == "" || r.H >= 236) {
			size := min(80, r.H*.27, max(50, r.W*.13))
			box := centerCap(r.X+r.W/2, r.Y+r.H*.43, size, size)
			mediaPlayFace(p, box, false)
			_ = p.Icon(mediaPlay, centerCap(box.X+size/2, box.Y+size/2, size*.48, size*.48), p.Theme().Text, 0)
		}
		if line != "" {
			w := min(r.W-8, p.TextWidth(line)+20)
			box := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + r.H - 103, W: w, H: 28}
			p.Fill(box, color.NRGBA{0, 0, 0, 160}, 7)
			p.CenteredText(box, line, rgb(0xffffff))
		}
	}).Height(o.Height).OnActivate(s.toggle).Disabled(s.Duration == 0)
	clock := ui.Canvas(id+"/clock", mediaClock(s.Position)+" / "+mediaClock(s.Duration), func(p *ui.Painter, r ui.Rect) {
		p.WithFont(12, 500, func(q *ui.Painter) {
			q.CenteredText(r, mediaClock(s.Position)+" / "+mediaClock(s.Duration), p.Theme().Text)
		})
	}).Width(82).Height(24)
	actions := []*ui.Element{s.playButton(id, false), s.volume(id), clock, s.rate(id)}
	if o.CaptionAt != nil {
		cc := mediaIcon(id+"/cc", "Captions", "captions", func() { s.Captions = !s.Captions; s.changed() }).Checked(s.Captions)
		if s.Captions {
			cc.Variant(ui.Primary)
		}
		actions = append(actions, cc)
	}
	if o.OnFullscreen != nil {
		actions = append(actions, mediaIcon(id+"/fullscreen", "Fullscreen", "maximize", o.OnFullscreen))
	}

	bar := Card(id+"/bar", s.seekSlider(id).Height(24), mediaRow(id+"/actions", actions...).Gap(0)).Gap(0).CornerRadius(18).
		BoxLayout(ui.BoxLayout{Absolute: true, Left: 10, Right: 10, Top: o.Height - 68, FillWidth: true, PaddingSet: true, PaddingLeft: 5, PaddingRight: 5, PaddingBottom: 2})
	return s.player(id, o.Title, picture, bar).Padding(0).Gap(0).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		p.RaisedShadow(a.Bounds, 26, 5, 4, 26)
		return true
	}, false)
}
