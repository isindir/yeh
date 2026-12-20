package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/isindir/yeh/internal/split"
	"github.com/isindir/yeh/internal/theme"
)

// PanicWhileHighlighting makes highlighting write part of any document that
// contains trigger and then panic, until the test ends. Tests that call it
// must not run in parallel.
func PanicWhileHighlighting(t *testing.T, trigger string) {
	saved := renderDocument
	renderDocument = func(w io.Writer, doc string, th theme.Theme) error {
		if strings.Contains(doc, trigger) {
			_, _ = io.WriteString(w, doc[:len(doc)/2])
			panic("injected failure")
		}
		return saved(w, doc, th)
	}
	t.Cleanup(func() { renderDocument = saved })
}

// PanicWhileSplitting makes cutting any input that contains trigger into
// documents panic, until the test ends. Tests that call it must not run in
// parallel.
func PanicWhileSplitting(t *testing.T, trigger string) {
	saved := splitDocuments
	splitDocuments = func(src string) []string {
		if strings.Contains(src, trigger) {
			panic("injected failure")
		}
		return saved(src)
	}
	t.Cleanup(func() { splitDocuments = saved })
}

// PanicWhileNaming makes naming the split file of any document that contains
// trigger panic, until the test ends. Tests that call it must not run in
// parallel.
func PanicWhileNaming(t *testing.T, trigger string) {
	saved := nameFile
	nameFile = func(n split.Namer, index, doc string) (string, error) {
		if strings.Contains(doc, trigger) {
			panic("injected failure")
		}
		return saved(n, index, doc)
	}
	t.Cleanup(func() { nameFile = saved })
}
