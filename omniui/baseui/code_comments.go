package baseui

import "strings"

type codeLineEdit struct {
	at, remove int
	text       string
}

// Normalize common fenced-code labels. Unknown labels render as plain text.
func canonicalCodeLanguage(label string) string {
	switch lang := strings.ToLower(strings.TrimSpace(label)); lang {
	case "golang":
		return "go"
	case "py":
		return "python"
	case "rb":
		return "ruby"
	case "bash", "sh", "zsh":
		return "shell"
	case "yml":
		return "yaml"
	case "js", "jsx":
		return "javascript"
	case "ts", "tsx":
		return "typescript"
	case "rs":
		return "rust"
	case "c++", "cxx":
		return "cpp"
	case "go", "python", "ruby", "yaml", "toml", "shell", "sql", "javascript", "typescript", "rust", "c", "cpp", "java", "json":
		return lang
	default:
		return "text"
	}
}

func lineCommentPrefix(language string) string {
	switch canonicalCodeLanguage(language) {
	case "python", "ruby", "yaml", "toml", "shell":
		return "#"
	case "sql":
		return "--"
	case "go", "javascript", "typescript", "rust", "c", "cpp", "java":
		return "//"
	}
	return ""
}

func (s *CodeEditorState) toggleLineComments(source []rune, anchor, caret int, prefix string) bool {
	first, _ := codeLineRange(source, min(anchor, caret))
	last := max(anchor, caret)
	if anchor != caret && last > first && source[last-1] == '\n' {
		last--
	}
	var edits []codeLineEdit
	allCommented := true
	for line := first; line <= last; {
		_, end := codeLineRange(source, line)
		at := line
		for at < end && (source[at] == ' ' || source[at] == '\t') {
			at++
		}
		if (at < end && source[at] != '\r') || anchor == caret {
			remove := 0
			if at+len(prefix) <= end && string(source[at:at+len(prefix)]) == prefix {
				remove = len(prefix)
				if at+remove < end && source[at+remove] == ' ' {
					remove++
				}
			} else {
				allCommented = false
			}
			edits = append(edits, codeLineEdit{at: at, remove: remove})
		}
		line = end + 1
	}
	if !allCommented {
		for i := range edits {
			edits[i].remove = 0
			edits[i].text = prefix + " "
		}
	}
	return s.applyLineEdits(source, edits, anchor, caret)
}
