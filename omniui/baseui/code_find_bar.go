package baseui

import "strings"

func (s *CodeEditorState) findKey(id string, ev KeyEvent, readOnly bool) bool {
	primary := ev.Command || ev.Super
	switch {
	case primary && strings.EqualFold(ev.Key, "f"):
		if !s.Find.Open {
			if value := s.Text.Selected(); value != "" && !strings.ContainsAny(value, "\r\n") {
				s.Find.Query.Set(value)
			}
			s.Find.Open = true
		}
		target := id + "/find/query"
		b := s.Find.Query
		if ev.Alt && !readOnly {
			target = id + "/replace/value"
			b = s.Replace
		}
		b.Select(0, b.Snapshot().Summary().Runes)
		if ev.RequestFocus != nil {
			ev.RequestFocus(target)
		}
		return true
	case ev.Key == "F3" || primary && strings.EqualFold(ev.Key, "g"):
		return s.FindNext(s.Find.Query.String(), ev.Shift)
	case ev.Key == "Escape" && s.Find.Open:
		s.Find.Open = false
		return true
	}
	return false
}

func (s *CodeEditorState) findControls(id string, o *CodeEditorOptions) []*Element {
	if s.Find.Query == nil {
		s.Find.Query = NewTextBuffer("")
	}
	if s.Replace == nil {
		s.Replace = NewTextBuffer("")
	}
	if !s.Find.Open {
		s.findIndex = nil
		s.replaceError = nil
		return nil
	}
	query := s.Find.Query.String()
	f := s.search(query)
	f.published = true
	o.find = f
	selectMatch := func(i int) {
		s.replaceError = nil
		s.selectFound(s.search(s.Find.Query.String()), i)
	}
	find, input := findBar(id+"/find", &s.Find, FindBarOptions{Matches: f.count(), OnQuery: func(string) { selectMatch(0) }, OnSelect: selectMatch})
	// Escape from either text field restores document focus after the
	// host has remounted the editor without its find bar.
	closeKey := func(ev KeyEvent) bool {
		if ev.Key != "Escape" {
			return false
		}
		s.Find.Open = false
		if ev.RequestFocus != nil {
			ev.RequestFocus(id + "/input")
		}
		return true
	}
	input.Invalid(f.err != nil)
	previous := input.onKey
	input.onKey = func(ev KeyEvent) bool { return closeKey(ev) || previous(ev) }
	toggle := func(suffix, label string, flag *bool) *Element {
		return Checkbox(id+"/find/"+suffix, label, *flag, func(v bool) { *flag = v; selectMatch(0) }).Size(ControlSmall)
	}
	opts := &s.FindOptions
	a, c := s.Text.Selection()
	scope := Checkbox(id+"/find/scope", "Selection", opts.Within != nil, func(v bool) {
		if v {
			opts.Within = &CodeSelection{a, c}
		} else {
			opts.Within = nil
		}
		selectMatch(0)
	}).Disabled(a == c && opts.Within == nil).Size(ControlSmall)
	flags := Row(id+"/find/options", toggle("case", "Ignore case", &opts.IgnoreCase), toggle("word", "Whole word", &opts.WholeWord), toggle("regex", "Regex", &opts.Regexp), scope).Wrap(true).Gap(10)
	children := []*Element{find, flags}
	if !o.ReadOnly {
		replace := func(all bool) {
			if s.Find.Query.Composition() != "" || s.Replace.Composition() != "" {
				return
			}
			before := s.Text.Snapshot()
			_, s.replaceError = s.replaceFound(s.Find.Query.String(), s.Replace.String(), all)
			if o.OnChange != nil && !before.Same(s.Text.Snapshot()) {
				o.OnChange(s.Text.String())
			}
		}
		value := Input(id+"/replace/value", "Replace with", s.Replace).Grow(1)
		value.onChange = func(string) { s.replaceError = nil }
		value.onKey = func(ev KeyEvent) bool {
			if s.Replace.Composition() != "" {
				return false
			}
			if ev.Key == "Enter" && !ev.Repeat {
				replace(ev.Command)
				return true
			}
			return closeKey(ev)
		}
		children = append(children, Row(id+"/replace", value,
			Button(id+"/replace/one", "Replace", func() { replace(false) }).Disabled(f.count() == 0),
			Button(id+"/replace/all", "Replace all", func() { replace(true) }).Disabled(f.count() == 0)))
	}
	err := f.err
	if err == nil {
		err = s.replaceError
	}
	if err != nil {
		children = append(children, Text(id+"/find/error", err.Error()).Role("alert").Invalid(true))
	}
	return children
}
