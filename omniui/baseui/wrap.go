package baseui

import "strings"

// Index grapheme boundaries once per logical line. For ASCII, a cluster is
// one byte and the index is implicit.
type clusterLine struct {
	text string
	ends []int
}

func (l clusterLine) count() int {
	if l.ends == nil {
		return len(l.text)
	}
	return len(l.ends)
}
func (l clusterLine) at(i int) int {
	if i == 0 || l.ends == nil {
		return i
	}
	return l.ends[i-1]
}

// Find the fitting prefix by doubling the search window. A narrow column
// never measures half of a huge remaining paragraph on every visual line.
func (l clusterLine) fit(start int, width float64, measure func(string) float64) int {
	lo, n := start, l.count()
	hi := min(n, start+8)
	x := l.at(start)
	for hi > lo && measure(l.text[x:l.at(hi)]) <= width {
		lo = hi
		hi = min(n, start+2*(hi-start))
	}
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if measure(l.text[x:l.at(mid)]) <= width {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

type wrapKey struct {
	textWidthKey
	maxLines int
}
type wrapResult struct {
	source string
	width  float64
	lines  []string
}

// Lines are borrowed for the current measurement or paint. Keep the latest
// width per paragraph so relayout and paint share the line breaks. Never
// cache caller-supplied faces or unbounded documents.
func (s *Surface) textLines(e *Element, width float64) []string {
	if !e.wrap || width <= 0 {
		lines := strings.Split(e.text, "\n")
		if e.maxLines > 0 && len(lines) > e.maxLines {
			lines = lines[:e.maxLines]
			if e.maxLines > 1 {
				lines[len(lines)-1] = fitLabel(lines[len(lines)-1]+"…", width, s.textWidth)
			}
		}
		if e.maxLines == 1 {
			lines[0] = fitLabel(lines[0], width, s.textWidth)
		}
		return lines
	}
	if !s.ownedFace || len(e.text) > 4096 || s.wrapped == nil {
		return s.wrapLines(e.text, e.maxLines, width, nil)
	}
	key := wrapKey{textWidthKey{s.face, e.text}, e.maxLines}
	entry, ok := s.wrapped[key]
	if ok && entry.width == width {
		return entry.lines
	}
	if !ok {
		// Paragraphs are often slices of a much larger source string.
		key.text = strings.Clone(key.text)
	} else {
		// Use the same bounded backing string when the viewport changes.
		key.text = entry.source
	}
	lines := s.wrapLines(key.text, e.maxLines, width, entry.lines[:0])
	if cap(lines) > 512 {
		delete(s.wrapped, key)
		return lines
	}
	if !ok && len(s.wrapped) >= 128 {
		clear(s.wrapped)
	}
	s.wrapped[key] = wrapResult{source: key.text, width: width, lines: lines}
	return lines
}

func (s *Surface) wrapLines(source string, maxLines int, width float64, result []string) []string {
	for {
		text, rest, more := strings.Cut(source, "\n")
		l := clusterLine{text, clusterEnds(text)}
		n := l.count()
		for start := 0; ; {
			end := start
			if start < n {
				end = max(start+1, l.fit(start, width, s.textWidth))
				if end < n {
					for j := end - 1; j > start; j-- {
						if text[l.at(j)] == ' ' {
							end = j + 1
							break
						}
					}
				}
			}
			line := text[l.at(start):l.at(end)]
			if maxLines > 0 && len(result)+1 == maxLines && (end < n || more) {
				return append(result, fitLabel(line+"…", width, s.textWidth))
			}
			result = append(result, line)
			if end == n {
				break
			}
			start = end
		}
		if !more {
			break
		}
		source = rest
	}
	return result
}

func fitLabel(text string, width float64, measure func(string) float64) string {
	if measure(text) <= width {
		return text
	}
	const suffix = "..."
	if measure(suffix) > width {
		return ""
	}
	l := clusterLine{text, clusterEnds(text)}
	end := l.fit(0, width, func(prefix string) float64 { return measure(prefix + suffix) })
	return text[:l.at(end)] + suffix
}
