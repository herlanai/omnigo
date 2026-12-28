package ceraui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// UploadFile contains metadata only. The caller owns file access and transport.
type UploadFile struct {
	Name, Type string
	Size       int64
}
type UploadOptions struct {
	Width                float64
	MaxBytes             int64
	Locale, Hint         string
	Disabled, DragActive bool
	OnBrowse             func()
	OnFileChange         func(*UploadFile)
	OnUpload             func(UploadFile, *UploadRequest)
	OnComplete           func(UploadFile)
	OnError              func(error)
}

// UploadState must live across View calls on the UI goroutine. Clear it on
// disposal to cancel any worker using the current request context.
type UploadState struct {
	file    *UploadFile
	request *UploadRequest
	issue   string
	done    bool
	percent float64
	seconds int
}

// UploadRequest is unique for each attempt. Workers use Context for cancellation.
// Marshal Progress and Finish back to the UI goroutine, e.g. with env.RunTask.
// Calls after cancellation or replacement have no effect.
type UploadRequest struct {
	Context context.Context
	cancel  context.CancelFunc
	state   *UploadState
	options UploadOptions
}

func (s *UploadState) File() (UploadFile, bool) {
	if s.file == nil {
		return UploadFile{}, false
	}
	return *s.file, true
}
func (s *UploadState) Progress() float64 { return s.percent }
func (s *UploadState) Busy() bool        { return s.request != nil }
func (s *UploadState) Done() bool        { return s.done }
func (s *UploadState) Issue(o UploadOptions) string {
	switch s.issue {
	case "empty":
		return o.local("文件内容为空，请重新选择", "This file is empty")
	case "type":
		return o.local("仅支持 MP4 或 MOV 视频", "Choose an MP4 or MOV video")
	case "size":
		return o.local("文件超过 ", "This file exceeds ") + uploadSize(o.limit())
	case "multiple":
		return o.local("每次请选择一个视频", "Select one video at a time")
	case "failed":
		return o.local("上传失败，请重试", "Upload failed. Please retry.")
	}
	return ""
}
func (o UploadOptions) local(zh, en string) string {
	if strings.HasPrefix(strings.ToLower(o.Locale), "zh") {
		return zh
	}
	return en
}
func (o UploadOptions) limit() int64 {
	if o.MaxBytes > 0 {
		return o.MaxBytes
	}
	return 2_000_000_000
}
func uploadSize(n int64) string {
	for _, u := range []struct {
		unit   string
		factor float64
		digits int
	}{{"GB", 1e9, 100}, {"MB", 1e6, 10}, {"KB", 1e3, 10}} {
		if float64(n) >= u.factor {
			size := math.Round(float64(n)*float64(u.digits)/u.factor) / float64(u.digits)
			return strconv.FormatFloat(size, 'f', -1, 64) + " " + u.unit
		}
	}
	return fmt.Sprintf("%d B", n)
}

func (s *UploadState) Clear(o UploadOptions) {
	if s.request != nil {
		s.request.cancel()
	}
	had := s.file != nil
	*s = UploadState{}
	if had && o.OnFileChange != nil {
		o.OnFileChange(nil)
	}
}

// Select accepts the file picker result or a native drop. The previous file
// is cleared for invalid selections. Cancelling a picker leaves it unchanged.
func (s *UploadState) Select(o UploadOptions, files ...UploadFile) bool {
	if s.Busy() || o.Disabled || len(files) == 0 {
		return false
	}
	f := files[0]
	ext := strings.ToLower(filepath.Ext(f.Name))
	issue := ""
	switch {
	case len(files) != 1:
		issue = "multiple"
	case (ext != ".mp4" && ext != ".mov") || (f.Type != "" && f.Type != "video/mp4" && f.Type != "video/quicktime" && f.Type != "application/octet-stream"):
		issue = "type"
	case f.Size <= 0:
		issue = "empty"
	case f.Size > o.limit():
		issue = "size"
	}
	if issue != "" {
		s.Clear(o)
		s.issue = issue
		return false
	}
	*s = UploadState{file: &f}
	if o.OnFileChange != nil {
		copy := f
		o.OnFileChange(&copy)
	}
	return true
}

