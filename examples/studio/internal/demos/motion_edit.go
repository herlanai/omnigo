package demos

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/herlanai/omnigo/examples/motion/film"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/gpu"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/media"
	"github.com/herlanai/omnigo/omniui/plugins/motion/player"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
	"github.com/herlanai/omnigo/omniui/plugins/motion/transition"
)

type motionEdit struct {
	motionCanvas
	videoPath           string
	tab, track          int
	transition, style   ui.SelectState
	gpu                 *gpu.Device
	title, path, font   *ui.TextBuffer
	seed                uint64
	gains               [4]float64
	source              audio.Sound
	extra               audio.Sound
	video               []image.Image
	captions            media.Captions
	starts, ends        [3]int
	gain                float64
	progress            *motionProgress
	dragging            bool
	speed, opacity      float64
	reverse, loop, zoom bool
	visualizer          bool
	original            []timeline.Scene
	generatedStyle      audio.Style
	genre               string
}

func (m *motionDemo) initEdit() {
	m.width, m.height = ui.NewTextBuffer(""), ui.NewTextBuffer("")
	m.setOutput(timeline.VideoSize{Width: 1920, Height: 1080})
	m.original = m.comp.Scenes
	m.transition.Value = "淡化"
	m.style.Value = "分解和弦"
	m.title = ui.NewTextBuffer("")
	m.path = ui.NewTextBuffer("")
	m.font = ui.NewTextBuffer(film.SoundFont())
	m.gains = [4]float64{1, 1, 1, 1}
	m.source = m.comp.Sound
	m.ends = [3]int{240, 240, 240}
	m.gain = .8
	m.speed, m.opacity = 1, 1
}

// Rebuild with immutable callback captures. An export already in flight keeps
// its previous clip references and owns a different device.
func (m *motionDemo) rebuild() error {
	c := m.comp
	preview := m.previewSize()
	c.Width, c.Height, c.Scale = preview.Width, preview.Height, 1
	c.Draw = nil
	c.Scenes = append([]timeline.Scene(nil), m.original...)
	c.Scenes[1].Draw = film.Spectrum(c.Sound)
	c.Scenes[1].Ease = animation.Smooth
	c.Scenes[1].Transition = map[string]transition.Kind{"擦除": transition.Wipe, "推移": transition.Slide, "溶解": transition.Dissolve, "光圈": transition.Iris, "百叶窗": transition.Blinds, "斜切": transition.Diagonal}[m.transition.Value]
	if m.visualizer {
		vis, err := film.Visualizer(c.Sound, "wide", m.genre, 120)
		if err != nil {
			return err
		}
		c.Draw = vis.Draw
		c.Scenes = nil
	}
	c.Layers = nil
	if frames := m.video; len(frames) > 0 {
		start := m.starts[0]
		layer := timeline.Layer{Start: start, Frames: m.videoLength(), Playback: timeline.Playback{Rate: m.speed, Length: len(frames), Reverse: m.reverse, Loop: m.loop}, Bitmap: func(_ context.Context, i int) (image.Image, error) { return frames[i], nil }}
		fit := timeline.Cover
		if m.contain {
			fit = timeline.Contain
		}
		zoom, opacity := m.zoom, m.opacity
		layer.Transform = func(f animation.Frame) timeline.Pose {
			z := 1.
			if zoom {
				z += .22 * animation.Smooth(f.Progress())
			}
			return timeline.Pose{Opacity: opacity, Zoom: z, Fit: fit}
		}
		c.Layers = append(c.Layers, layer)
	}
	if title, cues := strings.TrimSpace(m.title.String()), m.captions; title != "" || len(cues) > 0 {
		unit := film.Unit(animation.Frame{Width: c.Width, Height: c.Height})
		columns := max(2, int(float64(c.Width)*.81/(11*unit)))
		pages, err := cues.Pages(columns, 2)
		if err != nil {
			return err
		}
		titlePages, err := (media.Captions{{Text: title, End: time.Duration(m.ends[1]-m.starts[1]) * time.Second / 30}}).Pages(columns, 2)
		if err != nil {
			return err
		}
		c.Layers = append(c.Layers, timeline.Layer{Start: m.starts[1], Frames: m.ends[1] - m.starts[1], Draw: func(p *ui.Painter, f animation.Frame) {
			text := titlePages.At(f.Time)
			if line := pages.At(f.Time); line != "" {
				text = line
			}
			if text == "" {
				return
			}
			lines := strings.Split(text, "\n")
			u := film.Unit(f)
			w, bottom := float64(f.Width), float64(f.Height)*.82
			h := (float64(len(lines))*22 + 16) * u
			box := ui.Rect{X: w * .055, Y: bottom - h, W: w * .89, H: h}
			p.Fill(box, color.NRGBA{A: 195}, 8*u)
			q := p.Clipped(box)
			for i, line := range lines {
				q.StyledText(box.X+12*u, box.Y+(24+float64(i)*22)*u, line, ui.TextSpan{Bold: true}, max(6, min(96, 16*u)), color.NRGBA{255, 255, 255, 255})
			}
		}})
	}
	c.Backend = nil
	if m.gpu != nil {
		c.Backend = m.gpu
	}
	p, err := player.New(c)
	if err != nil {
		return err
	}
	m.quiet()
	p.Seek(m.player.Index())
	m.player.Close()
	m.player = p
	m.comp = c
	return nil
}

