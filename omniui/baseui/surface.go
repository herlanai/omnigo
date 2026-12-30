package baseui

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
	"golang.org/x/image/font"
)

type KeyEvent struct {
	Ctrl, Alt, Super           bool // Physical modifiers; Command retains primary-shortcut compatibility.
	Key                        string
	Shift, Command, Repeat, Up bool
	RTL                        bool
	// RequestFocus applies after the next Mount, so rebuilding a calendar month
	// or changing a panel can move focus to a not-yet-mounted control.
	RequestFocus func(string)
}
type PointerEvent struct {
	Clicks                           int // Native click count: 2 selects a word, 3 a line in code editors.
	Ctrl, Alt, Super, Command, Shift bool
	Button                           int // 0 primary, 1 secondary; other buttons are ignored.
	X, Y                             float64
	Kind                             string
} // down, move, up, cancel

type entry struct {
	element      *Element
	bounds, clip Rect
	paintClip    Rect
	disabled     bool
	modal        string
	parent       string
	rtl          bool
}
type Accessibility struct {
	CanPress, CanAdjust, CanFocus, Multiline bool
	Minimum, Maximum                         float64
	Parent                                   string
	Level                                    int
	DescribedBy                              string

	Expanded, HasPopup bool
	Controls           string

	ID, Role, Label, Description, Value                            string
	Bounds                                                         Rect
	Disabled, ReadOnly, Invalid, Focused, Checked, Mixed, Selected bool
}

// Surface owns a retained snapshot, layout and interaction state. Call its
// methods only on the owning UI goroutine. Platform drivers can use the
// accessibility snapshot and Render output without executing any browser code.
type Surface struct {
	bindings             *bindingSet
	bindingWake          func()
	renderScratch        paintcmd.Frame
	richScratch          richPaintRun
	glyphScratch         *[256]atlasGlyph
	renderer             Renderer
	tooltipsSuspended    bool
	selectPresenter      func([]MenuItem, float64, float64) bool
	contextMenuPresenter func([]MenuItem, float64, float64) bool
	frameCandidates      *surfaceFrameCandidates
	textWidths           map[textWidthKey]float64
	wrapped              map[wrapKey]wrapResult
	splitPointer         float64
	splitFirst           float64
	accessRevision       uint64
	hasBuffer            bool
	nativeIndices        []int
	nativeViews          map[*WebViewState]bool
	textFaces            map[textFaceKey]font.Face
	rasterFaces          map[textFaceKey]font.Face
	terminalFaces        map[terminalFaceKey]font.Face
	rasterScale          float64
	focusVisible         bool
	hoverListener        string
	inactive             bool
	notificationManagers map[*ToastManager]bool
	hoverStates          map[string]*hoverRuntime
	hoverCandidates      []*Element
	syncingHover         bool
	pointerKnown         bool
	pointerX, pointerY   float64
	switchStart          float64
	switchMoving         bool

	splitDrag                         string
	splitStart                        float64
	splitSavedFirst, splitSavedSecond float64

	overlays         []deferredOverlay
	layers           []string
	focusLayers      []focusLayer
	placing          string
	scrollDrag       string
	scrollHorizontal bool
	scrollGrab       float64

	width, height                             int
	theme                                     Theme
	face                                      font.Face
	ownedFace                                 bool
	root                                      *Element
	entries                                   []entry
	measures                                  map[measureKey][2]float64
	index                                     map[string]int
	focus, pressed, hover, modal, returnFocus string
	requestedFocus                            string
	closed                                    bool
	dirty                                     bool
	selections                                map[string]selectionMotion
	arrivals                                  map[string]time.Duration
	press                                     pressMotion
	now                                       time.Duration
}

type surfaceFrameCandidates struct{ frames, animations, notifications []int }

type textWidthKey struct {
	face font.Face
	text string
}

// measureKey memoizes one measure result for the current relayout pass.
type measureKey struct {
	element *Element
	width   float64
}

func NewSurface(width, height int, theme Theme) (*Surface, error) {
	return NewSurfaceWithFont(width, height, theme, nil)
}

// A supplied face is caller-owned. Default faces use Inter with lazy system
// font fallback where available. Complex-script shaping is not implemented.
func NewSurfaceWithFont(width, height int, theme Theme, face font.Face) (*Surface, error) {
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || int64(width)*int64(height) > 64_000_000 {
		return nil, errors.New("baseui: invalid surface dimensions")
	}
	for _, n := range []float64{theme.Height, theme.FontSize, theme.Radius, theme.Spacing} {
		if !finite(n) || n < 0 {
			return nil, errors.New("baseui: invalid theme metrics")
		}
	}
	if theme.MenuStyle != nil {
		style := *theme.MenuStyle
		for _, metric := range []float64{style.PanelRadius, style.ItemRadius, style.RowHeight} {
			if !finite(metric) || metric < 0 || metric > 256 {
				return nil, errors.New("baseui: invalid menu metrics")
			}
		}
		theme.MenuStyle = &style
	}
	if theme.Style > StyleLyra {
		return nil, errors.New("baseui: invalid visual style")
	}
	if theme.Height == 0 || theme.FontSize == 0 {
		return nil, errors.New("baseui: theme height and font size must be positive")
	}
	s := &Surface{width: width, height: height, theme: theme, face: face, index: make(map[string]int), measures: make(map[measureKey][2]float64), textWidths: make(map[textWidthKey]float64), wrapped: make(map[wrapKey]wrapResult), frameCandidates: &surfaceFrameCandidates{}}
	if face == nil {
		s.face = richFace(0, theme.FontSize)
		if theme.FontFamily != "" {
			s.face.Close()
			s.face = controlFontFace(theme.FontFamily, 400, theme.FontSize)
		}
		s.ownedFace = true
	}
	return s, nil
}
func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }
func (s *Surface) Close() error {
	if s.closed {
		return nil
	}
	_ = guarded(s.cancelRecording)
	s.bindingWake = nil
	s.replaceBindings(nil)
	if item, ok := s.enabled(s.pressed); ok && item.element.onPointer != nil {
		_ = guarded(func() {
			item.element.onPointer(PointerEvent{Kind: "cancel"}, item.bounds, Rect{W: float64(s.width), H: float64(s.height)})
		})
	}
	for m := range s.notificationManagers {
		m.initialized = false
		m.interacting = false
	}
	if i, ok := s.index[s.focus]; ok && s.entries[i].element.buffer != nil {
		s.entries[i].element.buffer.CancelComposition()
	}
	s.notificationManagers = nil
	_ = s.notifyPointerHover("", PointerEvent{Kind: "cancel"})
	for _, item := range s.entries {
		if item.element.onFrame != nil {
			item.element.onFrame(s.now, false, s.theme.ReduceMotion)
		}
	}
	for view := range s.nativeViews {
		view.view.Place(Rect{}, Rect{}, false, false)
	}
	s.nativeViews = nil
	s.nativeIndices = nil
	s.closed = true
	s.renderer = nil
	s.richScratch = richPaintRun{}
	s.renderScratch = paintcmd.Frame{}
	s.glyphScratch = nil
	s.root = nil
	s.selectPresenter = nil
	s.contextMenuPresenter = nil
	s.hoverStates = nil
	s.hoverCandidates = nil
	s.pointerKnown = false
	s.selections = nil
	s.arrivals = nil
	s.press = pressMotion{}
	s.entries = nil
	s.frameCandidates.frames = nil
	s.frameCandidates.animations = nil
	s.frameCandidates.notifications = nil
	clear(s.textWidths)
	clear(s.wrapped)
	clear(s.index)
	s.overlays = nil
	s.focusLayers = nil
	s.layers = nil
	s.scrollDrag = ""
	s.splitDrag = ""
	for _, face := range s.textFaces {
		_ = face.Close()
	}
	s.textFaces = nil
	for _, face := range s.terminalFaces {
		_ = face.Close()
	}
	s.terminalFaces = nil
	s.clearRasterFaces()
	if s.ownedFace {
		return s.face.Close()
	}
	return nil
}
func (s *Surface) Mount(root *Element) error {
	return s.mount(root, nil, nil)
}

