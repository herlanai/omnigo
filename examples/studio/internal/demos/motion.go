package demos

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/herlanai/omnigo/examples/motion/film"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/gpu"
	gameaudio "github.com/herlanai/omnigo/omniui/plugins/game/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/export"
	"github.com/herlanai/omnigo/omniui/plugins/motion/media"
	"github.com/herlanai/omnigo/omniui/plugins/motion/player"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

type motionProgress struct{ done atomic.Int64 }

type motionDemo struct {
	motionEdit
	comp        timeline.Composition
	player      *player.Player
	audioOutput gameaudio.Output
	encoder     *ui.TextBuffer
	audible     bool
	cancel      context.CancelFunc
}

func (m *motionDemo) quiet() {
	if m.audioOutput != nil {
		m.audioOutput.Close()
		m.audioOutput = nil
	}
}
func (m *motionDemo) close() {
	if m.cancel != nil {
		m.cancel()
	}
	m.quiet()
	m.player.Close()
	if m.gpu != nil {
		m.gpu.Close()
		m.gpu = nil
	}
}
func (m *motionDemo) listen() error {
	m.quiet()
	if !m.player.Playing() || !m.audible {
		return nil
	}
	out, err := gameaudio.OpenPCM(m.player.PCM())
	if err == nil {
		m.audioOutput = out
	}
	return err
}

func (d *Demo) motionContent() *ui.Element {
	if d.plugins.motion == nil {
		c, err := film.New(context.Background())
		if err != nil {
			return ui.Text("motion/error", err.Error())
		}
		p, err := player.New(c)
		if err != nil {
			return ui.Text("motion/error", err.Error())
		}
		d.plugins.motion = &motionDemo{comp: c, player: p, encoder: ui.NewTextBuffer("")}
		d.plugins.motion.initEdit()
		d.Message = "30 fps   ·   8 秒   ·   48 kHz"
	}
	m := d.plugins.motion
	p := m.player
	label := "播放"
	if p.Playing() {
		label = "暂停"
	} else {
		m.quiet()
	}
	if p.Err() != nil {
		d.Message = p.Err().Error()
	}
	listen := func() {
		if err := m.listen(); err != nil {
			m.audible = false
			d.Message = err.Error()
		}
	}
	seek := func(index int) {
		p.Pause()
		m.quiet()
		if err := p.Seek(index); err != nil {
			d.Message = err.Error()
		}
	}
	export := func(ext string) *ui.Element {
		return ui.Button("motion/"+ext, ext, func() { d.exportMotion(m, ext) }).Variant(ui.Outline).Disabled(d.RunTask == nil || m.cancel != nil)
	}
	actions := ui.Row("motion/export", export("PNG"), export("WAV"), export("MP4"), export("MID").Disabled(m.seed == 0 || d.RunTask == nil || m.cancel != nil)).Gap(6)
	if m.cancel != nil {
		actions = ui.Row("motion/export", ui.Spinner("motion/spinner", "正在处理"), ui.Button("motion/cancel", "取消", m.cancel))
		if m.progress != nil {
			done := m.progress.done.Load()
			actions = ui.Column("motion/busy", actions, ui.Text("motion/count", fmt.Sprintf("%d / %d 帧", done, m.comp.Frames)), ui.Progress("motion/progress", "已提交帧", float64(done)/float64(m.comp.Frames)))
		}
	}
	view := ui.Column("motion/main",
		// The native host mounts before advancing the timeline. Schedule one
		// last mount after settlement to refresh the play label and close audio.
		player.Preview("motion/film", p).Animate(p.Playing()),
		ui.Slider("motion/time", "帧", float64(p.Index()), 0, float64(m.comp.Frames-1), 1, func(v float64) { seek(int(v)) }),
		ui.Row("motion/transport",
			ui.Button("motion/play", label, func() {
				if p.Playing() {
					p.Pause()
				} else {
					p.Play()
				}
				listen()
			}),
			ui.Button("motion/reset", "回到开头", func() { seek(0) }).Variant(ui.Outline),
			ui.Text("motion/frame", fmt.Sprintf("%03d / %d", p.Index()+1, m.comp.Frames))).Gap(12),
		ui.Row("motion/switches", ui.Switch("motion/audio", "播放配乐", m.audible, func(v bool) { m.audible = v; listen() }), ui.Switch("motion/visualizer", "音乐可视化", m.visualizer, func(v bool) { m.visualizer = v; d.refreshMotion(m) }).Disabled(m.cancel != nil), ui.Button("motion/output-size", fmt.Sprintf("%s  ·  %d × %d", m.output.Label(), m.output.Width, m.output.Height), func() { m.tab = 3 }).Variant(ui.Outline)).Gap(22), m.timeline(seek)).Gap(12)
	panel := ui.Card("motion/tools", d.inspector(m), ui.Separator("motion/divider"),
		ui.Field("motion/path", "FFmpeg", ui.Input("motion/encoder", "编码器路径", m.encoder).Placeholder("留空时使用 MOTION_FFMPEG 或 PATH"), "导入音视频和导出 MP4 时使用", ""),
		actions).Padding(16).Gap(12)
	if d.motionWide {
		return ui.Row("motion/body", view.Grow(1), panel.Width(340)).Gap(22)
	}
	return ui.Column("motion/body", view, panel).Gap(14)
}

