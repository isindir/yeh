// Package lex finds where the visible text of each goccy/go-yaml lexer token
// is in its source.
package lex

import (
	"strings"

	"github.com/goccy/go-yaml/token"
)

const (
	// LineBreaks are the characters that end a line.
	LineBreaks = "\r\n"
	// Whitespace is never part of a token's visible text.
	Whitespace = " \t\ufeff" + LineBreaks
)

// searchWindow bounds how far past the cursor a token is looked for when the
// lexer's text and position both miss, so a lost token costs linear time.
const searchWindow = 256

// Source is the input as the lexer indexes it: one rune per character, every
// invalid UTF-8 byte its own U+FFFD, with the byte offset each rune starts at.
type Source struct {
	runes   []rune
	offsets []int
}

// NewSource indexes src.
func NewSource(src string) Source {
	s := Source{runes: make([]rune, 0, len(src)), offsets: make([]int, 0, len(src)+1)}
	for i, r := range src {
		s.runes = append(s.runes, r)
		s.offsets = append(s.offsets, i)
	}
	s.offsets = append(s.offsets, len(src))
	return s
}

// Offset returns the byte offset of rune index i, which may be the end of the
// source.
func (s Source) Offset(i int) int { return s.offsets[i] }

// Span is where the visible text of tokens[Token] is, as rune indices into
// the source.
type Span struct {
	Start, End int
	Token      int
}

// Locate returns, in source order, where the visible text of each token is.
// Tokens whose text is whitespace only or cannot be found are left out.
func Locate(text Source, tokens token.Tokens) []Span {
	var spans []Span
	cursor := 0
	for i, tk := range tokens {
		visible := []rune(strings.Trim(tk.Origin, Whitespace))
		if len(visible) == 0 {
			continue
		}
		start, end, ok := text.find(tk, visible, cursor)
		if !ok {
			continue
		}
		spans = append(spans, Span{Start: start, End: end, Token: i})
		cursor = end
	}
	return spans
}

// find returns where the visible text of tk is, searching from cursor. The
// lexer's text for a token is exact except that it drops escape sequences
// from double-quoted scalars and can be off for invalid input, where its
// position still usually holds.
func (s Source) find(tk *token.Token, visible []rune, cursor int) (start, end int, ok bool) {
	start = cursor
	for start < len(s.runes) && isWhitespace(s.runes[start]) {
		start++
	}
	if quote := quoteOf(tk.Type); quote != 0 && start < len(s.runes) && s.runes[start] == quote {
		if end := s.closingQuote(start, quote); end > 0 {
			return start, end, true
		}
	}
	if s.hasAt(start, visible) {
		return start, start + len(visible), true
	}
	if tk.Position != nil {
		if hint := tk.Position.Offset - 1; hint >= start && s.hasAt(hint, visible) {
			return hint, hint + len(visible), true
		}
	}
	limit := min(len(s.runes), start+len(visible)+searchWindow)
	for i := start + 1; i+len(visible) <= limit; i++ {
		if s.hasAt(i, visible) {
			return i, i + len(visible), true
		}
	}
	return 0, 0, false
}

func (s Source) hasAt(i int, text []rune) bool {
	if i < 0 || i+len(text) > len(s.runes) {
		return false
	}
	for j, r := range text {
		if s.runes[i+j] != r {
			return false
		}
	}
	return true
}

// closingQuote returns the index just past the quote that closes the scalar
// opened at start, or -1 when it is never closed.
func (s Source) closingQuote(start int, quote rune) int {
	for i := start + 1; i < len(s.runes); i++ {
		switch r := s.runes[i]; {
		case quote == '"' && r == '\\':
			i++
		case r == quote && quote == '\'' && i+1 < len(s.runes) && s.runes[i+1] == '\'':
			i++
		case r == quote:
			return i + 1
		}
	}
	return -1
}

// LastLineBreak returns the index of the last line break in [start, end), or
// -1 when there is none.
func (s Source) LastLineBreak(start, end int) int {
	for i := end - 1; i >= start; i-- {
		if isLineBreak(s.runes[i]) {
			return i
		}
	}
	return -1
}

// LineEnd returns the index of the first line break at or after i, or the end
// of the input.
func (s Source) LineEnd(i int) int {
	for ; i < len(s.runes); i++ {
		if isLineBreak(s.runes[i]) {
			return i
		}
	}
	return i
}

func quoteOf(t token.Type) rune {
	switch t {
	case token.DoubleQuoteType:
		return '"'
	case token.SingleQuoteType:
		return '\''
	default:
		return 0
	}
}

func isWhitespace(r rune) bool { return strings.ContainsRune(Whitespace, r) }

func isLineBreak(r rune) bool { return strings.ContainsRune(LineBreaks, r) }
