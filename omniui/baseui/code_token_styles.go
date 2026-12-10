package baseui

import (
	"go/token"
	"strings"
)

// Semantic classes supplement lexical strings/comments without introducing
// parser dependencies or changing source text.
func goCodeTokenStyle(tok token.Token, literal, following string) int {
	switch {
	case tok.IsKeyword():
		return 1
	case tok == token.STRING || tok == token.CHAR:
		return 2
	case tok == token.COMMENT:
		return 3
	case tok == token.INT || tok == token.FLOAT || tok == token.IMAG:
		return 4
	case tok == token.IDENT:
		if literal == "nil" || literal == "true" || literal == "false" || literal == "iota" {
			return 8
		}
		if strings.Contains(" bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr any comparable ", " "+literal+" ") {
			return 5
		}
		if strings.HasPrefix(strings.TrimLeft(following, " \t"), "(") {
			return 6
		}
	case tok.IsOperator():
		if !strings.Contains("()[]{},.;", tok.String()) {
			return 7
		}
	}
	return 0
}
