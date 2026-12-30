package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

type dataDemo struct {
	area, line, bars, pie, radial, radar lc.ChartState
	audio, video                         lc.MediaState
	waveform                             []float64
	cover                                image.Image
}

func (d *dataDemo) view(name string) *ui.Element {
	days := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	switch name {
	case "MetricCard":
		growth := 18.4
		return lc.MetricCard("metric", "Visitors", "24,891", lc.MetricOptions{Change: &growth, Data: []float64{12, 16, 15, 22, 20, 25, 17, 22, 28, 26, 34, 32, 41}}).Width(321)
	case "AreaChart":
		return lc.AreaChart("area", &d.area, []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
			[]lc.ChartSeries{
				{Label: "Desktop", Values: []float64{1400, 2100, 1300, 2600, 1950, 3100, 2200, 2850, 3410, 2510, 2780, 3620}},
				{Label: "Mobile", Values: []float64{750, 1500, 900, 1450, 1010, 2020, 1280, 1780, 1550, 2230, 1350, 2360}},
			}, lc.ChartOptions{Title: "Visitors"}).Width(321)
	case "LineChart":
		return lc.LineChart("line", &d.line, days, []lc.ChartSeries{
			{Label: "This week", Values: []float64{240, 585, 410, 690, 540, 655, 920}},
			{Label: "Last week", Values: []float64{170, 260, 330, 210, 410, 340, 520}},
		}, lc.ChartOptions{Title: "Active users"}).Width(321)
	case "BarChart":
		return lc.BarChart("bars", &d.bars, days, []lc.ChartSeries{
			{Label: "Organic", Values: []float64{94, 143, 129, 180, 137, 157, 177}},
			{Label: "Paid", Values: []float64{61, 74, 72, 115, 98, 78, 114}},
		}, lc.ChartOptions{Title: "Signups"}).Width(321)
	case "PieChart":
		return lc.PieChart("pie", &d.pie, []lc.ChartSlice{{Label: "Search", Value: 1140}, {Label: "Direct", Value: 720}, {Label: "Social", Value: 480}, {Label: "Email", Value: 260}},
			lc.ChartOptions{Title: "Traffic sources", CenterLabel: "Sessions"}).Width(321)
	case "RadialChart":
		return lc.RadialChart("goals", &d.radial, []lc.ChartSlice{{Label: "Move", Value: 88}, {Label: "Train", Value: 62}, {Label: "Stand", Value: 36}},
			lc.ChartOptions{Title: "Daily goals", FormatValue: func(v float64) string { return fmt.Sprintf("%g%%", v) }}).Width(321)
	case "RadarChart":
		return lc.RadarChart("radar", &d.radar, []string{"Speed", "Reach", "Ease", "Value", "Trust", "Style"}, []lc.ChartSeries{
			{Label: "Current", Values: []float64{97, 69, 90, 72, 85, 94}},
			{Label: "Previous", Values: []float64{52, 91, 54, 86, 49, 62}},
		}, lc.ChartOptions{Title: "Product score", Max: 100}).Width(321)
	case "AudioPlayer":
		if d.audio.Duration == 0 {
			d.cover = albumCover()
			d.audio = lc.MediaState{Duration: 54 * time.Second, Volume: 1}
			for i := 0; i < 82; i++ {
				x := float64(i)
				d.waveform = append(d.waveform, .10+math.Sin(x/81*math.Pi)*(.22+.68*math.Abs(math.Cos(1.22*x)*math.Sin(.54*x))))
			}
		}
		return lc.AudioPlayer("audio", &d.audio, lc.AudioOptions{Title: "Afterglow", Artist: "Silent waveform demo", Waveform: d.waveform, Cover: d.cover}).Width(323)
	case "VideoPlayer":
		if d.video.Duration == 0 {
			d.video = lc.MediaState{Duration: 28 * time.Second, Volume: 1}
		}
		return lc.VideoPlayer("video", &d.video, lc.VideoOptions{
			Title: "Postcards at Dusk", Height: 182, DrawFrame: duskScene,
			CaptionAt: func(at time.Duration) string {
				if at < 10*time.Second {
					return "The wind falls quiet."
				}
				if at < 20*time.Second {
					return "The sun sinks behind the peaks."
				}
				return "The last light fades."
			},
		}).Width(323)
	}
	return nil
}

// Album art is generated once and then reused across playback updates.
func albumCover() image.Image {
	im := image.NewNRGBA(image.Rect(0, 0, 160, 160))
	for y := range 160 {
		for x := range 160 {
			u, v := float64(x)/160, float64(y)/160
			c := color.NRGBA{uint8(189 + 140*v), uint8(135 + 110*v), 226, 255}
			if math.Hypot(u-.67, v-.12) < .029 {
				c = color.NRGBA{255, 240, 218, 255}
			}
			for i := range 5 {
				n := float64(i)
				if v > .32+.123*n+.05*math.Sin(u*9+4*n)+.03*math.Sin(u*16+n)+.012*math.Cos(u*129+n) {
					c = color.NRGBA{uint8(142 - 28*n), uint8(99 - 19*n), uint8(186 - 30*n), 255}
				}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	return im
}

// A silent procedural scene keeps the example fully offline. The player
// supplies the same timestamp to the picture and caption callbacks.
func duskScene(p *ui.Painter, r ui.Rect, at time.Duration) {
	t := at.Seconds() / 28
	p.ShadeRounded(r, 26, func(u, v, _ float64) color.NRGBA {
		dist := math.Hypot((u-.14)*r.W/r.H, v-.47-t*.27)
		if dist < .029 {
			return color.NRGBA{255, 255, 239, 255}
		}
		light := math.Exp(-5 * dist)
		streak := .5 + .5*math.Sin(v*86+u*10+math.Sin(v*18+u*12)+t*3)
		c := color.NRGBA{uint8(min(255, 172+135*v+134*light-36*t+18*streak)), uint8(min(255, 76+104*v+154*light-33*t+21*streak)), uint8(min(255, 132+28*v+70*light-22*t+12*streak)), 255}
		for i := 0; i < 3; i++ {
			n := float64(i)
			x := u + t*.042*n
			ridge := .61 + .125*n - .21*u + .065*math.Cos(16*x+n) + .024*math.Sin(36*x+n*2) + .009*math.Cos(152*x)
			if v > ridge {
				d := math.Exp(-16 * (v - ridge))
				c = color.NRGBA{uint8(186 - 46*n + 64*d), uint8(88 - 23*n + 60*d), uint8(146 - 22*n + 17*d), 255}
			}
		}
		return c
	})
}
