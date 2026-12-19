// Package stream cuts a YAML stream into documents as it is read.
package stream

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

// Scanner reads a stream one document at a time. A document ends just before
// a directives-end marker and just after a document-end marker, both only in
// column 0, so each document is available as soon as its last line is read.
// The documents of a stream concatenate to exactly its text.
type Scanner struct {
	r       *bufio.Reader
	pending strings.Builder
	// line is the number of lines read so far; start is the line the
	// pending document starts on.
	line, start int
	doc         string
	docLine     int
	err         error
	// done is set once the input is exhausted or failed.
	done bool
}

// NewScanner returns a Scanner reading from r.
func NewScanner(r io.Reader) *Scanner {
	return &Scanner{r: bufio.NewReader(r), start: 1}
}

// Scan reads up to the end of the next document. It returns false at the end
// of the input or after a read error, which Err then reports. Text read before
// a read error is still returned as a document.
func (s *Scanner) Scan() bool {
	for {
		if s.done {
			return s.finishDocument()
		}
		line, err := s.r.ReadString('\n')
		if err != nil {
			s.done = true
			if !errors.Is(err, io.EOF) {
				s.err = err
			}
		}
		if line == "" {
			continue
		}
		s.line++
		ready := false
		switch {
		case isMarker(line, "---"):
			ready = s.finishDocument()
			s.start = s.line
			s.pending.WriteString(line)
		case isMarker(line, "..."):
			s.pending.WriteString(line)
			ready = s.finishDocument()
			s.start = s.line + 1
		default:
			s.pending.WriteString(line)
		}
		if ready {
			return true
		}
	}
}

// Document returns the text of the document found by the last Scan.
func (s *Scanner) Document() string { return s.doc }

// Line returns the line of the stream on which the document found by the last
// Scan starts, counting from 1.
func (s *Scanner) Line() int { return s.docLine }

// Err returns the read error that ended scanning, if any.
func (s *Scanner) Err() error { return s.err }

// finishDocument makes the pending text the current document, reporting false
// when there is none.
func (s *Scanner) finishDocument() bool {
	if s.pending.Len() == 0 {
		return false
	}
	s.doc, s.docLine = s.pending.String(), s.start
	s.pending.Reset()
	return true
}

// isMarker reports whether line is the marker followed by a space, a tab, a
// line break or the end of the input.
func isMarker(line, marker string) bool {
	rest, ok := strings.CutPrefix(line, marker)
	return ok && (rest == "" || strings.ContainsRune(" \t\r\n", rune(rest[0])))
}