func (d *Demo) refreshMotion(m *motionDemo) {
	if err := m.rebuild(); err != nil {
		d.Message = err.Error()
	}
}

func (d *Demo) motionJob(m *motionDemo, label string, work func(context.Context) (func(), error)) {
	if m.cancel != nil || d.RunTask == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	d.Message = label
	d.RunTask(func() func() {
		defer cancel()
		apply, err := work(ctx)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return func() {
			m.cancel = nil
			if err != nil {
				d.Message = err.Error()
				return
			}
			apply()
			d.Message = "已更新预览"
			d.refreshMotion(m)
		}
	})
}

func mixed(ctx context.Context, music, extra audio.Sound, start, end int, gain float64) (audio.Sound, error) {
	if extra.Len() == 0 {
		return music, nil
	}
	return audio.Render(ctx, audio.Composition{Duration: 8 * time.Second, Clips: []audio.Clip{
		{Sound: music, Gain: 1}, {Sound: extra, Gain: gain, Start: time.Duration(start) * time.Second / 30, Duration: time.Duration(end-start) * time.Second / 30, FadeOut: 20 * time.Millisecond},
	}})
}

func (d *Demo) arrangeMotion(m *motionDemo) {
	style := map[string]audio.Style{"抒情": audio.Ballad, "舞曲": audio.Dance, "Lo-Fi": audio.LoFi, "电影配乐": audio.Cinematic, "放克": audio.Funk, "爵士": audio.Jazz}[m.style.Value]
	genre := m.style.Value
	seed, font, gains := m.seed+1, strings.TrimSpace(m.font.String()), m.gains
	extra, start, end, gain := m.extra, m.starts[2], m.ends[2], m.gain
	d.motionJob(m, "正在编曲…", func(ctx context.Context) (func(), error) {
		song, err := film.Score(ctx, style, seed, font, gains)
		if err != nil {
			return nil, err
		}
		mix, err := mixed(ctx, song, extra, start, end, gain)
		return func() { m.genre = genre; m.generatedStyle = style; m.seed = seed; m.source = song; m.comp.Sound = mix }, err
	})
}

