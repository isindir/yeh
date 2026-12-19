// Package split cuts a stream into the text of each of its documents.
package split

import (
	"strings"

	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/token"

	"github.com/isindir/yeh/internal/lex"
)

// kind is what a line of the stream holds, as the lexer sees it.
type kind int

const (
	blank kind = iota
	comment
	directive
	directivesEnd
	documentEnd
	content
)

// line is a line of the stream as byte offsets, its line break included.
type line struct {
	start, end int
	kind       kind
}

// Documents returns the text of each document of src for its split file,
// leaving out documents that hold only whitespace. Each is a copy of the
// document's lines and its owned comments, without bare directives-end and
// document-end marker lines.
func Documents(src string) []string {
	lines := classify(src)
	var docs []string
	from := 0
	// started is set once the current document has a marker or content, and
	// ended once it has a document-end marker.
	started, ended := false, false
	for i, l := range lines {
		if (l.kind == directivesEnd && started) || (l.kind == content && ended) {
			cut := ownedFrom(lines, i)
			docs = appendDocument(docs, src, lines[from:cut])
			from, ended = cut, false
		}
		switch l.kind {
		case directivesEnd, content:
			started = true
		case documentEnd:
			started, ended = true, true
		}
	}
	return appendDocument(docs, src, lines[from:])
}

// ownedFrom returns the first line of the document that starts at line k:
// the directives before it, and the comment block directly above those or
// above line k itself. Earlier comments stay with the previous document, as
// do all comments when the previous document is only its marker and them.
func ownedFrom(lines []line, k int) int {
	gap := k
	for gap > 0 && (lines[gap-1].kind == blank || lines[gap-1].kind == comment || lines[gap-1].kind == directive) {
		gap--
	}
	from := k
	for i := gap; i < k; i++ {
		if lines[i].kind == directive {
			from = i
			break
		}
	}
	if gap > 0 && lines[gap-1].kind == directivesEnd {
		return from
	}
	for from > gap && lines[from-1].kind == comment {
		from--
	}
	return from
}

func appendDocument(docs []string, src string, lines []line) []string {
	var doc strings.Builder
	for _, l := range lines {
		if text := src[l.start:l.end]; !isBare(l.kind, text) {
			doc.WriteString(text)
		}
	}
	if strings.Trim(doc.String(), lex.Whitespace) == "" {
		return docs
	}
	return append(docs, doc.String())
}

// isBare reports whether text is a marker line with nothing else on it.
func isBare(k kind, text string) bool {
	text = strings.TrimRight(text, lex.Whitespace)
	return (k == directivesEnd && text == "---") || (k == documentEnd && text == "...")
}

// classify returns the lines of src with what each holds.
func classify(src string) []line {
	lines := splitLines(src)
	text := lex.NewSource(src)
	tokens := lexer.Tokenize(src)
	type seen struct {
		first             token.Type
		firstAtStart, any bool
		hasContent        bool
	}
	found := make([]seen, len(lines))
	i := 0
	for _, sp := range lex.Locate(text, tokens) {
		start, end := text.Offset(sp.Start), text.Offset(sp.End)
		tk := tokens[sp.Token]
		for i < len(lines) && lines[i].end <= start {
			i++
		}
		for j := i; j < len(lines) && lines[j].start < end; j++ {
			f := &found[j]
			if !f.any {
				f.any, f.first, f.firstAtStart = true, tk.Type, start == lines[j].start
			}
			if tk.Type != token.CommentType {
				f.hasContent = true
			}
		}
	}
	for i, l := range lines {
		f := found[i]
		switch {
		case strings.Trim(src[l.start:l.end], lex.Whitespace) == "":
			lines[i].kind = blank
		case f.firstAtStart && f.first == token.DocumentHeaderType:
			lines[i].kind = directivesEnd
		case f.firstAtStart && f.first == token.DocumentEndType:
			lines[i].kind = documentEnd
		case f.firstAtStart && f.first == token.DirectiveType:
			lines[i].kind = directive
		case f.any && !f.hasContent:
			lines[i].kind = comment
		default:
			lines[i].kind = content
		}
	}
	return lines
}

// splitLines cuts src after every line break: a line feed, a carriage return
// and line feed, or a lone carriage return.
func splitLines(src string) []line {
	var lines []line
	start := 0
	for i := 0; i < len(src); i++ {
		switch {
		case src[i] == '\n':
		case src[i] == '\r' && (i+1 == len(src) || src[i+1] != '\n'):
		default:
			continue
		}
		lines = append(lines, line{start: start, end: i + 1})
		start = i + 1
	}
	if start < len(src) {
		lines = append(lines, line{start: start, end: len(src)})
	}
	return lines
}
