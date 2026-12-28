package ceraui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// MediaState owns the transport clock for one player. Fill Duration before
// mounting. Only the callback returned by StereoPCM may run off the UI thread.
// The application owns media loading, audio output and fullscreen presentation.
type MediaState struct {
	Duration, Position            time.Duration
	Playing, Loop, Muted, Pending bool
	Speed, Volume                 float64 // Defaults to 1 on first mount. Use Muted for initial silence.
	Locale                        string
	Failed                        error
	OnRetry, OnEnded              func()
	OnChange                      func()
	initialized, choosing, showCC bool
	last, interaction             time.Duration
	audio                         *mediaAudio
}
type AudioOptions struct {
	Title, Artist string
	Cover         image.Image
	Waveform      []float64 // normalized 0..1 peaks
}
type VideoOptions struct {
	Title  string
	Poster image.Image
	// FrameAt returns the current already-decoded still. It must not block.
	FrameAt      func(position time.Duration) image.Image
	Caption      func(position time.Duration) string
	OnFullscreen func()
	Fullscreen   bool
}

type mediaAudio struct {
	snapshot   atomic.Pointer[mediaSample]
	generation uint64
}
type mediaSample struct {
	position   time.Duration
	gain, rate float64
	generation uint64
}

// StereoPCM attaches decoded interleaved stereo samples and returns a callback
// for a serial device stream at sampleRate Hz. Samples are copied once. After
// unmount, pause or replacement the previous callback emits silence. Stop the
// device stream separately. No native audio dependency is added to the UI.
func (m *MediaState) StereoPCM(samples []float32, sampleRate int) func([]float32) {
	if sampleRate < 1 || sampleRate > 768000 || len(samples) < 2 || len(samples)%2 != 0 {
		panic("ceraui: invalid stereo samples")
	}
	if m.audio != nil {
		m.audio.snapshot.Store(nil)
	}
	src := slices.Clone(samples)
	out := &mediaAudio{}
	m.audio = out
	rate := float64(sampleRate)
	m.Duration = time.Duration(float64(len(src)/2) / rate * float64(time.Second))
	m.Position = 0
	var epoch uint64
	pos := -1.
	return func(buffer []float32) {
		clear(buffer)
		frame := out.snapshot.Load()
		if frame == nil {
			pos = -1
			return
		}
		at := frame.position.Seconds() * rate
		// Correct discontinuities and bound any queued sound after the
		// surface stops receiving frame updates.
		slack := rate * .15
		if pos < 0 || epoch != frame.generation || pos < at-slack {
			pos = at
			epoch = frame.generation
		}
		for i := 0; i+1 < len(buffer) && pos < at+slack; i += 2 {
			index := int(pos)
			if index >= len(src)/2 {
				return
			}
			next := min(index+1, len(src)/2-1)
			blend := float32(pos - float64(index))
			for k := 0; k < 2; k++ {
				v := src[2*index+k]
				buffer[i+k] = (v + blend*(src[2*next+k]-v)) * float32(frame.gain)
			}
			pos += frame.rate
		}
	}
}
func (m *MediaState) syncAudio(reset bool) {
	if m.audio == nil {
		return
	}
	if reset {
		m.audio.generation++
	}
	if !m.Playing || m.Muted || m.Pending || m.Failed != nil || m.Volume <= 0 {
		m.audio.snapshot.Store(nil)
		return
	}
	m.audio.snapshot.Store(&mediaSample{position: m.Position, gain: m.Volume, rate: m.Speed, generation: m.audio.generation})
}
func (m *MediaState) init() {
	if m == nil {
		panic("ceraui: missing media state")
	}
	if !m.initialized {
		if m.Volume == 0 {
			m.Volume = 1
		}
		m.initialized = true
	}
	if chartFinite(m.Speed) <= 0 {
		m.Speed = 1
	}
	m.Speed = max(.1, min(8, m.Speed))
	m.Volume = max(0, min(1, chartFinite(m.Volume)))
	m.Duration = max(0, m.Duration)
	m.Position = max(0, min(m.Position, m.Duration))
	if m.Failed != nil {
		m.Playing = false
	}
}
func (m *MediaState) changed() {
	m.interaction = m.last
	m.syncAudio(true)
	if m.OnChange != nil {
		m.OnChange()
	}
}
func (m *MediaState) seek(at time.Duration) {
	if m.Duration <= 0 {
		return
	}
	m.Position = max(0, min(at, m.Duration))
	m.changed()
}
func (m *MediaState) toggle() {
	if m.Failed != nil {
		if m.OnRetry != nil {
			m.OnRetry()
		}
		return
	}
	if !m.Playing && m.Position >= m.Duration {
		m.Position = 0
	}
	m.Playing = !m.Playing
	m.changed()
}
func (m *MediaState) advance(now time.Duration, active, reduced bool) {
	elapsed := max(0, now-m.last)
	m.last = now
	if !active {
		m.Playing, m.choosing = false, false
		m.syncAudio(true)
		return
	}
	if !m.Playing || m.Pending || m.Failed != nil || m.Duration <= 0 {
		m.syncAudio(false)
		return
	}
	delta := time.Duration(min(float64(elapsed)*m.Speed, float64(1<<62)))
	end := m.Duration - m.Position
	if delta >= end {
		if m.Loop {
			m.Position = (delta - end) % m.Duration
			m.syncAudio(true)
		} else {
			m.Position = m.Duration
			m.Playing = false
			m.syncAudio(true)
			if m.OnEnded != nil {
				m.OnEnded()
			}
		}
		return
	}
	m.Position += delta
	m.syncAudio(false)
}
func (m *MediaState) clock(e *ui.Element) *ui.Element {
	playing := m.Playing
	// Playback is user-requested content, unlike decorative motion. The
	// callback remains scheduled even if visual transitions are disabled.
	return e.ObserveFrame(m.advance).WakeAfter(func(time.Duration) time.Duration {
		if playing && !m.Playing {
			return time.Millisecond
		}
		if m.Playing && !m.Pending && m.Duration > 0 && m.Failed == nil {
			return time.Second / 30
		}
		return 0
	})
}
func (m *MediaState) name(en, zh string) string { return precisionName(m.Locale, en, zh) }
func mediaClock(d time.Duration) string {
	n := int(d / time.Second)
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}
func (m *MediaState) durationText() string {
	if m.Duration == 0 {
		return "–:––"
	}
	return mediaClock(m.Duration)
}
func (t Theme) mediaSpeed(id string, m *MediaState) *ui.Element {
	label := func(rate float64) string { return chartNumber(rate) + "×" }
	btn := t.Button(id+"/speed", label(m.Speed), func() { m.choosing = !m.choosing; m.interaction = m.last }, ButtonOptions{Variant: Ghost}).
		Width(44).Height(38).FontSize(13).ButtonPadding(1).Label(m.name("Playback speed", "播放速度") + " " + label(m.Speed)).Expanded(m.choosing)
	close := func() { m.choosing = false; m.interaction = m.last }
	var rates []*ui.Element
	focus := ""
	for i, v := range []float64{.5, 1, 1.25, 1.5, 2} {
		name := id + "/rate/" + strconv.Itoa(i)
		if m.Speed == v {
			focus = name
		}
		rates = append(rates, t.Button(name, label(v), func() { m.Speed = v; close(); m.changed() }, ButtonOptions{Variant: Ghost, Selected: m.Speed == v}).
			Grow(1).Height(32).FontSize(13).ButtonPadding(1))
	}
	pop := t.Popover(id+"/rates", id+"/speed", m.choosing, close, ui.Row(id+"/rates/items", rates...).Gap(0)).
		Width(248).Placement(ui.Above).Padding(4).AutoFocus(focus).OverlayLayout(ui.OverlayLayout{Align: ui.BoxEnd, Gap: 4})
	return ui.Column(id+"/rate", btn, pop).Width(44).Gap(0)
}
func (t Theme) mediaSlider(id, label string, value, limit, step float64, peaks []float64, change func(float64)) *ui.Element {
	pal := t.Palette()
	f := value / max(limit, .0001)
	height := 30.
	if len(peaks) > 0 {
		height = 48
	}
	return ui.Slider(id, label, value, 0, limit, step, change).Height(height).WithSurfacePainter(func(*ui.Painter, ui.SurfaceAppearance) bool { return true }, false).
		PaintSurface(func(p *ui.Painter, r ui.Rect) {
			if len(peaks) > 0 {
				x := r.X + (r.W-4)*f
				span := r.W / float64(len(peaks))
				for i, v := range peaks {
					h := r.H * max(.09, min(1, chartFinite(v)))
					box := ui.Rect{X: r.X + float64(i)*span, Y: r.Y + (r.H-h)/2, W: max(.5, span-min(2, r.W*.0045)), H: h}
					ink := pal.Ink
					if box.X > x {
						ink = alpha(ink, .4)
					}
					p.Fill(box, ink, 4)
				}
				p.Fill(ui.Rect{X: x, Y: r.Y, W: 4, H: r.H}, pal.Accent, 2)
				return
			}
			track := ui.Rect{X: r.X + 7, Y: r.Y + r.H/2 - 2, W: max(0, r.W-14), H: 4}
			t.paint(p, track, tinyInset, 2)
			track.W *= f
			if track.W > 0 {
				t.paint(p, track, progressFill, 2)
			}
			t.paint(p, ui.Rect{X: track.X + track.W - 7, Y: track.Y - 5, W: 14, H: 14}, keycap, 7)
		})
}
func (t Theme) mediaSeek(id string, m *MediaState, peaks []float64) *ui.Element {
	return t.mediaSlider(id+"/seek", m.name("Seek", "播放进度"), m.Position.Seconds(), m.Duration.Seconds(), .001, slices.Clone(peaks), func(v float64) {
		m.seek(time.Duration(v * float64(time.Second)))
	}).Disabled(m.Duration <= 0).Description(mediaClock(m.Position)).OnKey(func(e ui.KeyEvent) bool {
		switch e.Key {
		case "Left", "Down":
			m.seek(m.Position - 5*time.Second)
		case "Right", "Up":
			m.seek(m.Position + 5*time.Second)
		default:
			return false
		}
		return true
	})
}
func (t Theme) mediaSound(id string, m *MediaState, small bool) *ui.Element {
	icon, name := "volume-2", m.name("Mute", "静音")
	volume := m.Volume
	if m.Muted || volume == 0 {
		volume = 0
		icon = "volume-x"
		name = m.name("Unmute", "取消静音")
	}
	button := t.IconButton(id+"/mute", name, lucide.Must(icon), func() {
		m.Muted = volume > 0
		if m.Volume == 0 {
			m.Volume = 1
		}
		m.changed()
	}, ButtonOptions{Variant: Ghost}).Height(38).Width(38)
	if small {
		return button
	}
	slider := t.mediaSlider(id+"/volume", m.name("Sound level", "音量"), volume, 1, .01, nil, func(v float64) {
		m.Volume = v
		m.Muted = false
		m.changed()
	}).Grow(1)
	return ui.Row(id+"/sound", button, slider).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}).Gap(4)
}
func (t Theme) playButton(id string, m *MediaState, small bool) *ui.Element {
	name := m.name("Play", "播放")
	if m.Playing {
		name = m.name("Pause", "暂停")
	}
	size := 58.
	variant := Default
	if small {
		size = 38
		variant = Ghost
	}
	button := t.Button(id+"/play", "", m.toggle, ButtonOptions{Variant: variant, Loading: m.Pending}).Label(name).Width(size).Height(size)
	if m.Pending {
		return button
	}
	return button.PaintSurface(func(p *ui.Painter, r ui.Rect) { paintPlay(p, r, m.Playing, t.Palette().AccentInk) })
}
func paintPlay(p *ui.Painter, r ui.Rect, playing bool, c color.NRGBA) {
	d := min(r.W, r.H) * .48
	x, y := r.X+r.W/2, r.Y+r.H/2
	if playing {
		for _, f := range []float64{-.28, .08} {
			p.Fill(ui.Rect{X: x + f*d, Y: y - .35*d, W: d * .2, H: d * .7}, c, .05*d)
		}
		return
	}
	p.ShadeRounded(ui.Rect{X: x - d*.25, Y: y - .35*d, W: .62 * d, H: .7 * d}, .06*d, func(u, v, edge float64) color.NRGBA {
		return alpha(c, .5+(.48-.48*u-math.Abs(v-.5))*d*p.Scale())
	})
}
func (t Theme) mediaSkip(id string, m *MediaState, forward bool) *ui.Element {
	icon, suffix, label, delta := "rotate-ccw", "/back", m.name("Back 10 seconds", "后退 10 秒"), -10*time.Second
	if forward {
		icon, suffix, label, delta = "rotate-cw", "/forward", m.name("Forward 10 seconds", "前进 10 秒"), 10*time.Second
	}
	return t.Button(id+suffix, "", func() { m.seek(m.Position + delta) }, ButtonOptions{Variant: Ghost}).Label(label).
		Width(38).Height(38).FontSize(7).FontWeight(600).Disabled(m.Duration <= 0).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		c := t.Palette().Ink
		if m.Duration <= 0 {
			c = alpha(c, .5)
		}
		_ = p.Icon(lucide.Must(icon), inset(r, 6), c, 1.7)
		r.Y += 2
		p.CenteredText(r, "10", c)
	})
}

