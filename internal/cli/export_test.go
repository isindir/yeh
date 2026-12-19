package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/isindir/yeh/internal/theme"
)

// PanicWhileHighlighting makes highlighting write part of any document that
// contains text and then panic, until the test ends.
func PanicWhileHighlighting(t *testing.T, text string) {
	saved := renderDocument
	renderDocument = func(w io.Writer, doc string, th theme.Theme) error {
		if strings.Contains(doc, text) {
			_, _ = io.WriteString(w, doc[:len(doc)/2])
			panic("injected failure")
		}
		return saved(w, doc, th)
	}
	t.Cleanup(func() { renderDocument = saved })
}
