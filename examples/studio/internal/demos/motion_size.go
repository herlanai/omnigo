package demos

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/herlanai/omnigo/examples/motion/film"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

type motionCanvas struct {
	output             timeline.VideoSize
	width, height      *ui.TextBuffer
	aspect, resolution ui.SelectState
	contain            bool
}

func (m *motionDemo) setOutput(size timeline.VideoSize) {
	m.output = size
	m.width.Set(strconv.Itoa(size.Width))
	m.height.Set(strconv.Itoa(size.Height))
	m.aspect.Value = "custom"
	for _, preset := range timeline.VideoPresets() {
		if size.Ratio() == preset.Ratio() {
			m.aspect.Value = size.Label()
			break
		}
	}
	m.resolution.Value = strconv.Itoa(min(size.Width, size.Height))
}

// Render the preview at the logical size of the output wherever possible.
func (m *motionDemo) previewSize() timeline.VideoSize {
	c, _ := film.Resize(m.comp, m.output)
	w, h := c.Width/c.Scale, c.Height/c.Scale
	if max(w, h) > 960 {
		k := 960. / float64(max(w, h))
		w, h = max(1, int(float64(w)*k+.5)), max(1, int(float64(h)*k+.5))
	}
	return timeline.VideoSize{Width: w, Height: h}
}

func (d *Demo) canvasSettings(m *motionDemo) []*ui.Element {
	labels := map[string]string{
		"16:9": "横屏 · YouTube", "9:16": "短视频 · Shorts / TikTok", "3:4": "竖版图文", "4:3": "经典横屏", "1:1": "方形动态",
		"4:5": "竖版信息流", "5:4": "横版信息流", "2:3": "竖版海报", "3:2": "横版摄影", "21:9": "超宽银幕", "1:2": "长竖屏", "2:1": "宽屏",
	}
	var ratios []ui.Option
	for _, s := range timeline.VideoPresets() {
		name := s.Label()
		ratios = append(ratios, ui.Option{ID: name, Label: name + "    " + labels[name]})
	}
	ratios = append(ratios, ui.Option{ID: "custom", Label: "自定义尺寸"})
	var levels []ui.Option
	current := min(m.output.Width, m.output.Height)
	for _, edge := range []int{360, 720, 1080, 1440, 2160, current} {
		key := strconv.Itoa(edge)
		found := false
		for _, level := range levels {
			if level.ID == key {
				found = true
			}
		}
		if found {
			continue
		}
		s, err := m.output.AtShortEdge(edge)
		if edge == current {
			s = m.output
		}
		if err == nil && min(s.Width, s.Height) == edge {
			levels = append(levels, ui.Option{ID: key, Label: fmt.Sprintf("%d × %d px", s.Width, s.Height)})
		}
	}
	apply := func(size timeline.VideoSize) {
		if size.Validate() != nil {
			d.Message = "宽高须为正偶数，每边 ≤ 8192，总像素 ≤ 16 Mi"
			return
		}
		previous := m.output
		m.setOutput(size)
		if err := m.rebuild(); err != nil {
			m.setOutput(previous)
			d.Message = err.Error()
			return
		}
		d.Message = fmt.Sprintf("%s    ·    %d × %d px    ·    30 fps", size.Label(), size.Width, size.Height)
	}
	return []*ui.Element{
		ui.Text("motion/ratio-label", "画幅与使用场景").FontSize(13),
		ui.Select("motion/ratio", "画幅", &m.aspect, ratios, func(id string) {
			if id == "custom" {
				d.Message = "输入像素宽高后点击应用尺寸"
				return
			}
			preset, err := timeline.ParseVideoSize(id)
			if err != nil {
				d.Message = err.Error()
				return
			}
			if current == 360 || current == 720 || current == 1440 || current == 2160 {
				if s, e := preset.AtShortEdge(current); e == nil {
					preset = s
				}
			}
			apply(preset)
		}),
		ui.Text("motion/res-label", "导出分辨率").FontSize(13),
		ui.Select("motion/resolution", "分辨率", &m.resolution, levels, func(id string) {
			edge, _ := strconv.Atoi(id)
			if s, err := m.output.AtShortEdge(edge); err == nil {
				apply(s)
			} else {
				d.Message = err.Error()
			}
		}),
		ui.Text("motion/wh-label", "宽度 × 高度（像素）").FontSize(13),
		ui.Row("motion/dimensions", ui.Input("motion/width", "宽度", m.width).Grow(1), ui.Button("motion/swap", "⇄", func() {
			w := m.width.String()
			m.width.Set(m.height.String())
			m.height.Set(w)
		}).Label("交换宽高").Variant(ui.Outline), ui.Input("motion/height", "高度", m.height).Grow(1)).Gap(8),
		ui.Button("motion/apply-size", "应用尺寸", func() {
			w, _ := strconv.Atoi(strings.TrimSpace(m.width.String()))
			h, _ := strconv.Atoi(strings.TrimSpace(m.height.String()))
			apply(timeline.VideoSize{Width: w, Height: h})
		}),
		ui.Separator("motion/fit-divider"),
		ui.Text("motion/fit-label", "导入视频的适配方式").FontSize(13),
		ui.Tabs("motion/fit", "素材适配", map[bool]string{true: "完整显示", false: "居中裁切"}[m.contain], choices("居中裁切", "完整显示"), func(id string) { m.contain = id == "完整显示"; d.refreshMotion(m) }),
	}
}
