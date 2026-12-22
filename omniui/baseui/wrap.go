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

func (s *Surface) textLines(e *Element, width float64) (result []string) {
	lines := strings.Split(e.text, "\n")
	if !e.wrap || width <= 0 {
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
	for index, text := range lines {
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
			if e.maxLines > 0 && len(result)+1 == e.maxLines && (end < n || index+1 < len(lines)) {
				return append(result, fitLabel(line+"…", width, s.textWidth))
			}
			result = append(result, line)
			if end == n {
				break
			}
			start = end
		}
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