func (s *UploadState) Browse(o UploadOptions) {
	if !s.Busy() && !o.Disabled && o.OnBrowse != nil {
		o.OnBrowse()
	}
}
func (s *UploadState) Start(o UploadOptions) {
	if o.Disabled || s.Busy() {
		return
	}
	if s.file == nil {
		s.Browse(o)
		return
	}
	if s.done {
		s.Clear(o)
		return
	}
	if s.file.Size > o.limit() {
		s.Clear(o)
		s.issue = "size"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &UploadRequest{Context: ctx, cancel: cancel, state: s, options: o}
	s.request, s.issue, s.percent, s.seconds = r, "", 0, 0
	if o.OnUpload == nil {
		r.Finish(errors.New("ceraui: missing OnUpload handler"))
		return
	}
	o.OnUpload(*s.file, r)
}
func (r *UploadRequest) Progress(percent float64, secondsLeft int) {
	if r.state == nil || r.state.request != r || math.IsNaN(percent) || math.IsInf(percent, 0) {
		return
	}
	r.state.percent, r.state.seconds = max(0, min(100, percent)), max(0, secondsLeft)
}
func (r *UploadRequest) Finish(err error) {
	s := r.state
	if s == nil || s.request != r {
		return
	}
	r.cancel()
	s.request = nil
	if err != nil {
		s.percent, s.issue, s.seconds = 0, "failed", 0
		if r.options.OnError != nil {
			r.options.OnError(err)
		}
		return
	}
	s.done, s.percent, s.seconds = true, 100, 0
	if r.options.OnComplete != nil {
		r.options.OnComplete(*s.file)
	}
}

func uploadText(p *ui.Painter, r ui.Rect, text string, size float64, weight int, ink color.NRGBA, icon string, iconSize, gap float64) {
	p.WithFont(size, weight, func(q *ui.Painter) {
		if icon != "" {
			width := min(r.W, q.TextWidth(text)+iconSize+gap)
			r = middle(r, width, r.H)
			_ = q.Icon(lucide.Must(icon), ui.Rect{X: r.X, Y: r.Y + (r.H-iconSize)/2, W: iconSize, H: iconSize}, ink, 2)
			r.X += iconSize + gap
			r.W -= iconSize + gap
		}
		q.CenteredText(r, text, ink)
	})
}

// A continuous arclength parameter preserves dash spacing around corners.
func dashedOutline(p *ui.Painter, r ui.Rect, radius float64, c color.NRGBA) {
	w, h := r.W-2*radius, r.H-2*radius
	quarter := math.Pi * radius / 2
	perimeter := 2*(w+h) + 4*quarter
	if perimeter <= 0 {
		return
	}
	period := perimeter / math.Max(1, math.Round(perimeter/5))
	p.ShadeStroke(r, radius, 1.15, func(u, v float64) color.NRGBA {
		x, y := u*r.W, v*r.H
		offset := 0.
		if y > r.H/2 {
			x, y = r.W-x, r.H-y
			offset = perimeter / 2
		}
		switch {
		case x < radius && y < radius:
			offset -= math.Atan2(radius-x, radius-y) * radius
		case x > r.W-radius && y < radius:
			offset += w + math.Atan2(x-r.W+radius, radius-y)*radius
		case x < radius:
			offset -= quarter + y - radius
		case x > r.W-radius:
			offset += w + quarter + y - radius
		default:
			offset += x - radius
		}
		if math.Mod(offset+perimeter, period) > period*.55 {
			return color.NRGBA{}
		}
		return c
	})
}

func (t Theme) uploadTarget(id string, s *UploadState, o UploadOptions, w float64) *ui.Element {
	title := o.local("拖入视频文件", "Drop your video here")
	if o.DragActive {
		title = o.local("松开以添加视频", "Release to let it flow in")
	}
	note := o.local("MP4 或 MOV · 最大 "+uploadSize(o.limit()), "MP4 or MOV · "+uploadSize(o.limit())+" max")
	if o.Hint != "" {
		note += " · " + o.Hint
	}
	browse := o.local("浏览文件", "Browse files")
	return ui.Button(id, "", func() { s.Browse(o) }).Label(title+" · "+browse).Description(note).Disabled(s.Busy()).Variant(ui.Ghost).CornerRadius(.0508*w).AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		c, r := t.Palette(), a.Bounds
		t.paint(p, r, uploadWell, .0508*w)
		border := rgba(0x645a504c)
		if t.Dark {
			border = rgba(0xf9f7e542)
		}
		if a.Hovered || o.DragActive {
			border = c.Muted
		}
		dashedOutline(p, inset(r, .021*w), .036*w, border)
		y := r.Y + .094*w
		if w <= 375 {
			y = r.Y + .08*w
		}
		ring := ui.Rect{X: r.X + r.W/2 - .11*w, Y: y, W: .22 * w, H: .22 * w}
		t.paint(p, ring, uploadRing, -1)
		d := ring.W * .8185
		if a.Pressed || o.DragActive {
			d *= .94
		} else if a.Hovered {
			d *= 1.035
		}
		cap := middle(ring, d, d)
		t.paint(p, cap, uploadCap, -1)
		_ = p.Icon(lucide.Must("upload"), middle(cap, d*.266, d*.266), c.Accent, 2.45)
		y += ring.H + .02*w
		line := func(fs, leading float64, text string, weight int, ink color.NRGBA) {
			uploadText(p, ui.Rect{X: r.X + .022*w, Y: y - 3, W: r.W - .044*w, H: leading*fs + 4}, text, fs, weight, ink, "", 0, 0)
			y += leading * fs
		}
		line(max(14, .036*w), 1.29, title, 700, c.Ink)
		y += .0115 * w
		line(max(10, .025*w), 1.18, note, 500, c.Muted)
		y += .026 * w
		size, h := max(10.5, .0243*w), max(23, .0625*w)
		p.WithFont(size, 600, func(q *ui.Painter) {
			width := min(r.W, q.TextWidth(browse)+size*1.07+.068*w)
			b := ui.Rect{X: r.X + (r.W-width)/2, Y: y, W: width, H: h}
			m := browseKey
			if a.Pressed {
				m = tinyInset
			}
			t.paint(p, b, m, -1)
			uploadText(q, b, browse, size, 600, c.Ink, "folder", size*1.07, .012*w)
		})
		return true
	}, false)
}