func (d *Demo) importMotion(m *motionDemo) {
	name, ff := strings.TrimSpace(m.path.String()), strings.TrimSpace(m.encoder.String())
	if name == "" {
		d.Message = "请填写本地素材路径"
		return
	}
	music, start, end, gain := m.source, m.starts[2], m.ends[2], m.gain
	d.motionJob(m, "正在读取素材…", func(ctx context.Context) (func(), error) {
		o := media.Options{FFmpeg: ff}
		switch strings.ToLower(filepath.Ext(name)) {
		case ".srt", ".vtt":
			file, err := os.Open(name)
			if err != nil {
				return nil, err
			}
			defer file.Close()
			data, err := io.ReadAll(io.LimitReader(file, 1<<20+1))
			if err != nil {
				return nil, err
			}
			if len(data) > 1<<20 {
				return nil, errors.New("字幕文件超过 1 MiB")
			}
			cues, err := media.ParseCaptions(string(data))

			return func() { m.track = 1; m.captions = cues }, err
		case ".mp4", ".webm", ".mov", ".mkv", ".gif":
			reader, err := media.OpenVideoBounded(ctx, name, 480, 30, o)
			if err != nil {
				return nil, err
			}
			defer reader.Close()
			var images []image.Image
			for i := range 240 {
				frame, err := reader.Frame(ctx, i)
				if errors.Is(err, io.EOF) && i > 0 {
					break
				}
				if err != nil {
					return nil, err
				}
				dst := image.NewNRGBA(frame.Bounds())
				copy(dst.Pix, frame.(*image.NRGBA).Pix)
				images = append(images, dst)
			}
			return func() { m.track = 0; m.video = images; m.videoPath = name }, nil
		default:
			sound, err := media.LoadAudio(ctx, name, o)
			if err != nil {
				return nil, err
			}
			mix, err := mixed(ctx, music, sound, start, end, gain)
			return func() { m.track = 2; m.extra = sound; m.comp.Sound = mix }, err
		}
	})
}

func (m *motionDemo) videoLength() int {
	n := m.ends[0] - m.starts[0]
	if m.loop {
		return n
	}
	return min(n, int(math.Ceil(float64(len(m.video))/m.speed)))
}

func (m *motionDemo) timeline(seek func(int)) *ui.Element {
	return ui.Canvas("motion/tracks", "视频、字幕、配乐和音效时间轴", func(p *ui.Painter, r ui.Rect) {
		if r.W < 96 {
			return
		}
		x, w := r.X+68, r.W-78
		p.Fill(r, p.Theme().Muted, 10)
		for sec := range 9 {
			a := x + w*float64(sec)/8
			p.Line(a, r.Y+26, a, r.Y+144, 1, p.Theme().Border)
			if sec < 8 && w > 280 {
				p.Text(a, r.Y+18, fmt.Sprintf("%ds", sec), p.Theme().MutedText)
			}
		}
		for i, name := range []string{"画面", "字幕", "配乐", "音效"} {
			y := r.Y + 30 + float64(i*29)
			p.Text(r.X+12, y+17, name, p.Theme().Text)
			p.Fill(ui.Rect{X: x, Y: y, W: w, H: 23}, p.Theme().Surface, 4)
			start, end := 0, 240
			if i == 0 && len(m.video) > 0 {
				start = m.starts[0]
				end = start + m.videoLength()
			}
			if i == 1 {
				if len(m.comp.Layers) == 0 || m.comp.Layers[len(m.comp.Layers)-1].Draw == nil {
					continue
				}
				start, end = m.starts[1], m.ends[1]
			}
			if i == 3 {
				if m.extra.Len() == 0 {
					continue
				}
				start = m.starts[2]
				end = min(m.ends[2], start+int(math.Ceil(m.extra.Duration().Seconds()*30)))
			}
			col := []color.NRGBA{{71, 97, 202, 255}, {173, 95, 188, 255}, {30, 136, 118, 255}, {181, 102, 62, 255}}[i]
			p.Fill(ui.Rect{X: x + w*float64(start)/240, Y: y, W: w * float64(end-start) / 240, H: 23}, col, 4)
			if i == 0 && len(m.video) == 0 && m.visualizer {
				p.Text(x+8, y+17, "Afterglow", color.NRGBA{255, 255, 255, 255})
			}
			if i == 0 && len(m.video) == 0 && !m.visualizer {
				p.Line(x+w/2, y, x+w/2, y+23, 2, p.Theme().Surface)
				if w > 200 {
					p.Text(x+8, y+17, "Motion", color.NRGBA{255, 255, 255, 255})
					p.Text(x+w/2+8, y+17, "Sound", color.NRGBA{255, 255, 255, 255})
				}
			}
			if i == 2 {
				pcm := m.source.Samples
				for j := 0; j < int(w); j += 3 {
					off := int(float64(j) / w * float64(len(pcm)))
					amp := 0.0
					for k := off; k < min(off+200, len(pcm)); k += 4 {
						amp = max(amp, math.Abs(float64(pcm[k])))
					}
					h := min(10, amp*16+.6)
					p.Line(x+float64(j), y+11-h, x+float64(j), y+11+h, 1.3, color.NRGBA{176, 255, 225, 220})
				}
			}
		}
		left := x + w*float64(m.player.Index())/239
		p.Line(left, r.Y+21, left, r.Y+145, 2, color.NRGBA{255, 117, 90, 255})
		p.Fill(ui.Rect{X: left - 4, Y: r.Y + 19, W: 8, H: 7}, color.NRGBA{255, 117, 90, 255}, 2)
	}).Height(154).OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
		if ev.Kind == "cancel" || ev.Kind == "up" {
			m.dragging = false
			return
		}
		if ev.Kind == "down" {
			m.dragging = ev.X >= r.X+68
		}
		if m.dragging && r.W > 96 {
			seek(int(math.Round(239 * min(1, max(0, (ev.X-r.X-68)/(r.W-78))))))
		}
	})
}