func (d *Demo) exportMotion(m *motionDemo, ext string) {
	if d.RunTask == nil || m.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	c, i := m.comp, m.player.Index()
	videoPath := m.videoPath
	if ext == "PNG" || ext == "MP4" {
		var err error
		c, err = film.Resize(c, m.output)
		if err != nil {
			cancel()
			m.cancel = nil
			d.Message = err.Error()
			return
		}
		c.Layers = append([]timeline.Layer(nil), c.Layers...)
	}
	style, seed := m.generatedStyle, m.seed
	accelerated := c.Backend != nil
	c.Backend = nil
	options := export.Options{FFmpeg: strings.TrimSpace(m.encoder.String())}
	if ext == "MP4" {
		progress := new(motionProgress)
		m.progress = progress
		options.Progress = func(n, total int) { progress.done.Store(int64(n)) }
	}
	d.Message = "正在导出 " + ext
	d.RunTask(func() func() {
		defer cancel()
		home, err := os.UserHomeDir()
		if err == nil && accelerated && (ext == "PNG" || ext == "MP4") {
			var device *gpu.Device
			device, err = gpu.Open()
			if err == nil {
				defer device.Close()
				c.Backend = device
			}
		}
		if err == nil && videoPath != "" && (ext == "MP4" || ext == "PNG") {
			var reader *media.VideoReader
			reader, err = media.OpenVideoBounded(ctx, videoPath, min(4096, max(c.Width, c.Height)), c.FPS, media.Options{FFmpeg: options.FFmpeg})
			if err == nil {
				defer reader.Close()
				c.Layers[0].Bitmap = reader.Frame
			}
		}
		var name string
		if err == nil {
			var dir string
			downloads := filepath.Join(home, "Downloads")
			err = os.MkdirAll(downloads, 0755)
			if err == nil {
				dir, err = os.MkdirTemp(downloads, "Omni-Motion-")
			}
			if err == nil {
				name = filepath.Join(dir, "Motion."+ext)
				switch ext {
				case "MP4":
					err = export.Video(ctx, c, name, options)
				case "PNG":
					err = export.Image(ctx, c, i, name, export.Options{})
				case "MID":
					score, programs, e := film.Arrangement(style, seed, 4, 120)
					err = e
					if err == nil {
						err = audio.MIDI(ctx, score, programs, name)
					}
				case "WAV":
					err = audio.WAV(ctx, c.Sound, name)
				}
				if err != nil {
					os.Remove(dir)
				}
			}
		}
		return func() {
			m.cancel = nil
			m.progress = nil
			d.Message = name
			if err != nil {
				d.Message = err.Error()
			}
		}
	})
}