// Replacing the children of an already mounted virtual list also goes
// through full tree validation, before publishing any changed rows.
func (s *Surface) mount(root, list, replacement *Element) error {
	if s.closed {
		return errors.New("baseui: closed surface")
	}
	if root == nil {
		return errors.New("baseui: root is nil")
	}
	seen := make(map[string]bool, min(1024, len(s.entries)))
	count := 0
	var bound []*Element
	var optionLists []*optionRows
	var gutterPrefixes []string
	var changes map[string]selectionMotion
	var arrivals []string
	// Unchanged custom rows are already owned and validated by this surface.
	// Include every descendant (even hidden ones) in the new tree's ID and
	// complexity checks. Stateful rows that need rebinding take the full path.
	var retain func(*Element) error
	if list != nil {
		retain = func(row *Element) error {
			count++
			if count > 100000 {
				return errors.New("baseui: tree budget exceeded")
			}
			if seen[row.id] {
				return fmt.Errorf("baseui: duplicate retained row ID %q", row.id)
			}
			seen[row.id] = true
			if row.optionRows != nil {
				optionLists = append(optionLists, row.optionRows)
			}
			if row.scrollDecor != nil && row.scrollDecor.gutter != nil {
				gutterPrefixes = append(gutterPrefixes, row.id+"/gutter/")
			}
			for _, child := range row.children {
				if err := retain(child); err != nil {
					return err
				}
			}
			return nil
		}
	}
	var copyTree func(*Element, int, bool, SurfacePainter, bool) (*Element, error)
	copyTree = func(e *Element, depth int, readOnly bool, paint SurfacePainter, motion bool) (*Element, error) {
		count++
		if depth > 128 || count > 100000 {
			return nil, errors.New("baseui: tree budget exceeded")
		}
		if e == nil || e.id == "" || seen[e.id] {
			return nil, errors.New("baseui: nil element or duplicate/empty ID")
		}
		seen[e.id] = true
		if e.hoverOptions != nil && (e.hoverOptions.show < 0 || e.hoverOptions.hide < 0) {
			return nil, errors.New("baseui: invalid hover delay")
		}
		if e.otpLength < 0 || e.otpLength > 32 {
			return nil, errors.New("baseui: invalid OTP length")
		}
		if e.otpLength > 0 && (e.buffer == nil || len(e.buffer.String()) > e.otpLength || digits(e.buffer.String()) != e.buffer.String()) {
			return nil, errors.New("baseui: invalid OTP content")
		}
		if e.otpLength > 0 {
			for _, history := range [][]textSnapshot{e.buffer.undo, e.buffer.redo} {
				for _, old := range history {
					text := old.document.String()
					if len(text) > e.otpLength || digits(text) != text {
						return nil, errors.New("baseui: OTP history contains invalid content")
					}
				}
			}
		}
		if e.kind > SplitKind || e.variant > Link {
			return nil, errors.New("baseui: invalid control kind or variant")
		}
		if e.side > Bottom || e.direction > RightToLeft {
			return nil, errors.New("baseui: invalid layout direction")
		}
		if e.kind == AspectKind && (!finite(e.ratio) || e.ratio <= 0 || len(e.children) != 1) {
			return nil, errors.New("baseui: invalid aspect ratio")
		}
		if e.kind == SplitKind {
			if e.split == nil || len(e.children) != 3 {
				return nil, errors.New("baseui: invalid split state")
			}
			for _, v := range []float64{e.split.Fraction, e.split.MinFirst, e.split.MinSecond} {
				if !finite(v) || v < 0 {
					return nil, errors.New("baseui: invalid split metric")
				}
			}
			if e.split.Fraction > 1 {
				return nil, errors.New("baseui: split fraction exceeds 1")
			}
		}
		if e.pointAnchor && (!finite(e.pointX) || !finite(e.pointY)) {
			return nil, errors.New("baseui: invalid popup position")
		}
		if e.placement > Beside {
			return nil, errors.New("baseui: invalid popup placement")
		}
		if o := e.overlayLayout; o != nil && (o.Side > Bottom || o.Align > BoxEnd ||
			!finite(o.Gap) || o.Gap < 0 || !finite(o.Inset) || o.Inset < 0) {
			return nil, errors.New("baseui: invalid overlay layout")
		}
		if e.kind == ScrollKind && (e.scroll == nil || !finite(e.scroll.X) || !finite(e.scroll.Y)) {
			return nil, errors.New("baseui: invalid scroll state")
		}
		for _, n := range []float64{e.width, e.height, e.minHeight, e.grow, e.gap, e.padding, e.textIndent, e.paddingX} {
			if !finite(n) || n < 0 {
				return nil, fmt.Errorf("baseui: invalid geometry for %s", e.id)
			}
		}
		if (e.kind == InputKind || e.kind == TextareaKind) && e.buffer == nil {
			return nil, fmt.Errorf("baseui: %s needs a TextBuffer", e.id)
		}
		out := *e
		if e.optionRows != nil {
			optionLists = append(optionLists, e.optionRows)
		}
		if e.scrollDecor != nil && e.scrollDecor.gutter != nil {
			gutterPrefixes = append(gutterPrefixes, e.id+"/gutter/")
		}
		if out.bindings != nil {
			values, err := out.readBindings()
			if err != nil {
				return nil, err
			}
			out.applyBindings(values)
			bound = append(bound, &out)
		}
		if e.kind == SliderKind {
			if _, err := Snap(out.value, e.min, e.max, e.step); err != nil {
				return nil, err
			}
		}
		if e.kind == ProgressKind && (!finite(out.value) || out.value < 0 || out.value > 1) {
			return nil, errors.New("baseui: progress must be in [0,1]")
		}
		if m, ok := s.selectionChange(e); ok {
			if changes == nil {
				changes = make(map[string]selectionMotion)
			}
			changes[e.id] = m
		}
		if out.nativeSelect != nil {
			s.bindNativeSelect(&out)
		}
		if out.surfacePainter == nil {
			out.surfacePainter = paint
			out.animateSurface = out.animateSurface || motion && (overlay(e) || e.kind == ButtonKind || e.kind == InputKind || e.reveal)
		}
		if e.surfacePainterDescendants {
			paint, motion = e.surfacePainter, e.animateSurface
		}
		if out.animateSurface && s.arriving(&out) {
			arrivals = append(arrivals, e.id)
		}
		out.applyStyle(s.theme)
		if e.hoverOptions != nil {
			h := *e.hoverOptions
			out.hoverOptions = &h
		}
		out.readOnly = e.readOnly || readOnly
		children := e.children
		if e == list {
			children = replacement.children
			out.virtualList = replacement.virtualList
		}
		out.children = make([]*Element, len(children))
		for i, c := range children {
			if e == list && c != nil {
				if at, ok := s.index[c.id]; ok && s.entries[at].element == c && canResizeSnapshot(c) {
					if err := retain(c); err != nil {
						return nil, err
					}
					out.children[i] = c
					continue
				}
			}
			child, err := copyTree(c, depth+1, out.readOnly, paint, motion)
			if err != nil {
				return nil, err
			}
			out.children[i] = child
		}
		if out.buttonGroup && out.gap == 0 {
			var prev *Element
			for _, child := range out.children {
				if child.hidden {
					continue
				}
				if child.kind != ButtonKind || child.surfacePainter != nil {
					prev = nil
					continue
				}
				if prev != nil {
					prev.joinEnd = true
					child.joinStart = true
				}
				prev = child
			}
		}
		return &out, nil
	}
	cloned, err := copyTree(root, 0, false, nil, false)
	if err != nil {
		return err
	}
	// Reserve IDs for rows that may be materialized on a later relayout.
	for _, prefix := range gutterPrefixes {
		for id := range seen {
			if strings.HasPrefix(id, prefix) {
				return fmt.Errorf("baseui: reserved gutter ID %q", id)
			}
		}
		for _, rows := range optionLists {
			if suffix, ok := strings.CutPrefix(prefix, rows.prefix); ok {
				for key := range rows.set.index {
					if strings.HasPrefix(key, suffix) {
						return fmt.Errorf("baseui: reserved gutter ID %q", rows.prefix+key)
					}
				}
			} else if strings.HasPrefix(rows.prefix, prefix) {
				return fmt.Errorf("baseui: reserved gutter ID prefix %q", rows.prefix)
			}
		}
	}
	for j, rows := range optionLists {
		for _, other := range optionLists[:j] {
			if id, conflict := rows.conflict(other); conflict {
				return fmt.Errorf("baseui: duplicate option ID %q", id)
			}
		}
		for id := range seen {
			if _, duplicate := rows.lookup(id); duplicate {
				return fmt.Errorf("baseui: duplicate option ID %q", id)
			}
		}
	}
	var validateAnchors func(*Element) error
	validateAnchors = func(e *Element) error {
		if e.kind == PopupKind && !e.hidden && (e.anchor == e.id || !seen[e.anchor]) {
			return fmt.Errorf("baseui: invalid popup anchor %q", e.anchor)
		}
		for _, c := range e.children {
			if err := validateAnchors(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := validateAnchors(cloned); err != nil {
		return err
	}
	return s.commitMount(cloned, bound, changes, arrivals)
}

func (s *Surface) commitMount(cloned *Element, bound []*Element, changes map[string]selectionMotion, arrivals []string) error {
	defer s.syncHover()
	previousInput, hadInput := s.enabled(s.focus)
	previous, hadPointer := s.enabled(s.pressed)
	previousHover, hadHover := s.enabled(s.hoverListener)
	var oldFrames []entry
	for _, item := range s.entries {
		if item.element.onFrame != nil {
			oldFrames = append(oldFrames, item)
		}
	}
	for id, m := range changes {
		if s.selections == nil {
			s.selections = make(map[string]selectionMotion)
		}
		s.selections[id] = m
	}
	s.root = cloned
	s.replaceBindings(bound)
	s.relayout()
	for _, id := range arrivals {
		if _, ok := s.index[id]; !ok {
			continue
		}
		if s.arrivals == nil {
			s.arrivals = make(map[string]time.Duration)
		}
		s.arrivals[id] = s.now
	}
	s.pruneArrivals()
	if hadInput && previousInput.element.buffer != nil {
		current, ok := s.enabled(s.focus)
		if !ok || !current.element.acceptsComposition() || current.element.buffer != previousInput.element.buffer {
			previousInput.element.buffer.CancelComposition()
		}
	}
	if hadInput && previousInput.element.shortcut != nil {
		if err := s.reconcileRecorder(previousInput.element.id, previousInput.element.shortcut); err != nil {
			return err
		}
	}
	for _, item := range oldFrames {
		if i, ok := s.index[item.element.id]; !ok || s.entries[i].element.onFrame == nil {
			item.element.onFrame(s.now, false, s.theme.ReduceMotion)
		}
	}
	if hadHover && previousHover.element.onHover != nil {
		current, ok := s.enabled(s.hoverListener)
		if !ok || current.element.readOnly || current.element.onHover == nil {
			s.hoverListener = ""
			if err := guarded(func() { previousHover.element.onHover(PointerEvent{Kind: "cancel"}, previousHover.bounds) }); err != nil {
				return err
			}
		}
	}
	if hadPointer && previous.element.onPointer != nil {
		current, ok := s.enabled(s.pressed)
		if !ok || current.element.readOnly || current.element.onPointer == nil {
			if err := guarded(func() {
				previous.element.onPointer(PointerEvent{Kind: "cancel"}, previous.bounds, Rect{W: float64(s.width), H: float64(s.height)})
			}); err != nil {
				return err
			}
			s.pressed = ""
			s.relayout()
		}
	}
	s.updateLayerFocus()
	var reveal []string
	for _, item := range s.entries {
		if item.element.revealChild != "" {
			reveal = append(reveal, item.element.revealChild)
		}
		if link := item.element.richFocus; link != nil && link.request && s.requestedFocus == "" &&
			!item.element.readOnly && !item.disabled && s.inScope(item) {
			s.requestedFocus = item.element.id
		}
	}
	for _, id := range reveal {
		s.reveal(id)
	}

	if !s.focusEligible(s.focus) {
		s.focus = ""
	}
	if _, ok := s.enabled(s.pressed); !ok {
		s.pressed = ""
	}
	if i, ok := s.index[s.scrollDrag]; !ok || s.entries[i].element.scroll == nil || s.entries[i].disabled || s.entries[i].element.readOnly {
		s.scrollDrag = ""
	}
	if i, ok := s.index[s.splitDrag]; !ok || s.entries[i].element.split == nil || s.entries[i].disabled || s.entries[i].element.readOnly {
		s.splitDrag = ""
	}
	if s.requestedFocus != "" {
		s.Focus(s.requestedFocus)
		s.requestedFocus = ""
	}
	return nil
}

func (s *Surface) lineHeight() float64 { return float64(s.face.Metrics().Height.Ceil()) + 4 }

// touch marks visual state as changed. Internal mutators call it so hosts can
// skip full rebuild-and-render passes after input events that changed nothing.
func (s *Surface) touch() { s.dirty = true; s.accessRevision++ }

// AccessibilityRevision identifies the current accessibility snapshot within
// this Surface. Zero requires a fresh snapshot because application-owned text
// buffers can change independently of Surface methods.
func (s *Surface) AccessibilityRevision() uint64 {
	if s.hasBuffer || s.closed {
		return 0
	}
	return s.accessRevision
}

// TakeDirty reports whether anything since the previous call may have changed
// the rendered output, and clears the flag. Hosts call it after input
// handling: a false result means the frame cannot differ from the last one.
// The flag is conservative — it may report changes that turn out invisible,
// never the reverse.
func (s *Surface) TakeDirty() bool {
	dirty := s.dirty
	s.dirty = false
	return dirty
}
func (s *Surface) textWidth(text string) float64 {
	return s.faceTextWidth(s.face, text)
}
func (s *Surface) faceTextWidth(face font.Face, text string) float64 {
	// Cache only short control text and framework-owned (pointer) faces. The
	// bounded cache is shared by styled Surface copies and distinguishes faces.
	if !s.ownedFace || len(text) > 256 {
		return float64(font.MeasureString(face, text).Ceil())
	}
	key := textWidthKey{face, text}
	if width, ok := s.textWidths[key]; ok {
		return width
	}
	width := float64(font.MeasureString(face, text).Ceil())
	if len(s.textWidths) >= 2048 {
		clear(s.textWidths)
	}
	s.textWidths[key] = width
	return width
}

// measure caches one measurement per element and available width for the
// current relayout pass. Layout asks for the same pair several times (parent
// sizing, grow accounting and placement), and text measurement dominates
// layout cost. Results depend only on the element, the width, and the theme
// and face, which are fixed between relayouts.
func (s *Surface) measure(e *Element, width float64) (float64, float64) {
	key := measureKey{element: e, width: width}
	if m, ok := s.measures[key]; ok {
		return m[0], m[1]
	}
	w, h := s.measureNatural(e, width)
	if !e.hidden {
		h = max(h, e.minHeight)
		if b := e.boxLayout; b != nil {
			w = max(w, b.MinWidth)
			if b.MaxWidth > 0 {
				w = min(w, b.MaxWidth)
			}
		}
	}
	s.measures[key] = [2]float64{w, h}
	return w, h
}
func (s *Surface) measureNatural(e *Element, width float64) (float64, float64) {
	switch e.kind {
	case TextKind, CheckboxKind, RadioKind, SwitchKind, InputKind, TextareaKind:
		s = s.textSurface(e)
	}
	if e.hidden || (e.toast != nil && !e.toast.active) {
		return 0, 0
	}
	w, h := e.width, e.height
	if e.menuStyled && e.kind == ScrollKind && e.optionRows == nil && s.theme.MenuStyle != nil {
		total := 0.
		count := 0
		for _, child := range e.children {
			if child.hidden || overlay(child) {
				continue
			}
			_, ch := s.measure(child, width)
			total += ch
			count++
		}
		h = max(24, min(280, total+float64(max(0, count-1))*e.gap))
	}

	if e.selectableText {
		return s.measureSelectableText(e, width)
	}
	if e.measureContent != nil {
		available := width
		if w > 0 {
			available = min(available, w)
		}
		mw, mh := e.measureContent(max(1, available))
		if w == 0 {
			w = mw
		}
		if h == 0 {
			h = mh
		}
		return w, h
	}
	if e.width > 0 {
		width = min(width, e.width)
	}
	if e.grid != nil {
		return s.measureGrid(e, width)
	}
	if e.kind == RowKind {
		var local [8]rowSize
		sizes := local[:]
		if len(e.children) > len(sizes) {
			sizes = make([]rowSize, len(e.children))
		}
		sizes = sizes[:s.rowSizes(e, contentRect(e, Rect{W: width, H: 1000000}).W, sizes)]
		cw, ch := 0., 0.
		for _, r := range sizes {
			cw += r.w
			ch = max(ch, r.h)
		}
		if w == 0 {
			w = cw + float64(max(0, len(sizes)-1))*e.gap + horizontalPadding(e)
		}
		if h == 0 {
			h = ch + verticalPadding(e)
		}
		return w, h
	}
	switch e.kind {
	case ColumnKind, CardKind, ModalKind, PopupKind, ScrollKind, RowKind:
		var cw, ch float64
		visible := 0
		for _, child := range e.children {
			if child.hidden || overlay(child) || isAbsolute(child) {
				continue
			}
			a, b := s.measure(child, contentRect(e, Rect{W: width, H: 1000000}).W)
			visible++
			if e.kind == RowKind {
				cw += a
				ch = max(ch, b)
			} else {
				cw = max(cw, a)
				ch += b
			}
		}
		if e.kind == RowKind {
			cw += float64(max(0, visible-1)) * e.gap
		} else {
			ch += float64(max(0, visible-1)) * e.gap
		}
		if w == 0 {
			w = cw + horizontalPadding(e)
		}
		if h == 0 {
			h = ch + verticalPadding(e)
		}
	case AspectKind:
		if w == 0 {
			w = width
		}
		if h == 0 {
			h = w / e.ratio
		}
	case TextKind:
		if w > 0 && h > 0 {
			return w, h
		}
		if !e.wrap && e.maxLines == 0 && !strings.Contains(e.text, "\n") {
			if w == 0 {
				w = s.textWidth(e.text)
			}
			if h == 0 {
				h = s.lineHeight()
			}
			return w, h
		}
		limit := width
		if e.width > 0 {
			limit = min(limit, e.width)
		}
		lines := s.textLines(e, limit)
		if w == 0 {
			for _, line := range lines {
				w = max(w, s.textWidth(line))
			}
			if e.wrap {
				w = min(w, max(0, limit))
			}
		}
		if h == 0 {
			h = s.lineHeight() * float64(len(lines))
		}
	case ButtonKind, BadgeKind:
		if w == 0 {
			padding := e.controlPadding
			if padding == 0 {
				padding = 12
			}
			if e.inlineLink {
				padding = 0
			}
			w = s.faceTextWidth(s.elementFace(e), e.text) + 2*padding + e.textIndent
			if e.role == "combobox" || e.disclosureMark || e.optionMark {
				w += 20
			}
		}
		if h == 0 {
			h = s.theme.Height
			if e.menuStyled && s.theme.MenuStyle != nil && s.theme.MenuStyle.RowHeight > 0 {
				h = s.theme.MenuStyle.RowHeight
			}
		}
	case CheckboxKind, RadioKind:
		if w == 0 {
			w = s.textWidth(e.text) + 32
			if e.checkWidth > 0 {
				w = e.checkWidth
				if e.text != "" {
					w += 8 + s.textWidth(e.text)
				}
			}
		}
		if h == 0 {
			h = s.theme.Height
		}
	case SwitchKind:
		if w == 0 {
			w = s.textWidth(e.text) + 52
			if e.checkWidth > 0 {
				w = e.checkWidth
				if e.text != "" {
					w += 8 + s.textWidth(e.text)
				}
			}
		}
		if h == 0 {
			h = s.theme.Height
		}
	case InputKind, TextareaKind, SliderKind:
		if w == 0 {
			w = 220
		}
		if h == 0 {
			h = s.theme.Height
		}
	default:
		if w == 0 {
			w = 100
		}
		if h == 0 {
			h = s.theme.Height
		}
	}
	return w, h
}

func (s *Surface) layout(e *Element, r, clip Rect, disabled bool, modal, parent string) {
	if e.hidden || (e.toast != nil && !e.toast.active) {
		return
	}
	disabled = disabled || e.disabled
	if e.toast != nil {
		r.X += max(-r.W*.75, min(r.W*.75, e.toast.offset))
	}
	if overlay(e) {
		if s.placing != e.id {
			s.deferOverlay(e, disabled, modal, parent)
			return
		}
		s.placing = ""
		var ok bool
		r, ok = s.placeOverlay(e)
		if !ok {
			return
		}
		if e.passive {
			if i, ok := s.index[e.anchor]; ok {
				modal = s.entries[i].modal
			}
		}
		if !e.passive {
			modal = e.id
			s.modal = e.id
			s.layers = append(s.layers, e.id)
		}
		clip = Rect{W: float64(s.width), H: float64(s.height)}
	}
	if e.buffer != nil {
		s.hasBuffer = true
	}
	if e.nativeView != nil {
		s.nativeIndices = append(s.nativeIndices, len(s.entries))
	}
	entryClip := intersect(r, clip)
	s.index[e.id] = len(s.entries)
	rtl := e.direction == RightToLeft
	if e.direction == InheritDirection && parent != "" {
		rtl = s.entries[s.index[parent]].rtl
	}
	decorationClip := clip
	if !overlay(e) {
		decorationClip = Rect{W: float64(s.width), H: float64(s.height)}
		for ancestor := parent; ancestor != ""; {
			a := s.entries[s.index[ancestor]]
			if a.element.clipContent {
				decorationClip = intersect(decorationClip, a.clip)
			}
			switch a.element.kind {
			case ScrollKind, CardKind, ModalKind, PopupKind, AspectKind:
				decorationClip = intersect(decorationClip, a.clip)
			}
			ancestor = a.parent
		}
	}
	s.entries = append(s.entries, entry{element: e, bounds: r, clip: entryClip, paintClip: decorationClip, disabled: disabled, modal: modal, parent: parent, rtl: rtl})
	if e.onFrame != nil {
		s.frameCandidates.frames = append(s.frameCandidates.frames, len(s.entries)-1)
	}
	if e.kind == SpinnerKind || e.animated || e.animating != nil {
		s.frameCandidates.animations = append(s.frameCandidates.animations, len(s.entries)-1)
	}
	if e.notifications != nil {
		s.frameCandidates.notifications = append(s.frameCandidates.notifications, len(s.entries)-1)
	}
	if e.kind == AspectKind {
		s.layout(e.children[0], r, entryClip, disabled, modal, e.id)
		return
	}
	if e.kind == SplitKind {
		s.layoutSplit(e, r, clip, disabled, modal)
		return
	}
	if e.kind == ScrollKind {
		s.layoutScroll(e, r, clip, disabled, modal)
		return
	}
	inner := contentRect(e, r)
	childClip := intersect(inner, clip)
	if e.grid != nil {
		s.layoutGrid(e, inner, childClip, disabled, modal, rtl)
		s.layoutOutOfFlow(e, inner, childClip, disabled, modal)
		return
	}
	if e.kind != ColumnKind && e.kind != RowKind && e.kind != CardKind && e.kind != ModalKind && e.kind != PopupKind {
		return
	}
	var local [8]rowSize
	var sizes []rowSize
	var fixed, grow float64
	count := 0
	if e.kind == RowKind {
		sizes = local[:]
		if len(e.children) > len(sizes) {
			sizes = make([]rowSize, len(e.children))
		}
		sizes = sizes[:s.rowSizes(e, inner.W, sizes)]
		for _, size := range sizes {
			fixed += size.original
			grow += e.children[size.index].grow
		}
		count = len(sizes)
	} else {
		for _, c := range e.children {
			if c.hidden || overlay(c) || isAbsolute(c) || (c.toast != nil && !c.toast.active) {
				continue
			}
			_, h := s.measure(c, inner.W)
			if c.boxLayout == nil || !c.boxLayout.FlexBasisZero {
				fixed += h
			}
			grow += c.grow
			count++
		}
	}
	space := inner.H
	if e.kind == RowKind {
		space = inner.W
	}
	extra := max(0, space-fixed-float64(max(0, count-1))*e.gap)
	x, y := inner.X, inner.Y
	if e.boxLayout != nil && grow == 0 {
		shift := extra * float64(e.boxLayout.Justify) / 2
		if e.kind == RowKind {
			x += shift
		} else {
			y += shift
		}
	}
	if rtl && e.kind == RowKind {
		x = inner.X + inner.W
	}
	for _, c := range e.children {
		if c.hidden || overlay(c) || isAbsolute(c) || (c.toast != nil && !c.toast.active) {
			continue
		}
		var w, h float64
		if e.kind == RowKind {
			w, h = sizes[0].w, sizes[0].h
			sizes = sizes[1:]
			if c.height == 0 {
				h = min(h, inner.H)
			}
		} else {
			w, h = s.measure(c, inner.W)
			bonus := 0.
			if grow > 0 {
				bonus = extra * c.grow / grow
			}
			if c.boxLayout != nil && c.boxLayout.FlexBasisZero {
				h = bonus
			} else {
				h += bonus
			}
			if c.width == 0 && c.kind != BadgeKind && c.role != "tablist" {
				w = inner.W
			}
		}
		if rtl && e.kind == RowKind {
			x -= w
		}
		if c.kind == ScrollKind {
			h = min(h, max(0, inner.Y+inner.H-y))
			w = min(w, inner.W)
		}
		childY := y
		childX := x
		if c.boxLayout != nil {
			if c.boxLayout.FillHeight && e.kind == RowKind {
				h = inner.H
			}
			if c.boxLayout.FillWidth && e.kind != RowKind {
				w = inner.W
			}
			if c.boxLayout.MaxWidth > 0 {
				w = min(w, c.boxLayout.MaxWidth)
			}
		}
		if e.boxLayout != nil {
			align := float64(e.boxLayout.AlignItems) / 2
			if e.kind == RowKind {
				childY = inner.Y + max(0, inner.H-h)*align
			} else {
				childX = inner.X + max(0, inner.W-w)*align
			}
		}
		if e.kind == RowKind {
			if c.kind == SeparatorKind && c.vertical && c.height == 0 {
				h = inner.H
			}
			if e.centerItems {
				childY = inner.Y + max(0, (inner.H-h)/2)
			}
		}
		s.layout(c, Rect{childX, childY, w, h}, childClip, disabled, modal, e.id)
		if e.kind == RowKind {
			if rtl {
				x -= e.gap
			} else {
				x += w + e.gap
			}
		} else {
			y += h + e.gap
		}
	}
	s.layoutOutOfFlow(e, inner, childClip, disabled, modal)
}

func (s *Surface) layoutOutOfFlow(e *Element, inner, childClip Rect, disabled bool, modal string) {
	for _, c := range e.children {
		if !c.hidden && isAbsolute(c) {
			w, h := s.measure(c, inner.W)
			b := c.boxLayout
			if b.FillWidth {
				w = max(0, inner.W-b.Left-b.Right)
			}
			if b.FillHeight {
				h = max(0, inner.H-b.Top)
			}
			x, y := inner.X+b.Left, inner.Y+b.Top
			if b.RightSet {
				x = inner.X + inner.W - w - b.Right
			}
			s.layout(c, Rect{x, y, w, h}, childClip, disabled, modal, e.id)
		}
	}
	// Modals render and hit-test above ordinary children regardless of source order.
	for _, c := range e.children {
		if overlay(c) {
			s.deferOverlay(c, disabled, modal, e.id)
		}
	}
}

func (s *Surface) Bounds(id string) (Rect, bool) {
	i, ok := s.index[id]
	if !ok {
		return Rect{}, false
	}
	return s.entries[i].bounds, true
}
func (s *Surface) Focused() string { return s.focus }

// FocusWithin reports whether the active surface's keyboard focus is on
// the mounted element or one of its descendants.
func (s *Surface) FocusWithin(id string) bool {
	if s.closed || s.inactive || id == "" {
		return false
	}
	_, ok := s.index[s.focus]
	return ok && s.within(s.focus, id)
}

func (s *Surface) changeFocus(id string) {
	// Bound traversal so malformed cyclic descriptions cannot hang input.
	for remaining := len(s.entries); remaining > 0; remaining-- {
		i, ok := s.index[id]
		if !ok {
			break
		}
		target := s.entries[i].element.focusTarget
		next, exists := s.index[target]
		if target == "" || target == id || !exists || !s.within(target, id) || !s.focusEligible(target) || !interactive(s.entries[next].element) {
			break
		}
		id = target
	}
	if s.focus == id {
		return
	}
	if i, ok := s.index[s.focus]; ok {
		e := s.entries[i].element
		if e.buffer != nil {
			e.buffer.CancelComposition()
		}
		if e.onBlur != nil {
			e.onBlur(!e.readOnly && !s.entries[i].disabled)
		}
	}
	s.focus = id
	s.touch()
}
func (s *Surface) Focus(id string) bool {
	defer s.syncHover()
	if _, ok := s.index[id]; !ok {
		s.revealOption(id)
	}
	if i, ok := s.index[id]; ok && s.focusEligible(id) && interactive(s.entries[i].element) {
		s.reveal(id)
		s.changeFocus(id)
		if e := s.entries[s.index[s.focus]].element; e.nativeView != nil && !e.readOnly {
			e.nativeView.view.Focus()
		}
		s.focusVisible = true
		s.pressed = ""
		return true
	}
	return false
}
func (s *Surface) enabled(id string) (entry, bool) {
	i, ok := s.index[id]
	if !ok {
		return entry{}, false
	}
	e := s.entries[i]
	return e, !e.disabled && s.inScope(e) && e.clip.W > 0 && e.clip.H > 0
}
func interactive(e *Element) bool {
	switch e.kind {
	case ButtonKind, CheckboxKind, SwitchKind, RadioKind, InputKind, TextareaKind, SliderKind, ScrollKind:
		return true
	}
	return e.inputMethod || e.onKey != nil || e.onContext != nil || e.onPointer != nil
}
func (s *Surface) focusNext(back bool) {
	// A selection group occupies one Tab stop. Prefer the focused member,
	// then its selected member, then the first available member.
	groups := map[string]string{}
	for _, item := range s.entries {
		e := item.element
		if e.focusGroup == "" {
			continue
		}
		if e.focusTarget != "" || !s.focusEligible(e.id) || !interactive(e) {
			continue
		}
		prior := groups[e.focusGroup]
		if prior == s.focus && prior != "" {
			continue
		}
		if prior == "" || e.id == s.focus || e.selected || e.checked {
			groups[e.focusGroup] = e.id
		}
	}
	ids := []string{}
	for _, item := range s.entries {
		e := item.element
		if e.focusTarget == "" && !e.skipTab && s.focusEligible(e.id) && interactive(e) && (e.focusGroup == "" || groups[e.focusGroup] == e.id) {
			ids = append(ids, e.id)
		}
	}
	if len(ids) == 0 {
		return
	}
	at := -1
	for i, id := range ids {
		if id == s.focus {
			at = i
			break
		}
	}
	if back {
		if at < 0 {
			at = 0
		}
		at = (at - 1 + len(ids)) % len(ids)
	} else {
		at = (at + 1) % len(ids)
	}
	s.Focus(ids[at])
}
func (s *Surface) hit(x, y float64) string {
	for i := len(s.entries) - 1; i >= 0; i-- {
		v := s.entries[i]
		if v.element.kind == CustomKind && v.element.split != nil && v.clip.W > 0 && v.clip.H > 0 && v.clip.inset(-3).Contains(x, y) {
			if _, ok := s.enabled(v.element.id); ok {
				return v.element.id
			}
		}
	}
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if e.clip.Contains(x, y) && overlay(e.element) && (e.element.hoverOptions == nil || !e.element.hoverOptions.tooltip) {
			return ""
		}
		if e.clip.Contains(x, y) && interactive(e.element) {
			if _, ok := s.enabled(e.element.id); ok {
				return e.element.id
			}
		}
	}
	return ""
}
func guarded(action func()) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("baseui: callback panic: %v", value)
		}
	}()
	if action != nil {
		action()
	}
	return
}
func (s *Surface) Pointer(ev PointerEvent) error {
	if ev.Kind == "down" {
		s.focusVisible = false
	}
	if s.closed {
		return errors.New("baseui: closed surface")
	}
	if !finite(ev.X) || !finite(ev.Y) {
		return errors.New("baseui: invalid pointer position")
	}
	defer s.trackPress(s.pressed, ev.Kind == "cancel")
	moved := ev.X != s.pointerX
	defer s.syncHover()
	if ev.Kind == "down" || ev.Kind == "leave" || ev.Kind == "cancel" {
		s.DismissTooltips()
	}
	s.pointerX, s.pointerY, s.pointerKnown = ev.X, ev.Y, ev.Kind != "cancel" && ev.Kind != "leave"
	if ev.Kind == "move" {
		s.resumeTooltipPointerEntry()
	}
	if ev.Button != 0 {
		if ev.Button == 1 && ev.Kind == "down" {
			return s.contextAt(ev.X, ev.Y)
		}
		return nil
	}
	target := s.hit(ev.X, ev.Y)
	if ev.Kind == "move" || ev.Kind == "leave" || ev.Kind == "cancel" {
		hoverTarget := target
		if ev.Kind != "move" {
			hoverTarget = ""
		}
		if err := s.notifyPointerHover(hoverTarget, ev); err != nil {
			return err
		}
	}

	if ev.Kind != "down" && s.pressed != "" {
		if item, ok := s.enabled(s.pressed); ok && item.element.onPointer != nil && !item.element.readOnly {
			if ev.Kind == "up" || ev.Kind == "cancel" {
				s.pressed = ""
			}
			err := guarded(func() { item.element.onPointer(ev, item.bounds, Rect{W: float64(s.width), H: float64(s.height)}) })
			s.relayout()
			return err
		}
	}

	switch ev.Kind {
	case "down":
		s.touch()
		if s.modal != "" {
			panel := s.entries[s.index[s.modal]]
			if !panel.bounds.Contains(ev.X, ev.Y) && !(panel.element.allowAnchorFocus && s.entries[s.index[panel.element.anchor]].bounds.Contains(ev.X, ev.Y)) {
				s.pressed = ""
				if panel.element.dismissOutside {
					return guarded(panel.element.activate)
				}
				return nil
			}
		}
		for i := len(s.entries) - 1; i >= 0; i-- {
			item := s.entries[i]
			if item.element.scroll != nil && item.clip.Contains(ev.X, ev.Y) && s.inScope(item) && s.startScrollDrag(item, ev.X, ev.Y) {
				s.pressed = ""
				return nil
			}
		}
		s.pressed = target
		s.switchStart, s.switchMoving = ev.X, false
		if target == "" {
			s.cancelRecording()
		} else if !s.RecordingShortcut() || target != s.focus+"/clear" {
			s.changeFocus(target)
		}
		if i, ok := s.index[target]; ok {
			item := s.entries[i]
			if s.toggleCodeFold(item, ev.X, ev.Y) {
				return nil
			}
			if rich := item.element.richEditor; rich != nil && (ev.Command || ev.Ctrl || ev.Super) {
				if link, ok := rich.linkAt(item, ev.X, ev.Y); ok {
					s.pressed = ""
					return guarded(func() { rich.OnLink(link) })
				}
			}
			if s.codePointerDown(item, ev) {
				return nil
			}
			if item.element.split != nil && !item.element.readOnly {
				s.splitDrag = target
				s.splitStart = item.element.split.Fraction
				s.splitSavedFirst, s.splitSavedSecond = item.element.split.FirstSize, item.element.split.SecondSize
				s.splitPointer = ev.X
				if item.element.vertical {
					s.splitPointer = ev.Y
				}
				panel := s.entries[s.index[item.parent]]
				usable, _, _ := s.splitRange(panel)
				s.splitFirst = usable * s.splitStart
				return nil
			}
		}
		if item, ok := s.enabled(target); ok && item.element.onPointer != nil && !item.element.readOnly {
			err := guarded(func() { item.element.onPointer(ev, item.bounds, Rect{W: float64(s.width), H: float64(s.height)}) })
			s.relayout()
			return err
		}
		return s.drag(ev.X, ev.Y, ev.Shift)
	case "move":
		if e, ok := s.enabled(s.pressed); ok && e.element.switchDraggable && !e.element.readOnly {
			if s.switchMoving || math.Abs(ev.X-s.switchStart) >= 4 {
				s.switchMoving = true
				s.touch()
			}
		}
		if s.splitDrag != "" {
			s.dragSplit(ev.X, ev.Y)
			return nil
		}
		if s.scrollDrag != "" {
			s.dragScroll(ev.X, ev.Y)
			return nil
		}
		if target != s.hover {
			s.hover = target
			s.touch()
		} else if moved && !s.inactive && !s.theme.ReduceMotion {
			if item, ok := s.enabled(target); ok && item.element.animateSurface && !item.element.readOnly {
				s.dirty = true
			}
		}
		return s.drag(ev.X, ev.Y, true)
	case "leave":
		s.hover = ""
		s.touch()
	case "cancel":
		s.switchMoving = false
		s.hover = ""
		s.touch()
		s.scrollDrag = ""
		if i, ok := s.index[s.splitDrag]; ok {
			s.entries[i].element.split.Fraction = s.splitStart
			if s.entries[i].element.split.PixelSize {
				s.entries[i].element.split.FirstSize = s.splitSavedFirst
				s.entries[i].element.split.SecondSize = s.splitSavedSecond
			}
			s.relayout()
		}
		s.splitDrag = ""
		s.pressed = ""
	case "up":
		s.touch()
		if s.splitDrag != "" {
			s.splitDrag = ""
			s.pressed = ""
			return nil
		}
		if s.scrollDrag != "" {
			s.scrollDrag = ""
			return nil
		}
		pressed := s.pressed
		s.pressed = ""
		if s.switchMoving {
			s.switchMoving = false
			if e, ok := s.enabled(pressed); ok && e.element.switchDraggable && !e.element.readOnly {
				if (s.switchPosition(e) >= .5) != e.element.checked {
					return guarded(e.element.activate)
				}
				return nil
			}
		}
		if pressed != "" && pressed == target {
			e, ok := s.enabled(pressed)
			if ok && !e.element.readOnly && e.element.kind != SliderKind {
				return guarded(e.element.activate)
			}
		}
	default:
		return errors.New("baseui: unknown pointer event")
	}
	return nil
}
func (s *Surface) drag(x, y float64, extend bool) error {
	e, ok := s.enabled(s.pressed)
	if !ok {
		return nil
	}
	if e.element.otpLength > 0 {
		s.selectOTP(e, x, extend)
		s.touch()
		return nil
	}
	if e.element.buffer != nil {
		if s.codePointerDrag(e, x, y) {
			return nil
		}
		if s.editorPointer(e, x, y, extend) {
			s.touch()
			return nil
		}
		if e.element.selectableText {
			s.selectPlainText(e, x, y, extend)
			s.touch()
			return nil
		}
		metrics := s.textSurface(e.element)
		b := e.element.buffer
		lines := strings.Split(inputDisplay(e.element, b.String()), "\n")
		visual := []codeVisualLine(nil)
		if e.element.codeConfig != nil {
			visual = codeRowsAt(e.element, b.String(), e.bounds.W, metrics)
			lines = make([]string, len(visual))
			for i, line := range visual {
				lines[i] = b.String()[line.Start:line.End]
			}
		}
		row := 0
		if e.element.kind == TextareaKind {
			row = max(0, min(len(lines)-1, int((y-e.bounds.Y-codeTextTop(e.element))/codeLineHeight(e.element, metrics))))
		}
		offset := 0
		for i := 0; i < row; i++ {
			offset += utf8.RuneCountInString(lines[i]) + 1
		}
		if visual != nil {
			offset = utf8.RuneCountInString(b.String()[:visual[row].Start])
		}
		inset := inputTextInset(e.element)
		local := x - e.bounds.X - inset
		if e.element.kind == InputKind {
			local += max(0, metrics.textWidth(inputDisplay(e.element, string([]rune(b.String())[:b.caret])))-(e.bounds.W-2*inset))
		}
		// Measure each rune once and accumulate prefix widths; textWidth is a
		// per-glyph advance sum, so this equals the prefix measurements the
		// naive loop takes twice per candidate column.
		runes := []rune(lines[row])
		column := len(runes)
		width := 0.0
		for i, r := range runes {
			next := width + metrics.textWidth(string(r))
			if e.element.codeConfig != nil {
				next = codeTextWidth(metrics, string(runes[:i+1]))
			}
			if local < (width+next)/2 {
				column = i
				break
			}
			width = next
		}
		caret := b.snapGrapheme(offset + column)
		anchor := caret
		if extend {
			anchor = b.anchor
		}
		b.Select(anchor, caret)
		s.touch()
		return nil
	}
	if e.element.kind != SliderKind || e.element.readOnly {
		return nil
	}
	v := e.element
	inset := 10.
	if v.sliderThumbWidth > 0 {
		inset = min(e.bounds.W, v.sliderThumbWidth) / 2
	}
	portion := max(0, min(1, (x-e.bounds.X-inset)/max(1, e.bounds.W-2*inset)))
	if e.rtl {
		portion = 1 - portion
	}
	number, _ := Snap(v.min+portion*(v.max-v.min), v.min, v.max, v.step)
	if number == v.value {
		return nil
	}
	v.value = number
	s.touch()
	return guarded(func() {
		if v.changeNumber != nil {
			v.changeNumber(number)
		}
	})
}
func (s *Surface) Key(ev KeyEvent) error {
	defer s.trackPress(s.pressed, false)
	if !ev.Up {
		s.focusVisible = true
	}
	defer s.syncHover()
	if s.closed {
		return errors.New("baseui: closed surface")
	}
	// A release with no focused control cannot activate or reveal anything.
	// Keep any dirty flag from earlier input intact.
	if ev.Up && s.focus == "" {
		return nil
	}
	s.touch()
	if recorder := s.activeRecorder(); recorder != nil {
		if err := guarded(func() { recorder.key(ev) }); err != nil {
			return err
		}
		if ev.Key == "Tab" && !ev.Up && !ev.Repeat {
			s.focusNext(ev.Shift)
		}
		return nil
	}
	if ev.Command {
		ev.Key = strings.ToUpper(ev.Key)
	}
	if !ev.Up && !ev.Repeat && (ev.Key == "ContextMenu" || ev.Key == "F10" && ev.Shift) {
		return s.contextFocused()
	}
	if ev.Key == "Tab" && !ev.Up {
		if item, ok := s.enabled(s.focus); ok && item.element.captureTab && !item.element.readOnly && !ev.Command && item.element.onKey != nil {
			handled := false
			if err := guarded(func() { handled = item.element.onKey(ev) }); err != nil {
				return err
			}
			if handled {
				return nil
			}
		}
		s.focusNext(ev.Shift)
		return nil
	}
	if ev.Key == "Escape" && !ev.Up && s.splitDrag != "" {
		return s.Pointer(PointerEvent{Kind: "cancel"})
	}
	if ev.Key == "Escape" && !ev.Up {
		if focused, ok := s.enabled(s.focus); ok && focused.element.buffer != nil && focused.element.buffer.composition != "" {
			focused.element.buffer.CancelComposition()
			return nil
		}
	}
	if ev.Key == "Escape" && !ev.Up && s.dismissHover() {
		return nil
	}
	if ev.Key == "Escape" && !ev.Up && s.modal != "" {
		return guarded(s.entries[s.index[s.modal]].element.activate)
	}
	ev.RequestFocus = func(id string) { s.requestedFocus = id }
	s.reveal(s.focus)
	e, ok := s.enabled(s.focus)
	if !ok {
		return nil
	}
	v := e.element
	if ev.Up {
		if ev.Key == "Space" && s.pressed == s.focus {
			s.pressed = ""
			if !v.readOnly {
				return guarded(v.activate)
			}
		}
		return nil
	}
	if s.splitKey(e, ev) {
		return nil
	}
	if s.scrollKey(e, ev) {
		return nil
	}
	ev.RTL = e.rtl
	// The code editor can handle navigation in its own read-only mode. If
	// read-only came from a parent, its editable callback must not run.
	if v.onKey != nil && (!v.readOnly || v.codeConfig != nil && v.codeConfig.ReadOnly) {
		handled := false
		if err := guarded(func() { handled = v.onKey(ev) }); err != nil {
			return err
		}
		if handled {
			if v.richFocus != nil && s.focus == v.id && ev.Key != "Enter" {
				s.reveal(v.id)
			}
			return nil
		}
	}
	if v.buffer != nil {
		return guarded(func() {
			var before string
			if v.onChange != nil {
				before = v.buffer.String()
			}
			handled := s.visualKey(e, ev) || v.buffer.key(ev, v.kind == TextareaKind, v.readOnly)
			if v.onChange != nil && before != v.buffer.String() {
				v.onChange(v.buffer.String())
			}
			if !handled && ev.Key == "Enter" && !ev.Repeat && v.onSubmit != nil && !v.readOnly {
				v.onSubmit()
			}
		})
	}
	if v.kind == SliderKind && !v.readOnly {
		number := v.value
		if ev.RTL {
			if ev.Key == "Left" {
				ev.Key = "Right"
			} else if ev.Key == "Right" {
				ev.Key = "Left"
			}
		}
		switch ev.Key {
		case "Left", "Down":
			number -= v.step
		case "Right", "Up":
			number += v.step
		case "Home":
			number = v.min
		case "End":
			number = v.max
		default:
			return nil
		}
		number, _ = Snap(number, v.min, v.max, v.step)
		if number != v.value {
			v.value = number
			return guarded(func() {
				if v.changeNumber != nil {
					v.changeNumber(number)
				}
			})
		}
		return nil
	}
	if !ev.Repeat && !v.readOnly {
		switch ev.Key {
		case "Enter":
			return guarded(v.activate)
		case "Space":
			s.pressed = s.focus
		}
	}
	return nil
}
func (s *Surface) TextInput(text string) error {
	e, ok := s.enabled(s.focus)
	if !ok || e.element.readOnly {
		return nil
	}
	s.touch()
	if e.element.inputMethod {
		return guarded(func() { s.replaceInput(e.element, text) })
	}
	if e.element.onText != nil {
		return guarded(func() {
			if id := e.element.onText(text, s.now); id != "" {
				s.Focus(id)
			}
		})
	}
	if e.element.buffer == nil {
		return nil
	}
	return guarded(func() { s.replaceInput(e.element, text) })
}
func (s *Surface) SetComposition(text string) {
	e, ok := s.enabled(s.focus)
	if ok && e.element.acceptsComposition() {
		e.element.buffer.SetComposition(text)
		s.touch()
	}
}
func (s *Surface) CommitComposition() error {
	e, ok := s.enabled(s.focus)
	if !ok || !e.element.acceptsComposition() {
		return nil
	}
	s.touch()
	return guarded(func() {
		text := e.element.buffer.Composition()
		if text == "" {
			return
		}
		e.element.buffer.CancelComposition()
		s.replaceInput(e.element, text)
	})
}
func (s *Surface) Accessibility() []Accessibility {
	return s.AppendAccessibility(make([]Accessibility, 0, len(s.entries)))
}

