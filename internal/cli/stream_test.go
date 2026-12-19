package cli_test

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/isindir/yeh/internal/cli"
)

func TestShowsEachDocumentAsSoonAsItIsComplete(t *testing.T) {
	stdin, input := io.Pipe()
	output, stdout := io.Pipe()
	var stderr bytes.Buffer
	exit := make(chan int, 1)
	go func() {
		exit <- cli.Run(cli.Process{
			Stdin:            stdin,
			Stdout:           stdout,
			Stderr:           &stderr,
			LookupEnv:        func(string) (string, bool) { return "", false },
			Dir:              t.TempDir(),
			StdoutIsTerminal: true,
		})
		_ = stdout.Close()
	}()

	for _, step := range []struct{ write, want string }{
		{"a: 1\n---\n", "⟦key|a⟧: ⟦blue|1⟧\n"},
		{"b: x\n...\n", "⟦doc|---⟧\n⟦key|b⟧: ⟦str|x⟧\n⟦doc|...⟧\n"},
		{"--- # c\n", ""},
		{"c: y\r\n---\r\n", "⟦doc|---⟧ ⟦comment|# c⟧\n⟦key|c⟧: ⟦str|y⟧\r\n"},
	} {
		within(t, func() {
			if _, err := io.WriteString(input, step.write); err != nil {
				t.Error(err)
			}
		})
		want := styled(step.want)
		got := make([]byte, len(want))
		within(t, func() { _, _ = io.ReadFull(output, got) })
		if string(got) != want {
			t.Fatalf("after writing %q, got output %q, want %q", step.write, got, want)
		}
	}

	_ = input.Close()
	var rest []byte
	within(t, func() { rest, _ = io.ReadAll(output) })
	if want := styled("⟦doc|---⟧\r\n"); string(rest) != want {
		t.Errorf("at the end of input, got output %q, want %q", rest, want)
	}
	if code := <-exit; code != 0 || stderr.Len() > 0 {
		t.Errorf("got exit %d and stderr %q, want exit 0 and no stderr", code, stderr.String())
	}
}

func TestDocumentThatCrashesHighlightingIsShownUnstyled(t *testing.T) {
	cli.PanicWhileHighlighting(t, "boom")

	got := run(t, "a: 1\n---\nboom: 2\n# x\n---\nc: 3\n")

	want := styled("⟦key|a⟧: ⟦blue|1⟧\n") + "---\nboom: 2\n# x\n" + styled("⟦doc|---⟧\n⟦key|c⟧: ⟦blue|3⟧\n")
	if got.code != 0 || got.stdout != want {
		t.Errorf("got stdout %q (exit %d), want %q and exit 0", got.stdout, got.code, want)
	}
	wantWarning := "yeh: warning: -:2: could not highlight this document, so it is shown unstyled: injected failure\n"
	if got.stderr != wantWarning {
		t.Errorf("got stderr %q, want %q", got.stderr, wantWarning)
	}
}

func TestDocumentsAreCutAtColumnZeroMarkers(t *testing.T) {
	tests := []struct {
		name, input, want string
		line              int
	}{
		{
			name:  "lines that only start like markers",
			input: "a: 1\n----\n---x\n ---\n  ...\n...x\nboom\n",
			want:  "a: 1\n----\n---x\n ---\n  ...\n...x\nboom\n",
			line:  1,
		},
		{
			name:  "a directives-end marker with content starts a document",
			input: "a: 1\n--- |\n  boom\n---\r\nb: 2\n",
			want:  "⟦key|a⟧: ⟦blue|1⟧\n--- |\n  boom\n⟦doc|---⟧\r\n⟦key|b⟧: ⟦blue|2⟧\n",
			line:  2,
		},
		{
			name:  "a document-end marker with a comment ends a document",
			input: "a: 1\n---\nboom: 2\n...\t# e\nb: 3\n",
			want:  "⟦key|a⟧: ⟦blue|1⟧\n---\nboom: 2\n...\t# e\n⟦key|b⟧: ⟦blue|3⟧\n",
			line:  2,
		},
		{
			name:  "a directives-end marker without a final newline",
			input: "boom: 1\n---",
			want:  "boom: 1\n⟦doc|---⟧",
			line:  1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cli.PanicWhileHighlighting(t, "boom")

			got := run(t, tt.input)

			if got.code != 0 || got.stdout != styled(tt.want) {
				t.Errorf("got stdout %q (exit %d), want %q and exit 0", got.stdout, got.code, styled(tt.want))
			}
			if want := fmt.Sprintf("yeh: warning: -:%d: ", tt.line); !strings.HasPrefix(got.stderr, want) {
				t.Errorf("got stderr %q, want a warning starting %q", got.stderr, want)
			}
		})
	}
}

// within runs fn and fails the test if it has not returned within a second.
func within(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for yeh to read or write")
	}
}
