package baseui

// EditorPopover is an anchored, non-modal overlay. Its point is relative to the
// editor input, so scrolling follows the document without reserving layout space.
// Native overlay placement clamps it to the window and keeps input focus usable.
func EditorPopover(id, anchor string, point Rect, children ...*Element) *Element {
	e := Popover(id, anchor, true, nil, children...).Width(360).Padding(6).Gap(2).CornerRadius(4)
	e.passive = true
	e.pointAnchor = true
	e.pointX = point.X
	e.pointY = point.Y + point.H
	return e
}

// CompletionPopup keeps typing in the document instead of presenting a second
// command-search input. Keyboard selection is provided by CompletionState.Select.
func CompletionPopup(id, anchor string, point Rect, state *CompletionState, document *TextBuffer, items []CompletionItem, onApply func(CompletionItem)) *Element {
	if state == nil {
		panic("baseui: nil completion state")
	}
	rows := make([]*Element, 0, len(items))
	active := ""
	for _, item := range items {
		item := item
		text := item.Label
		if item.Detail != "" {
			text += "   " + item.Detail
		}
		row := Button(id+"/item/"+item.ID, text, func() {
			if state.Apply(document, item) && onApply != nil {
				onApply(item)
			}
		}).Role("option").Variant(Ghost).Height(28).FontSize(12).Disabled(item.Disabled)
		row.alignStart = true
		row.selected = state.Search.active == item.ID
		if row.selected {
			active = row.id
		}
		rows = append(rows, row)
	}
	list := ScrollArea(id+"/list", &state.Search.scroll, rows...).Height(min(224, max(28, float64(len(rows))*28))).Gap(0).OverlayScrollbars(true).AutoHideScrollbars(true).Role("listbox")
	if active != "" && state.Search.lastActive != active {
		list.RevealChild(active)
		state.Search.lastActive = active
	}
	stale := document == nil || !state.attached
	if document != nil {
		stale = stale || document.String() != state.source
	}
	return EditorPopover(id, anchor, point, list).Hidden(stale || len(items) == 0).Role("listbox")
}