// UpdateText changes one mounted Text label. The next Mount replaces the
// snapshot. Explicit dimensions leave neighboring controls in place.
func (s *Surface) UpdateText(id, text string) error {
	i, ok := s.index[id]
	if s.closed || !ok || s.entries[i].element.kind != TextKind {
		return errors.New("baseui: expected mounted text")
	}
	e := s.entries[i].element
	if e.text == text {
		return nil
	}
	if !e.explicitLabel && e.label == e.text {
		e.label = text
	}
	e.text = text
	if e.width == 0 || e.height == 0 {
		s.relayout()
		s.syncHover()
	} else {
		s.touch()
	}
	return nil
}

// AppendAccessibility appends a snapshot to caller-owned storage.
func (s *Surface) AppendAccessibility(out []Accessibility) []Accessibility {
	for _, item := range s.entries {
		if item.element.role != "" {
			out = append(out, s.accessibilityEntry(item))
		}
	}
	return out
}

// AccessibilityByID reads one mounted control without collecting the full tree.
func (s *Surface) AccessibilityByID(id string) (Accessibility, bool) {
	i, ok := s.index[id]
	if s.closed || !ok || s.entries[i].element.role == "" {
		return Accessibility{}, false
	}
	return s.accessibilityEntry(s.entries[i]), true
}