func choices(names ...string) []ui.Option {
	var result []ui.Option
	for _, s := range names {
		result = append(result, ui.Option{ID: s, Label: s})
	}
	return result
}

func (d *Demo) inspector(m *motionDemo) *ui.Element {
	tabs := []string{"画面", "素材", "编曲", "尺寸"}
	pick := ui.Tabs("motion/tabs", "编辑", tabs[m.tab], choices(tabs...), func(s string) {
		for i, name := range tabs {
			if name == s {
				m.tab = i
			}
		}
	})
	nodes := []*ui.Element{pick}
	add := func(items ...*ui.Element) { nodes = append(nodes, items...) }
	slider := func(key, label string, ptr *float64, lo, hi, step float64, refresh bool) {
		id := "motion/" + key
		add(ui.Text(id+"/value", fmt.Sprintf("%s    %.2f", label, *ptr)).FontSize(13), ui.Slider(id, label, *ptr, lo, hi, step, func(v float64) {
			*ptr = v
			if refresh {
				d.refreshMotion(m)
			}
		}))
	}
	switch m.tab {
	case 3:
		add(d.canvasSettings(m)...)
	case 0:
		add(ui.Text("motion/translabel", "场景转场").FontSize(13), ui.Select("motion/transition", "场景转场", &m.transition, choices("淡化", "擦除", "推移", "溶解", "光圈", "百叶窗", "斜切"), func(string) { d.refreshMotion(m) }).Disabled(m.visualizer))
		slider("exposure", "曝光", &m.comp.Effects.Exposure, -2, 2, .1, true)
		slider("saturation", "饱和度", &m.comp.Effects.Saturation, -1, 1, .1, true)
		slider("vignette", "暗角", &m.comp.Effects.Vignette, 0, 1, .05, true)
		add(ui.Text("motion/blur/value", fmt.Sprintf("模糊半径    %d px", m.comp.Effects.Blur)).FontSize(13), ui.Slider("motion/blur", "模糊", float64(m.comp.Effects.Blur), 0, 16, 1, func(v float64) { m.comp.Effects.Blur = int(v); d.refreshMotion(m) }))
		add(ui.Switch("motion/gpu", "GPU 离屏合成", m.gpu != nil, func(on bool) {
			previous := m.gpu
			if on {
				device, err := gpu.Open()
				if err != nil {
					d.Message = err.Error()
					return
				}
				m.gpu = device
			} else {
				m.gpu = nil
			}
			d.refreshMotion(m)
			if previous != nil {
				previous.Close()
			}
		}))
	case 1:
		add(ui.Input("motion/file", "本地媒体路径", m.path).Placeholder("视频、音频或 SRT / VTT 路径"),
			ui.Button("motion/import", "导入素材", func() { d.importMotion(m) }).Disabled(d.RunTask == nil),
			ui.Row("motion/titlebar", ui.Input("motion/title", "字幕", m.title).Placeholder("输入字幕").Grow(1),
				ui.Button("motion/title/apply", "应用", func() { d.refreshMotion(m) })).Gap(6))
		names := []string{"视频", "字幕", "音效"}
		add(ui.Tabs("motion/layers", "轨道", names[m.track], choices(names...), func(s string) {
			for i, name := range names {
				if name == s {
					m.track = i
				}
			}
		}))
		i := m.track
		add(ui.Text("motion/range", fmt.Sprintf("时间范围     %.2f – %.2f 秒", float64(m.starts[i])/30, float64(m.ends[i])/30)).FontSize(13),
			ui.Slider("motion/in", "起始帧", float64(m.starts[i]), 0, 239, 1, func(v float64) {
				m.starts[i] = min(int(v), m.ends[i]-1)
				if i != 2 {
					d.refreshMotion(m)
				}
			}),
			ui.Slider("motion/out", "结束帧", float64(m.ends[i]), 1, 240, 1, func(v float64) {
				m.ends[i] = max(int(v), m.starts[i]+1)
				if i != 2 {
					d.refreshMotion(m)
				}
			}))
		if i == 0 && len(m.video) > 0 {
			slider("rate", "播放速度", &m.speed, .25, 3, .25, true)
			slider("opacity", "不透明度", &m.opacity, 0, 1, .05, true)
			add(ui.Row("motion/modifiers", ui.Switch("motion/reverse", "倒放", m.reverse, func(v bool) { m.reverse = v; d.refreshMotion(m) }), ui.Switch("motion/loop", "循环", m.loop, func(v bool) { m.loop = v; d.refreshMotion(m) }), ui.Switch("motion/zoom", "推近", m.zoom, func(v bool) { m.zoom = v; d.refreshMotion(m) })).Gap(8))
		}
		if i == 2 {
			slider("gain", "音效音量", &m.gain, 0, 2, .05, false)
			add(ui.Button("motion/remix", "应用混音", func() {
				music, extra, start, end, gain := m.source, m.extra, m.starts[2], m.ends[2], m.gain
				d.motionJob(m, "混音中…", func(ctx context.Context) (func(), error) {
					mix, err := mixed(ctx, music, extra, start, end, gain)
					return func() { m.comp.Sound = mix }, err
				})
			}).Disabled(d.RunTask == nil || m.extra.Len() == 0))
		}
		add(ui.Button("motion/remove", "清除"+names[i], func() {
			switch i {
			case 0:
				m.video = nil
				m.videoPath = ""
			case 1:
				m.captions = nil
				m.title.Set("")
			case 2:
				m.extra = audio.Sound{}
				m.comp.Sound = m.source
			}
			m.starts[i] = 0
			m.ends[i] = 240
			d.refreshMotion(m)
		}).Variant(ui.Outline))
	case 2:
		add(ui.Select("motion/style", "编曲风格", &m.style, choices("分解和弦", "抒情", "舞曲", "Lo-Fi", "电影配乐", "放克", "爵士")),
			ui.Input("motion/font", "SF2 音色库", m.font).Placeholder("SF2 路径，留空用合成器"))
		for i, name := range []string{"旋律", "和声", "贝斯", "鼓组"} {
			slider(fmt.Sprintf("track-%d", i), name, &m.gains[i], 0, 2, .05, false)
		}
		add(ui.Button("motion/arrange", "生成新配乐", func() { d.arrangeMotion(m) }).Disabled(d.RunTask == nil))
	}
	return ui.Column("motion/inspector", nodes...).Gap(8).Disabled(m.cancel != nil)
}
