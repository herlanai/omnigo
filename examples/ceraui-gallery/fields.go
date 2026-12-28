package main

import (
	"strconv"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	c "github.com/herlanai/omnigo/omniui/ceraui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

func fieldExamples() map[string]func(c.Theme) *ui.Element {
	studio, email, password, search, note, secret := ui.NewTextBuffer(""), ui.NewTextBuffer(""), ui.NewTextBuffer(""), ui.NewTextBuffer(""), ui.NewTextBuffer(""), ui.NewTextBuffer("")
	pin := ui.NewTextBuffer("28")
	showSecret, showPassword := false, false
	num := &c.NumberFieldState{Value: 3}
	photo := c.FileInputOptions{Chinese: true}
	photo.OnChoose = func() {
		switch len(photo.Names) {
		case 0:
			photo.Names = []string{"青釉茶盏.png"}
		case 1:
			photo.Names = []string{"青釉茶盏.png", "白瓷瓶.png"}
		default:
			photo.Names = nil
		}
	}
	finish := &c.SelectionListState{Value: "satin", Chinese: true}
	city := &c.ComboboxState{}
	tags := &c.TagsInputState{Values: []string{"薄胎", "青釉"}}
	channels := &c.SelectionListState{Values: []string{"email", "sms"}, Chinese: true, Placeholder: "选择通知方式"}
	pieces := &c.TransferState{Values: []string{"jug", "cup"}, Chinese: true}
	glaze := &c.ColorPickerState{}
	scroll := &ui.ScrollState{}
	day := func(n int) ui.Date { return ui.Date{Year: 2026, Month: time.December, Day: n} }
	selection := &c.DatePickerState{Value: day(25)}
	dates := &c.DateRangeState{Start: c.DatePickerState{Value: day(25)}, End: c.DatePickerState{Value: day(31)}}
	calendar := &c.CalendarState{Value: day(25), Events: []c.CalendarEvent{
		{Date: day(3), Time: "11:00", Title: "冬季展布展"},
		{Date: day(7), Time: "10:00", Title: "陶艺家访谈"},
		{Date: day(7), Time: "14:00", Title: "工作室例会"},
		{Date: day(9), Time: "10:00", Title: "整理釉色样片"},
		{Date: day(11), Time: "17:00", Title: "拉坯练习"},
		{Date: day(14), Time: "12:30", Title: "工作室午餐"},
		{Date: day(14), Time: "17:00", Title: "拉坯练习"},
		{Date: day(16), Time: "08:00", Title: "布置展台"},
		{Date: day(18), Time: "09:00", Title: "拍摄花器"},
		{Date: day(18), Time: "13:00", Title: "选片会"},
		{Date: day(18), Time: "16:00", Title: "陶艺家访谈"},
		{Date: day(21), Time: "10:00", Title: "冬至茶会"},
		{Date: day(22), Time: "09:00", Title: "手捏陶工作坊"},
		{Date: day(23), Time: "14:00", Title: "选片会"},
		{Date: day(23), Time: "11:00", Title: "飞往东京"},
		{Date: day(25), Time: "18:00", Title: "圣诞晚餐", Location: "家里"},
		{Date: day(26), Time: "20:00", Title: "瓷乐演出"},
		{Date: day(28), Time: "14:00", Title: "选片会"},
		{Date: day(30), Time: "16:00", Title: "整理展览档案"},
		{Date: day(31), Time: "23:30", Title: "跨年聚会", Location: "屋顶"},
	}}
	return map[string]func(c.Theme) *ui.Element{
		"Field": func(t c.Theme) *ui.Element {
			return t.Field("studio", "工作室名称", t.Input("name", "名称", studio, c.InputOptions{Placeholder: "素瓷工作室"}), "将显示在作品下方。", "").Width(238)
		},
		"Input": func(t c.Theme) *ui.Element {
			icon := func(name string) *ui.Element { return ui.Icon(name, "", lucide.Must(name), ui.IconOptions{Size: 17}) }
			return ui.Column("login", t.Input("email", "邮箱地址", email, c.InputOptions{Placeholder: "邮箱地址", Leading: icon("mail")}).Width(0), t.PasswordInput("password", "密码", password, &showPassword, c.InputOptions{Placeholder: "密码", Leading: icon("lock-keyhole")}).Width(0)).Width(320).Gap(15)
		},
		"FileInput": func(t c.Theme) *ui.Element {
			return t.Field("artwork", "作品图片", t.FileInput("photos", "作品图片", photo), "", "").Width(320)
		},
		"PasswordInput": func(t c.Theme) *ui.Element {
			return t.PasswordInput("secret", "密码", secret, &showSecret, c.InputOptions{Placeholder: "密码"})
		},
		"Textarea": func(t c.Theme) *ui.Element {
			return t.Textarea("note", "作品简介", note, c.InputOptions{Placeholder: "写下作品的灵感和用料…"})
		},
		"NumberField": func(t c.Theme) *ui.Element {
			return t.NumberField("quantity", "展出件数", num, c.NumberFieldOptions{Min: 1, Max: 20})
		},
		"SearchInput": func(t c.Theme) *ui.Element {
			return t.SearchInput("search", "搜索", search, c.InputOptions{Placeholder: "搜索作品…"}).Width(270)
		},
		"PinInput": func(t c.Theme) *ui.Element { return t.PinInput("pin", "验证码", pin, 4) },
		"Select": func(t c.Theme) *ui.Element {
			return t.Select("finish", "表面质感", finish, []c.Choice{{Value: "matte", Label: "哑光"}, {Value: "satin", Label: "柔光"}, {Value: "gloss", Label: "亮光"}}, nil)
		},
		"Combobox": func(t c.Theme) *ui.Element {
			return t.Combobox("origin", "产地", city, []string{"景德镇", "龙泉", "德化", "宜兴", "潮州"}, c.InputOptions{Placeholder: "搜索产地"})
		},
		"TagsInput": func(t c.Theme) *ui.Element {
			return t.TagsInput("tags", "关键词", tags, "添加标签", nil).Width(320)
		},
		"MultiSelect": func(t c.Theme) *ui.Element {
			return t.MultiSelect("channels", "通知方式", channels, []c.Choice{{Value: "email", Label: "邮件"}, {Value: "sms", Label: "短信"}, {Value: "push", Label: "推送"}, {Value: "inbox", Label: "站内信"}}, nil).Width(320)
		},
		"Transfer": func(t c.Theme) *ui.Element {
			return t.Transfer("pieces", "参展作品", pieces, []c.Choice{{Value: "vase", Label: "花瓶"}, {Value: "jug", Label: "水壶"}, {Value: "dish", Label: "小碟"}, {Value: "cup", Label: "茶杯"}, {Value: "bowl", Label: "茶碗"}}, nil).Width(380)
		},
		"ScrollArea": func(t c.Theme) *ui.Element {
			var rows []*ui.Element
			for i, label := range []string{"薄胎碗", "青釉茶盏", "白瓷瓶", "长颈壶", "浅口盘", "盖碗", "水滴砚"} {
				rows = append(rows, ui.Label("item/"+strconv.Itoa(i), label))
			}
			return t.ScrollArea("pieces", scroll, rows...).Width(190).Height(134).Label("器物清单")
		},
		"ColorPicker": func(t c.Theme) *ui.Element { return t.ColorPicker("glaze", "釉色", glaze, c.ColorPickerOptions{}) },
		"DatePicker": func(t c.Theme) *ui.Element {
			return t.DatePicker("opening", "开展日期", selection, c.DatePickerOptions{Chinese: true, Today: day(28)})
		},
		"DateRangePicker": func(t c.Theme) *ui.Element {
			return t.DateRangePicker("exhibition", "展览日期", dates, c.DateRangeOptions{Chinese: true, Today: day(28)}).Width(350)
		},
		"Calendar": func(t c.Theme) *ui.Element {
			return t.Calendar("calendar", calendar, c.CalendarOptions{Chinese: true, Today: day(28), Width: 400})
		},
	}
}
