// Package split cuts a stream into the text of each of its documents and
// names the split file of each.
package split

import (
	"strings"

	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/token"

	"github.com/isindir/yeh/internal/lex"
)

const byteOrderMark = "\ufeff"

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
	// carriesContent is set on a marker line with more than a comment after
	// the marker.
	carriesContent bool
}

// Documents returns the text of each document of src for its split file,
// leaving out documents that hold only whitespace. Each is a copy of the
// document's lines and its owned comments, without bare document-end marker
// lines, and without a bare directives-end marker line unless directives
// precede it.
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

// ownedFrom returns the first line of the document that starts at line
// first: the directives before it, and the comment block directly above
// those or above that line itself. Earlier comments stay with the previous
// document, as do all comments when the previous document has nothing but a
// marker line without content above them.
func ownedFrom(lines []line, first int) int {
	between := first
	for between > 0 && (lines[between-1].kind == blank || lines[between-1].kind == comment || lines[between-1].kind == directive) {
		between--
	}
	from := first
	for i := between; i < first; i++ {
		if lines[i].kind == directive {
			from = i
			break
		}
	}
	if above := between - 1; above >= 0 && lines[above].kind == directivesEnd && !lines[above].carriesContent {
		return from
	}
	for from > between && lines[from-1].kind == comment {
		from--
	}
	return from
}

// appendDocument appends the text of lines to docs, unless they hold only
// whitespace once bare markers are dropped.
func appendDocument(docs []string, src string, lines []line) []string {
	var doc strings.Builder
	hasDirectives := false
	for _, l := range lines {
		text := src[l.start:l.end]
		hasDirectives = hasDirectives || l.kind == directive
		endsDirectives := l.kind == directivesEnd && hasDirectives
		if isBare(l.kind, text) && !endsDirectives {
			continue
		}
		doc.WriteString(text)
	}
	if strings.Trim(doc.String(), lex.Whitespace) == "" {
		return docs
	}
	return append(docs, doc.String())
}

// isBare reports whether text is a marker line with nothing else on it.
func isBare(k kind, text string) bool {
	text = strings.Trim(text, lex.Whitespace)
	return (k == directivesEnd && text == "---") || (k == documentEnd && text == "...")
}

// classify returns the lines of src with what each holds.
func classify(src string) []line {
	lines := splitLines(src)
	// The lexer takes a byte order mark for content, so it reads past one.
	bom := len(src) - len(strings.TrimPrefix(src, byteOrderMark))
	text := lex.NewSource(src[bom:])
	tokens := lexer.Tokenize(src[bom:])
	// lineStart is where text in column 0 of line i starts.
	lineStart := func(i int) int { return max(lines[i].start, bom) }

	type tokensOnLine struct {
		found, firstAtStart bool
		first               token.Type
		// hasContent is set by any token but a comment or a marker.
		hasContent bool
	}
	on := make([]tokensOnLine, len(lines))
	i := 0
	for _, sp := range lex.Locate(text, tokens) {
		start, end := bom+text.Offset(sp.Start), bom+text.Offset(sp.End)
		tk := tokens[sp.Token]
		for i < len(lines) && lines[i].end <= start {
			i++
		}
		for j := i; j < len(lines) && lines[j].start < end; j++ {
			o := &on[j]
			if !o.found {
				o.found, o.first, o.firstAtStart = true, tk.Type, start == lineStart(j)
			}
			switch tk.Type {
			case token.CommentType, token.DocumentHeaderType, token.DocumentEndType:
			default:
				o.hasContent = true
			}
		}
	}
	for i, l := range lines {
		o := on[i]
		lines[i].carriesContent = o.hasContent
		switch {
		case strings.Trim(src[l.start:l.end], lex.Whitespace) == "":
			lines[i].kind = blank
		case o.firstAtStart && o.first == token.DocumentHeaderType:
			lines[i].kind = directivesEnd
		case o.firstAtStart && o.first == token.DocumentEndType:
			lines[i].kind = documentEnd
		case o.firstAtStart && o.first == token.DirectiveType:
			lines[i].kind = directive
		case o.found && !o.hasContent:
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
