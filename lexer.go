package validator

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:generate go tool goyacc -l -v "" -o out.go lexer.y

// Parse parses a validation expression. Prefix ! negates the next predicate or parenthesized group.
// AND (&&) and OR (||) group left to right unless parentheses override the order.
// Identifiers and function arguments retain their source order.
func Parse(input string) (StmtNode, error) {
	l := &lex{input: input}
	yyParse(l)
	if l.err != nil {
		return nil, l.err
	}
	return l.root, nil
}

type lex struct {
	input string
	pos   int // next byte to read
	start int // first byte of the current token
	err   error
	root  StmtNode
}

var keywords = map[string]int{
	"and": kwAnd, "or": kwOr, "min": kwMin, "max": kwMax,
	"range": kwRange, "length": kwLength, "notnil": kwNotNil, "notblank": kwNotBlank,
	"oneof": kwOneOf, "notin": kwNotIn,
	"startswith": kwStartsWith, "endswith": kwEndsWith, "regexp": kwRegexp,
}

func (l *lex) Lex(v *yySymType) int {
	for l.pos < len(l.input) {
		l.start = l.pos
		ch, size := utf8.DecodeRuneInString(l.input[l.pos:])
		l.pos += size
		switch ch {
		case '(':
			return LPAREN
		case ')':
			return RPAREN
		case ',':
			return COMMA
		case '=':
			return EQ
		case '!':
			return BANG
		case '&', '|':
			if l.pos == len(l.input) || l.input[l.pos] != byte(ch) {
				l.Error(fmt.Sprintf("expected %c%c", ch, ch))
				return 0
			}
			l.pos++
			if ch == '&' {
				return kwAnd
			}
			return kwOr
		case '\'', '"':
			return l.quoted(byte(ch), v)
		}
		switch {
		case unicode.IsSpace(ch):
			continue
		case unicode.IsLetter(ch) || ch == '_':
			for l.pos < len(l.input) {
				next, n := utf8.DecodeRuneInString(l.input[l.pos:])
				if !unicode.IsLetter(next) && !unicode.IsDigit(next) && next != '_' {
					break
				}
				l.pos += n
			}
			v.pos = l.start + 1
			v.s = l.input[l.start:l.pos]
			if token, ok := keywords[strings.ToLower(v.s)]; ok {
				return token
			}
			return tName
		case ch == '-' || ('0' <= ch && ch <= '9'):
			for l.pos < len(l.input) && l.input[l.pos] >= '0' && l.input[l.pos] <= '9' {
				l.pos++
			}
			n, err := strconv.ParseInt(l.input[l.start:l.pos], 10, 64)
			if err != nil {
				l.Error("invalid integer")
				return 0
			}
			v.i = n
			return tNumber
		default:
			l.Error(fmt.Sprintf("unexpected character %q", ch))
			return 0
		}
	}
	l.start = l.pos
	return 0
}

func (l *lex) quoted(quote byte, v *yySymType) int {
	var value strings.Builder
	for l.pos < len(l.input) {
		if l.input[l.pos] == quote {
			l.pos++
			v.s = value.String()
			return tString
		}
		ch, multibyte, rest, err := strconv.UnquoteChar(l.input[l.pos:], quote)
		if err != nil {
			l.Error("invalid escape in string")
			return 0
		}
		if multibyte {
			value.WriteRune(ch)
		} else {
			value.WriteByte(byte(ch))
		}
		l.pos = len(l.input) - len(rest)
	}
	l.Error("unterminated string")
	return 0
}

func (l *lex) Error(message string) {
	if l.err == nil {
		l.err = fmt.Errorf("at byte %d: %s", l.start+1, message)
	}
}
