package cli

import (
	"io"
	"strings"
	"testing"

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
