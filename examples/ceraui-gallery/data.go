package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	c "github.com/herlanai/omnigo/omniui/ceraui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// silkFrame supplies a locally generated image sequence to the player. No
// decoder, native video view or file access is required by this gallery.
func silkFrame(at time.Duration) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 480, 270))
	phase := at.Seconds() * math.Pi / 4
	for x := 0; x < 480; x++ {
		u := float64(x) / 480
		shift := .33*math.Sin(5*u+phase) + .08*math.Sin(13*u-2*phase)
		for y := 0; y < 270; y++ {
			v := float64(y) / 270
			z := v + shift + .11*math.Sin(v*5+u*2+phase)
			f := .5 + .5*math.Sin(z*6.6+2*u+phase)
			shine := math.Pow(f, 4)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(24 + 60*f + 116*shine),
				G: uint8(25 + 78*f + 106*shine),
				B: uint8(40 + 95*f + 93*shine), A: 255,
			})
		}
	}
	return img
}

func dataExamples() map[string]func(c.Theme) *ui.Element {
	dial := &c.ScaleState{Value: 68}
	level := &c.ScaleState{Value: 45}
	picker := &c.TimePickerState{Value: "09:30", Locale: "zh"}
	countdown := &c.CountdownState{Seconds: 300, Locale: "zh"}
	tree := &c.TreeState{Value: "vase", Expanded: map[string]bool{"stills": true}}
	split := &c.SplitterState{Default: 45, Min: 25, Max: 75}
	table := &c.DataTableState{Locale: "zh-CN", Sort: c.DataSort{Key: "count", Descending: true}}
	audio := &c.MediaState{Duration: 9 * time.Second, Locale: "zh"}
	video := &c.MediaState{Duration: 8 * time.Second, Loop: true, Locale: "zh"}
	var area, pie, bar, line, radar, radial, spark c.ChartState
	var period int
	var spans c.DropdownState
	week := []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	months := []string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"}
	return map[string]func(c.Theme) *ui.Element{
		"Dial": func(t c.Theme) *ui.Element { return t.Dial("dial", "音量", dial, c.ScaleOptions{Locale: "zh"}) },
		"LevelSlider": func(t c.Theme) *ui.Element {
			return t.LevelSlider("level", "亮度", level, c.ScaleOptions{Locale: "zh"})
		},
		"TimePicker": func(t c.Theme) *ui.Element { return t.TimePicker("time", "开馆时间", picker, nil) },
		"Countdown":  func(t c.Theme) *ui.Element { return t.Countdown("countdown", "拍摄倒计时", countdown) },
		"Tree": func(t c.Theme) *ui.Element {
			return t.Tree("archive", "作品档案", tree, []c.TreeItem{
				{ID: "stills", Label: "静物摄影", Children: []c.TreeItem{{ID: "vase", Label: "Vase_01.jpg"}, {ID: "plate", Label: "Plate_02.jpg"}}},
				{ID: "films", Label: "工作室短片", Children: []c.TreeItem{{ID: "wheel", Label: "Wheel.mp4"}, {ID: "glaze", Label: "Glaze.mov"}}},
			})
		},
		"Splitter": func(t c.Theme) *ui.Element {
			return t.Splitter("split", "调整面板宽度", split,
				ui.Icon("inbox", "收件箱", lucide.Must("inbox"), ui.IconOptions{Size: 20}),
				ui.Icon("mail", "邮件", lucide.Must("mail"), ui.IconOptions{Size: 20}))
		},
		"Timeline": func(t c.Theme) *ui.Element {
			return t.Timeline("film", "影像制作", []c.TimelineItem{
				{Title: "导入素材", Time: "09:30"},
				{Title: "完成初剪", Time: "10:15"},
				{Title: "预览短片", Time: "11:00", Current: true, Description: "等待导演确认"},
			})
		},
		"DataTable": func(t c.Theme) *ui.Element {
			return t.DataTable("stats", "素材统计", table,
				[]c.DataColumn{{Key: "type", Label: "类型"}, {Key: "count", Label: "数量", AlignEnd: true, Numeric: true}},
				[]map[string]string{{"type": "照片", "count": "84"}, {"type": "短片", "count": "16"}, {"type": "录音", "count": "7"}})
		},
		"AreaChart": func(t c.Theme) *ui.Element {
			return t.AreaChart("visits", &area, months, []c.ChartSeries{
				{Label: "线上", Values: []float64{1040, 1960, 1530, 2750, 2300, 3040, 1980, 2450, 3360, 2570, 2860, 3520}},
				{Label: "现场", Values: []float64{570, 1150, 810, 1380, 1140, 1930, 1360, 1730, 1560, 2050, 1400, 2380}},
			}, c.ChartOptions{Title: "展览访客"})
		},
		"PieChart": func(t c.Theme) *ui.Element {
			return t.PieChart("collection", &pie, []c.ChartSlice{
				{Label: "杯", Value: 114}, {Label: "碗", Value: 72}, {Label: "盘", Value: 49}, {Label: "花器", Value: 25},
			}, c.ChartOptions{Title: "馆藏器型", CenterLabel: "藏品"})
		},
		"BarChart": func(t c.Theme) *ui.Element {
			return t.BarChart("bookings", &bar, week, []c.ChartSeries{
				{Label: "展览", Values: []float64{83, 138, 106, 174, 144, 111, 163}},
				{Label: "工作坊", Values: []float64{57, 85, 65, 103, 114, 66, 97}},
			}, c.ChartOptions{Title: "每日预约"})
		},
		"LineChart": func(t c.Theme) *ui.Element {
			return t.LineChart("views", &line, week, []c.ChartSeries{
				{Label: "本周", Values: []float64{250, 580, 420, 780, 540, 660, 920}},
				{Label: "上周", Values: []float64{150, 245, 350, 265, 470, 320, 510}, Color: t.Palette().Chart[2]},
			}, c.ChartOptions{Title: "短片播放量"})
		},
		"RadarChart": func(t c.Theme) *ui.Element {
			return t.RadarChart("glaze", &radar, []string{"光泽", "厚度", "明度", "色泽", "纹理", "透度"}, []c.ChartSeries{
				{Label: "青釉", Values: []float64{92, 66, 93, 74, 87, 94}},
				{Label: "灰釉", Values: []float64{61, 84, 53, 88, 47, 67}},
			}, c.ChartOptions{Title: "釉面比较", Max: 100})
		},
		"RadialChart": func(t c.Theme) *ui.Element {
			return t.RadialChart("progress", &radial, []c.ChartSlice{
				{Label: "拍摄", Value: 88}, {Label: "归档", Value: 72}, {Label: "陈列", Value: 54},
			}, c.ChartOptions{Title: "布展进度", Max: 100, FormatValue: func(v float64) string { return fmt.Sprintf("%g%%", v) }})
		},
		"MetricCard": func(t c.Theme) *ui.Element {
			change := 18.4
			return t.MetricCard("visits", "看展人数", "24,891", c.MetricOptions{Change: &change, Data: []float64{12, 16, 14, 22, 19, 25, 17, 22, 28, 26, 34, 31, 42}}).Width(400)
		},
		"Sparkline": func(t c.Theme) *ui.Element {
			data := [][]float64{
				{542, 654, 770, 690, 736, 885, 941, 967, 910, 823, 782, 812, 899, 1100, 1179, 1155, 1056, 1118, 1338, 1411, 1351, 1297, 1380, 1507},
				{88, 139, 152, 206, 160, 133, 231, 270, 242, 212, 275, 324, 357, 317, 411},
				{220, 156, 309, 289, 334, 416, 367, 504, 465, 587, 515, 671},
			}[period]
			sum := 0
			labels := make([]string, len(data))
			for i, n := range data {
				sum += int(n)
				switch period {
				case 0:
					labels[i] = fmt.Sprintf("%d:00", i)
				case 1:
					labels[i] = fmt.Sprintf("%d 日", 2*i+2)
				default:
					labels[i] = months[i]
				}
			}
			periods := []string{"近 24 小时", "近 30 天", "近 12 个月"}
			var actions []c.Action
			for i, v := range periods {
				actions = append(actions, c.Action{Label: v, OnSelect: func() { period = i; spark.Cursor = 0 }})
			}
			header := ui.Row("trend/header",
				ui.Label("trend/sum", fmt.Sprintf("%d,%03d", sum/1000, sum%1000)).FontSize(31),
				t.Badge("trend/badge", []string{"12.8%", "7.2%", "19.3%"}[period], c.BadgeOptions{Icon: lucide.Must("arrow-up-right")}),
				ui.Column("trend/space").Grow(1),
				t.DropdownMenu("trend/period", periods[period], &spans, actions).Width(130),
			).Gap(9).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
			return ui.Column("trend", header, t.Sparkline("trend/plot", &spark, data, labels, c.ChartOptions{Title: "画册浏览量", Height: 96})).Gap(12)
		},
		"VideoPlayer": func(t c.Theme) *ui.Element {
			return t.VideoPlayer("silk", video, c.VideoOptions{Title: "丝绸", FrameAt: silkFrame})
		},
		"AudioPlayer": func(t c.Theme) *ui.Element {
			return t.AudioPlayer("tide", audio, c.AudioOptions{Title: "潮汐", Artist: "Cera UI"}).Width(410)
		},
	}
}