func (t Theme) uploadTray(id string, s *UploadState, o UploadOptions, w, width, height float64) *ui.Element {
	c := t.Palette()
	f, has := s.File()
	issue := s.Issue(o)
	text := o.local("尚未选择文件", "No file in the flow yet")
	status := o.local("待上传", "Ready")
	info := strings.ToUpper(strings.TrimPrefix(filepath.Ext(f.Name), ".")) + " · " + uploadSize(f.Size)
	if s.Busy() {
		info = fmt.Sprintf("%s · %s / %s", strings.ToUpper(strings.TrimPrefix(filepath.Ext(f.Name), ".")), uploadSize(int64(float64(f.Size)*s.percent/100)), uploadSize(f.Size))
		if s.seconds > 0 {
			info += " · " + fmt.Sprintf(o.local("剩余 %d 秒", "%d sec left"), s.seconds)
		}
	} else if s.Done() {
		info = o.local("已上传", "Uploaded") + " · " + uploadSize(f.Size)
	} else {
		info += " · " + status
	}
	role := "status"
	ink := c.Muted
	if has {
		text = f.Name
	}
	if issue != "" {
		role = "alert"
		ink = c.Error
		info = issue
		if !has {
			text = issue
		}
	}
	var parts []*ui.Element
	if has {
		d := max(21, .045*w)
		name := o.local("移除文件", "Remove file")
		if s.Busy() {
			name = o.local("取消上传", "Cancel upload")
		}
		remove := t.IconButton(id+"/remove", name, lucide.X(), func() { s.Clear(o) })
		parts = append(parts, absolute(remove, width-.032*w-d, .016*w, d, d))
		progress := ui.Progress(id+"/progress", o.local("上传进度", "Upload progress"), s.percent/100)
		parts = append(parts, absolute(progress, .158*w, height-.017*w-max(7, .0237*w), width-.19*w, max(7, .0237*w)).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			if a.Part == ui.SurfaceTrack {
				t.paint(p, a.Bounds, rail, -1)
			} else {
				p.Fill(a.Bounds, rgb(0xfbf8f3), a.Bounds.H/2)
			}
			return true
		}, false))
	}
	percent := fmt.Sprintf("%d%%", int(s.percent))
	return ui.Row(id, parts...).Role(role).Label(text).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		t.paint(p, r, uploadWell, .0508*w)
		if !has {
			uploadText(p, r, text, max(11, .027*w), 500, ink, "droplet", max(11, .0278*w)*1.2, .02*w)
			return true
		}
		t.paint(p, inset(r, .0044*w), uploadCap, .0455*w)
		d := .111 * w
		box := ui.Rect{X: r.X + .0224*w, Y: r.Y + (r.H-d)/2, W: d, H: d}
		t.paint(p, box, uploadRing, .031*w)
		icon := "video"
		if s.done {
			icon = "check"
		}
		_ = p.Icon(lucide.Must(icon), middle(box, .042*w, .042*w), c.Ink, 2)
		x := r.X + .158*w
		line := ui.Rect{X: x, Y: r.Y + .009*w, W: r.W - .249*w, H: r.H * .38}
		drawLeft := func(str string, fs float64, weight int, col color.NRGBA) {
			p.WithFont(fs, weight, func(q *ui.Painter) {
				q.CenteredText(ui.Rect{X: line.X, Y: line.Y, W: min(line.W, q.TextWidth(str)+1), H: line.H}, str, col)
			})
		}
		drawLeft(f.Name, max(11, w*.0297), 700, c.Ink)
		line.Y += r.H * .29
		drawLeft(info, max(10, w*.0228), 500, ink)
		uploadText(p, ui.Rect{X: line.X + line.W, Y: line.Y, W: .068 * w, H: line.H}, percent, max(10, w*.0228), 600, c.Ink, "", 0, 0)
		return true
	}, false)
}