// AudioPlayer displays the album cover, timeline, transport and volume.
// Loading and device I/O remain outside the control.
func (t Theme) AudioPlayer(id string, m *MediaState, o AudioOptions) *ui.Element {
	m.init()
	pal := t.Palette()
	if o.Title == "" {
		o.Title = m.name("Audio", "音频")
	}
	info := ui.Canvas(id+"/track", o.Title, func(p *ui.Painter, r ui.Rect) {
		size := min(88, max(56, r.W*.23))
		if m.Playing && !p.Theme().ReduceMotion {
			size *= 1.045
		}
		cover := ui.Rect{X: r.X, Y: r.Y + (r.H-size)/2, W: size, H: size}
		t.paint(p, cover, keycap, size*.22)
		if o.Cover != nil {
			p.Image(cover, o.Cover, size*.22)
		} else {
			p.ShadeRounded(cover, size*.22, func(u, v, d float64) color.NRGBA {
				f := .32*u + .68*v
				if f < .49 {
					return mix(rgb(0xaaaaaa), rgb(0x444444), f/.49)
				}
				return mix(rgb(0x444444), rgb(0x121212), (f-.49)/.51)
			})
			_ = p.Icon(lucide.Must("music"), inset(cover, (size-21)/2), rgb(0xffffff), 1.8)
		}
		p.Stroke(cover, alpha(pal.Light, .47), size*.22, 1.2)
		x := r.X + size + 14
		eq := r.W >= 280
		room := r.X + r.W - x
		if eq {
			room -= 37
		}
		q := p.Clipped(ui.Rect{X: x, Y: r.Y, W: max(0, room), H: r.H})
		nameSize := min(25, max(18, r.W*.064))
		center := r.Y + r.H/2
		base := center + .35*nameSize
		if o.Artist != "" {
			base -= 10
		}
		q.WithFont(nameSize, 600, func(text *ui.Painter) { text.Text(x, base, o.Title, pal.Ink) })
		if o.Artist != "" {
			q.WithFont(13, 500, func(text *ui.Painter) { text.Text(x, base+22, o.Artist, alpha(pal.Ink, .82)) })
		}
		if eq {
			for i, scale := range []float64{.48, .8, 1, .8, .48} {
				if m.Playing && !p.Theme().ReduceMotion {
					scale = .68 + .47*math.Sin(p.Now().Seconds()*4.9+scale*6)
				}
				h := 19.2 * scale
				p.Fill(ui.Rect{X: r.X + r.W - 23 + float64(i)*5, Y: center - h/2, W: 3, H: h}, pal.Ink, 1.5)
			}
		}
	}).Height(92).Description(o.Artist)
	seek := t.mediaSeek(id, m, o.Waveform)
	if m.Failed != nil {
		seek = t.Button(id+"/retry", m.name("Media unavailable. Retry", "加载失败，点击重试"), m.toggle, ButtonOptions{Variant: Ghost}).Description(m.Failed.Error()).Disabled(m.OnRetry == nil)
	}
	times := ui.Row(id+"/times",
		ui.Label(id+"/elapsed", mediaClock(m.Position)).FontSize(12).TextColor(alpha(pal.Ink, .85)).Grow(1),
		ui.Label(id+"/duration", m.durationText()).FontSize(12).TextColor(alpha(pal.Ink, .85)),
	)
	repeat := t.IconButton(id+"/repeat", m.name("Repeat", "单曲循环"), lucide.Must("repeat"), func() { m.Loop = !m.Loop; m.changed() }, ButtonOptions{Variant: Ghost, Selected: m.Loop}).Width(38).Height(38).Checked(m.Loop)
	transport := []*ui.Element{repeat, t.mediaSkip(id, m, false), t.playButton(id, m, false), t.mediaSkip(id, m, true), t.mediaSpeed(id, m)}
	var row []*ui.Element
	for i, control := range transport {
		if i > 0 {
			row = append(row, ui.Column(id+"/gap/"+strconv.Itoa(i)).Grow(1))
		}
		row = append(row, control)
	}
	bar := ui.Row(id+"/transport", row...).Gap(0).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	return m.clock(t.Surface(id, ui.Column(id+"/header", info).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingBottom: 12}), seek, times, bar, t.mediaSound(id, m, false)).
		Padding(24).Gap(8).Role("group").Label(o.Title))
}

