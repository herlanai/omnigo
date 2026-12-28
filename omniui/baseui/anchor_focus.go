package baseui

// AllowAnchorFocus keeps a popover's anchor interactive inside its focus scope.
// Use this on a list of suggestions to continue editing the anchor input while
// the list is open. Other controls outside the popover remain inaccessible.
func (e *Element) AllowAnchorFocus(allow bool) *Element {
	e.allowAnchorFocus = allow
	return e
}