func (t Theme) uploadActions(id string, s *UploadState, o UploadOptions, w, width, h float64) *ui.Element {
	c := t.Palette()
	label, icon := o.local("上传", "Upload"), "arrow-up"
	if s.Busy() {
		label, icon = fmt.Sprintf(o.local("上传中  %d%%", "Uploading  %d%%"), int(s.percent)), ""
	} else if s.done {
		label, icon = o.local("已上传", "Uploaded"), "check"
	} else if s.issue == "failed" {
		label = o.local("重试", "Retry")
	}
	var parts []*ui.Element
	x := .004 * w
	if !s.Busy() && !s.done {
		x = width * .44
		cancel := ui.Button(id+"/cancel", "", func() { s.Clear(o) }).Label(o.local("取消", "Cancel")).Variant(ui.Ghost).Disabled(s.file == nil && s.issue == "")
		parts = append(parts, absolute(cancel, 0, 0, x, h).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			uploadText(p, a.Bounds, o.local("取消", "Cancel"), max(13, w*.0323), 600, c.Muted, "", 0, 0)
			return true
		}, false))
	}
	run := ui.Button(id+"/run", "", func() { s.Start(o) }).Label(label).Disabled(s.Busy()).Variant(ui.Ghost).AnimateSurface(true)
	parts = append(parts, absolute(run, x, .0035*w, width-.004*w-x, h-.008*w).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		m := uploadCap
		if a.Pressed {
			m = tinyInset
		}
		t.paint(p, a.Bounds, m, -1)
		fs := max(13, w*.0323)
		uploadText(p, a.Bounds, label, fs, 600, c.Ink, icon, fs, w*.019)
		return true
	}, false))
	return t.skin(ui.Row(id+"/actions", parts...), uploadWell, -1)
}

// UploadPanel uses the requested container width to calculate all three
// independently focusable regions. Pass the available width for compact cards.
func (t Theme) UploadPanel(id string, s *UploadState, o UploadOptions) *ui.Element {
	if s == nil {
		panic("ceraui: nil UploadState")
	}
	w := o.Width
	if w <= 0 {
		w = 500
	}
	w = min(500, max(220, w))
	left := w * .044
	rim := w * .0104
	targetH, trayH, actionsH := w*.553, w*.164, w*.1015
	if w <= 375 {
		targetH = max(.57*w, .08*w+.22*w+.02*w+max(14, .0388*w)*1.2+.0115*w+max(10, .0258*w)*1.15+.026*w+max(23, .0625*w)+.05*w)
		trayH = max(62, .171*w)
		actionsH = max(36, .1035*w)
	}
	width := w - 2*left
	y := left
	var rows []*ui.Element
	add := func(name string, child *ui.Element, h, lip, rad float64) {
		row := ui.Column(id+name, child.Height(h)).Padding(lip)
		rows = append(rows, absolute(t.skin(row, uploadRim, rad), left, y, width, h+2*lip))
		y += h + 2*lip + .028*w
	}
	add("/top", t.uploadTarget(id+"/browse", s, o, w), targetH, rim, .0605*w)
	add("/middle", t.uploadTray(id+"/tray", s, o, w, width-2*rim, trayH), trayH, rim, .0605*w)
	add("/base", t.uploadActions(id, s, o, w, width-.016*w, actionsH), actionsH, .008*w, -1)
	root := ui.Column(id, rows...).Role("group").Label(o.local("视频上传", "Video upload")).Disabled(o.Disabled).Width(w).Height(y + .012*w)
	return t.skin(root, uploadBody, .096*w)
}