func (t Theme) VideoPlayer(id string, m *MediaState, o VideoOptions) *ui.Element {
	m.init()
	if o.Title == "" {
		o.Title = m.name("Video", "视频")
	}
	pal := t.Palette()
	controls := []*ui.Element{t.playButton(id, m, true), t.mediaSound(id, m, true)}
	volume := m.Volume
	if m.Muted {
		volume = 0
	}
	controls = append(controls, t.mediaSlider(id+"/volume", m.name("Sound level", "音量"), volume, 1, .01, nil, func(v float64) {
		m.Volume = v
		m.Muted = false
		m.changed()
	}).Grow(1).BoxLayout(ui.BoxLayout{MaxWidth: 86}))
	controls = append(controls,
		ui.Row(id+"/times", ui.Label(id+"/elapsed", mediaClock(m.Position)+" / "+m.durationText()).FontSize(12).TextColor(pal.Ink).Grow(1)).
			Grow(1).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 8}),
		t.mediaSpeed(id, m))
	if o.Caption != nil {
		controls = append(controls, t.IconButton(id+"/cc", m.name("Captions", "字幕"), lucide.Must("captions"), func() {
			m.showCC = !m.showCC
			m.changed()
		}, ButtonOptions{Variant: Ghost, Selected: m.showCC}).Width(38).Height(38).Checked(m.showCC))
	}
	if o.OnFullscreen != nil {
		icon, name := "maximize", m.name("Fullscreen", "全屏")
		if o.Fullscreen {
			icon = "minimize"
			name = m.name("Exit fullscreen", "退出全屏")
		}
		controls = append(controls, t.IconButton(id+"/fullscreen", name, lucide.Must(icon), o.OnFullscreen, ButtonOptions{Variant: Ghost}).Width(38).Height(38))
	}
	hide := m.Playing && !m.Pending && !m.choosing && m.last-m.interaction > 2600*time.Millisecond
	bar := ui.Column(id+"/bar",
		t.mediaSeek(id, m, nil).Height(26),
		ui.Row(id+"/transport", controls...).Gap(2).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}),
	).Gap(0).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 10, PaddingRight: 10, PaddingBottom: 6}).Hidden(hide).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			// Keep the lower transport shadow inside the rounded video frame.
			t.paint(p.Clipped(a.Bounds), a.Bounds, floating, 24)
			return true
		}, false)
	video := ui.Column(id+"/video", bar).Role("button").Label(o.Title).
		BoxLayout(ui.BoxLayout{Justify: ui.BoxEnd, PaddingSet: true, PaddingLeft: 14, PaddingRight: 14, PaddingBottom: 12}).
		OnActivate(m.toggle).OnHover(func(ev ui.PointerEvent, r ui.Rect) {
		if ev.Kind == "move" {
			m.interaction = m.last
		}
	}).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			r := a.Bounds
			p.Fill(r, rgb(0x0b0d16), 26)
			var frame image.Image
			poster := m.Position == 0 && !m.Playing && o.Poster != nil
			if poster {
				frame = o.Poster
			} else if o.FrameAt != nil {
				frame = o.FrameAt(m.Position)
			}
			if frame != nil && !frame.Bounds().Empty() {
				box := r
				if !poster {
					w, h := float64(frame.Bounds().Dx()), float64(frame.Bounds().Dy())
					scale := min(r.W/w, r.H/h)
					box.W, box.H = w*scale, h*scale
					box.X += (r.W - box.W) / 2
					box.Y += (r.H - box.H) / 2
				}
				p.Image(box, frame, 26)
			}
			if !m.Playing && m.Position == 0 && r.W >= 320 {
				p.WithFont(min(24, max(14, .036*r.W)), 600, func(q *ui.Painter) {
					q.Text(r.X+.05*r.W, r.Y+.04*r.W+15, o.Title, rgb(0xffffff))
				})
			}
			if m.showCC && o.Caption != nil {
				b := ui.Rect{X: r.X + 24, Y: r.Y + r.H - 116, W: r.W - 48, H: 24}
				if hide {
					b.Y += 80
				}
				p.Fill(b, rgba(0x000000aa), 6)
				p.CenteredText(b, o.Caption(m.Position), rgb(0xffffff))
			}
			if !m.Playing || m.Pending {
				if m.Failed != nil {
					p.CenteredText(r, m.name("Media unavailable. Retry", "加载失败，点击重试"), rgb(0xffffff))
				} else {
					d := max(50, min(84, .13*r.W))
					f := .43
					if r.W <= 440 {
						f = .35
					}
					play := ui.Rect{X: r.X + (r.W-d)/2, Y: r.Y + r.H*f - d/2, W: d, H: d}
					t.paint(p, play, floating, -1)
					if m.Pending {
						p.CenteredText(play, "…", pal.Ink)
					} else {
						paintPlay(p, play, false, pal.Ink)
					}
				}
			}
			p.Stroke(r, alpha(pal.Light, .45), 26, 1.5)
			return true
		}, false)
	return m.clock(ui.AspectRatio(id, 16./9, video).MinHeight(160).Role("group").Label(o.Title).
		PaintDecoration(func(p *ui.Painter, r ui.Rect) { t.paint(p, r, panel, 26) }))
}