func (s *Surface) accessibilityEntry(item entry) Accessibility {
	e := item.element
	value := ""
	if e.kind == TextKind {
		value = e.text
	}
	if e.shortcut != nil {
		value = e.shortcut.Shortcut.Accelerator()
	}
	if e.adjustable() {
		value = fmt.Sprint(e.value)
	}
	if e.buffer != nil {
		value = inputDisplay(e, e.buffer.String())
	}
	describedBy := ""
	for _, candidate := range s.hoverCandidates {
		if candidate.hoverOptions.tooltip && candidate.anchor == e.id {
			if _, visible := s.index[candidate.id]; visible {
				describedBy = candidate.id
				break
			}
		}
	}
	parent := item.parent
	for parent != "" {
		i, ok := s.index[parent]
		if !ok {
			parent = ""
			break
		}
		if s.entries[i].element.role != "" {
			break
		}
		parent = s.entries[i].parent
	}
	return Accessibility{Parent: parent, CanPress: e.activate != nil, CanAdjust: e.adjustable(), CanFocus: interactive(e), Multiline: e.kind == TextareaKind, Minimum: e.min, Maximum: e.max, DescribedBy: describedBy, ID: e.id, Role: e.role, Label: e.label, Description: e.description, Value: value, Bounds: item.bounds, Level: e.treeLevel, Expanded: e.expanded, HasPopup: e.controls != "", Controls: e.controls, Disabled: item.disabled || !s.inScope(item), ReadOnly: e.readOnly, Invalid: e.invalid, Focused: s.focus == e.id, Checked: e.checked, Mixed: e.mixed, Selected: e.selected}
}
func (s *Surface) Advance(now time.Duration) error {
	return s.advance(now, true)
}

