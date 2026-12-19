// Package stream cuts a YAML stream into documents as it is read.
package stream

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"time"
)

// Scanner reads a stream one document at a time. A document ends just before
// a directives-end marker and just after a document-end marker, both only in
// column 0, so each document is available as soon as its last line is read.
// When no line arrives for the idle time, the part of a document read so far
// is available too, and the rest of it follows as the next document.
// The documents of a stream concatenate to exactly its text.
type Scanner struct {
	lines   chan readLine
	stop    chan struct{}
	idle    *time.Timer
	wait    time.Duration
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

type readLine struct {
	text string
	err  error
}

// NewScanner returns a Scanner reading from r that makes the document read so
// far available once no line has arrived for idle. Close stops the reading.
func NewScanner(r io.Reader, idle time.Duration) *Scanner {
	s := &Scanner{
		lines: make(chan readLine, 64),
		stop:  make(chan struct{}),
		idle:  time.NewTimer(idle),
		wait:  idle,
		start: 1,
	}
	s.idle.Stop()
	go s.read(bufio.NewReader(r))
	return s
}

func (s *Scanner) read(r *bufio.Reader) {
	for {
		text, err := r.ReadString('\n')
		select {
		case s.lines <- readLine{text, err}:
		case <-s.stop:
			return
		}
		if err != nil {
			return
		}
	}
}

// Close stops reading once any read in progress returns.
func (s *Scanner) Close() { close(s.stop) }

// Scan reads up to the end of the next document, or of the part of it read
// before the input paused. It returns false at the end of the input or after
// a read error, which Err then reports. Text read before a read error is
// still returned as a document.
func (s *Scanner) Scan() bool {
	for {
		if s.done {
			return s.finishDocument()
		}
		next, ok := s.nextLine()
		if !ok {
			ready := s.finishDocument()
			s.start = s.line + 1
			return ready
		}
		if next.err != nil {
			s.done = true
			if !errors.Is(next.err, io.EOF) {
				s.err = next.err
			}
		}
		line := next.text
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

// nextLine waits for the next line, reporting false instead when a document
// is pending and no line arrives for the idle time.
func (s *Scanner) nextLine() (readLine, bool) {
	select {
	case next := <-s.lines:
		return next, true
	default:
	}
	if s.pending.Len() == 0 {
		return <-s.lines, true
	}
	s.idle.Reset(s.wait)
	defer s.idle.Stop()
	select {
	case next := <-s.lines:
		return next, true
	case <-s.idle.C:
		return readLine{}, false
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
