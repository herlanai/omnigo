package media

import (
	"errors"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/width"
)

// Pages wraps cues by display columns (wide characters occupy two) and
// divides their original time among pages. Explicit line breaks are kept.
// Overlapping cues are paginated independently.
func (c Captions) Pages(columns, lines int) (Captions, error) {
	if columns < 2 || columns > 4096 || lines < 1 || lines > 128 {
		return nil, errors.New("motion: invalid caption page size")
	}
	var out Captions
	for _, cue := range c {
		if cue.Start < 0 || cue.End <= cue.Start {
			return nil, errors.New("motion: invalid caption interval")
		}
		var rows []string
		for _, line := range strings.Split(cue.Text, "\n") {
			var row []rune
			used, space := 0, -1
			for _, ch := range line {
				w := columnWidth(ch)
				if used+w > columns {
					cut := len(row)
					if space > 0 && w == 1 && !unicode.IsSpace(ch) {
						cut = space
					}
					rows = append(rows, strings.TrimSpace(string(row[:cut])))
					row = []rune(strings.TrimSpace(string(row[cut:])))
					used = 0
					for _, r := range row {
						used += columnWidth(r)
					}
					space = -1
					if used+w > columns {
						rows = append(rows, string(row))
						row = nil
						used = 0
					}
				}
				if unicode.IsSpace(ch) {
					if len(row) == 0 {
						continue
					}
					space = len(row)
				}
				row = append(row, ch)
				used += w
			}
			if len(row) > 0 || line == "" {
				rows = append(rows, string(row))
			}
		}
		n := (len(rows) + lines - 1) / lines
		if n == 0 {
			continue
		}
		step := (cue.End - cue.Start) / time.Duration(n)
		if step <= 0 {
			return nil, errors.New("motion: caption too short for pages")
		}
		for i := range n {
			end := cue.Start + time.Duration(i+1)*step
			if i == n-1 {
				end = cue.End
			}
			out = append(out, Cue{Start: cue.Start + time.Duration(i)*step, End: end, Text: strings.Join(rows[i*lines:min(len(rows), (i+1)*lines)], "\n")})
		}
	}
	return out, nil
}

func columnWidth(r rune) int {
	if unicode.Is(unicode.Mn, r) {
		return 0
	}
	switch width.LookupRune(r).Kind() {
	case width.EastAsianFullwidth, width.EastAsianWide:
		return 2
	}
	return 1
}