// AdvanceForInput updates clocks and callbacks when the host already has a
// continuous frame scheduled. Mere animation time does not invalidate the
// mounted tree in response to a pointer move. Input changes still mark it dirty.
func (s *Surface) AdvanceForInput(now time.Duration) error {
	return s.advance(now, false)
}

func (s *Surface) advance(now time.Duration, animationFrame bool) error {
	if s.closed {
		return errors.New("baseui: closed surface")
	}
	if now < s.now {
		return errors.New("baseui: animation time cannot move backwards")
	}
	if interval := s.focusInterval(); interval > 0 && s.now/interval != now/interval {
		s.touch()
	}
	s.now = now
	if len(s.arrivals) > 0 {
		s.pruneArrivals()
		s.dirty = true
	}
	if s.press.id != "" {
		s.prunePress()
		s.dirty = true
	}
	if len(s.selections) > 0 {
		s.pruneSelections()
		s.touch()
	}
	ranFrames := false
	for _, index := range s.frameCandidates.frames {
		item := s.entries[index]
		if item.element.onFrame != nil {
			ranFrames = true
			if err := guarded(func() {
				item.element.onFrame(now, !s.inactive && !item.disabled && !item.element.readOnly && item.clip.W > 0 && item.clip.H > 0, s.theme.ReduceMotion)
			}); err != nil {
				return err
			}
		}
	}
	// Time-based visuals (spinners, animations, timed callbacks) may differ now.
	if ranFrames {
		s.touch()
	} else if animationFrame && s.NeedsAnimation() {
		// Advancing the paint clock alone does not change AX roles or values.
		s.dirty = true
	}
	s.syncHover()
	return nil
}
func (s *Surface) focusInterval() time.Duration {
	if s.inactive || s.theme.ReduceMotion || s.focus == "" {
		return 0
	}
	if i, ok := s.index[s.focus]; ok {
		item := &s.entries[i]
		if !item.disabled && item.clip.W > 0 && item.clip.H > 0 {
			return item.element.focusInterval
		}
	}
	return 0
}

func (s *Surface) NeedsAnimation() bool {
	if s.theme.ReduceMotion || s.inactive {
		return false
	}
	if len(s.arrivals) > 0 || len(s.selections) > 0 || s.press.id != "" {
		return true
	}
	for _, index := range s.frameCandidates.animations {
		e := s.entries[index]
		if (e.element.kind == SpinnerKind || e.element.animated || e.element.animating != nil && !e.disabled && !e.element.readOnly && e.element.animating()) && e.clip.W > 0 && e.clip.H > 0 {
			return true
		}
	}
	return false
}

func Snap(value, min, max, step float64) (float64, error) {
	if !finite(value) || !finite(min) || !finite(max) || !finite(step) || max < min || step <= 0 {
		return 0, errors.New("baseui: invalid numeric range")
	}
	value = math.Max(min, math.Min(max, value))
	number := min + math.Round((value-min)/step)*step
	if !finite(number) {
		return 0, errors.New("baseui: numeric range overflow")
	}
	return math.Max(min, math.Min(max, number)), nil
}
