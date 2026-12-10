package baseui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// scanLanguageLine highlights common source formats while retaining multiline
// comment and string checkpoints for incremental updates.
func scanLanguageLine(line string, before lexicalState, language string) ([]codeRun, lexicalState) {
	if language == "" || language == "text" {
		return []codeRun{{strings.Clone(line), 0}}, lexNormal
	}
	source := strings.Clone(line)
	styles := make([]int, len(source))
	state := before
	hash := language == "python" || language == "shell" || language == "yaml" || language == "toml" || language == "ruby"
	keywords := " abstract and as async await bool break case catch class const continue def default defer delete do else elif end enum except export extends false final finally fn for from func function if implements import in inline instanceof interface is let match namespace new nil none not null of or package pass private protected public raise range return select self static struct super switch this throw trait true try type typeof union use using var virtual void while with yield "
	mark := func(a, b, style int) {
		for i := a; i < b; i++ {
			styles[i] = style
		}
	}
	for at := 0; at < len(source); {
		start := at
		if state == lexComment {
			end := strings.Index(source[at:], "*/")
			if end < 0 {
				mark(at, len(source), 3)
				break
			}
			at += end + 2
			mark(start, at, 3)
			state = lexNormal
			continue
		}
		if state == lexRaw {
			end := strings.IndexByte(source[at:], '`')
			if end < 0 {
				mark(at, len(source), 2)
				break
			}
			at += end + 1
			mark(start, at, 2)
			state = lexNormal
			continue
		}
		if strings.HasPrefix(source[at:], "/*") {
			state = lexComment
			at += 2
			mark(start, at, 3)
			continue
		}
		if strings.HasPrefix(source[at:], "//") || (hash && source[at] == '#') || (language == "sql" && strings.HasPrefix(source[at:], "--")) {
			mark(at, len(source), 3)
			break
		}
		ch := source[at]
		if ch == '"' || ch == '\'' || ch == '`' {
			at++
			closed := false
			for at < len(source) {
				if source[at] == '\\' {
					at = min(len(source), at+2)
					continue
				}
				if source[at] == ch {
					at++
					closed = true
					break
				}
				at++
			}
			mark(start, at, 2)
			if ch == '`' && !closed {
				state = lexRaw
			}
			continue
		}
		r, n := utf8.DecodeRuneInString(source[at:])
		at += n
		if unicode.IsDigit(r) {
			for at < len(source) {
				r, n = utf8.DecodeRuneInString(source[at:])
				if !unicode.IsDigit(r) && !unicode.IsLetter(r) && r != '.' && r != '_' {
					break
				}
				at += n
			}
			mark(start, at, 4)
			continue
		}
		if unicode.IsLetter(r) || r == '_' || r == '$' {
			for at < len(source) {
				r, n = utf8.DecodeRuneInString(source[at:])
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '$' {
					break
				}
				at += n
			}
			word := strings.ToLower(source[start:at])
			if strings.Contains(keywords, " "+word+" ") {
				mark(start, at, 1)
			}
			continue
		}
	}
	runs := []codeRun{}
	for at := 0; at < len(source); {
		end := at + 1
		for end < len(source) && styles[end] == styles[at] {
			end++
		}
		runs = append(runs, codeRun{source[at:end], styles[at]})
		at = end
	}
	return runs, state
}
