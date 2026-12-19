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
	yeh := runPiped(t, 0)

	yeh.expectAfterWriting(t, "a: 1\n---\n", "⟦key|a⟧: ⟦blue|1⟧\n")
	yeh.expectAfterWriting(t, "b: x\n...\n", "⟦doc|---⟧\n⟦key|b⟧: ⟦str|x⟧\n⟦doc|...⟧\n")
	yeh.expectAfterWriting(t, "--- # c\n", "")
	yeh.expectAfterWriting(t, "c: y\r\n---\r\n", "⟦doc|---⟧ ⟦comment|# c⟧\n⟦key|c⟧: ⟦str|y⟧\r\n")
	yeh.expectAtEnd(t, "⟦doc|---⟧\r\n")
}

func TestShowsTheDocumentReadSoFarWhenInputPauses(t *testing.T) {
	yeh := runPiped(t, cli.DefaultIdleWait)

	yeh.expectAfterWriting(t, "kind: A\nspec: |\n  x\n", "⟦key|kind⟧: ⟦str|A⟧\n⟦key|spec⟧: |\n  ⟦block|x⟧\n")
	yeh.expectAfterWriting(t, "---\nkind: B\n", "⟦doc|---⟧\n⟦key|kind⟧: ⟦str|B⟧\n")
	yeh.expectAtEnd(t, "")
}

// pipedRun is a run of yeh whose stdin and stdout are pipes the test drives.
type pipedRun struct {
	input  *io.PipeWriter
	output *io.PipeReader
	stderr bytes.Buffer
	exit   chan int
}

func runPiped(t *testing.T, idleWait time.Duration) *pipedRun {
	t.Helper()
	stdin, input := io.Pipe()
	output, stdout := io.Pipe()
	r := &pipedRun{input: input, output: output, exit: make(chan int, 1)}
	p := cli.Process{
		Stdin:            stdin,
		Stdout:           stdout,
		Stderr:           &r.stderr,
		LookupEnv:        func(string) (string, bool) { return "", false },
		Dir:              t.TempDir(),
		StdoutIsTerminal: true,
		IdleWait:         idleWait,
	}
	go func() {
		r.exit <- cli.Run(p)
		_ = stdout.Close()
	}()
	t.Cleanup(func() {
		_ = input.Close()
		_ = output.Close()
	})
	return r
}

// expectAfterWriting writes to stdin and then expects exactly want, as
// markup, on stdout without writing anything more.
func (r *pipedRun) expectAfterWriting(t *testing.T, write, want string) {
	t.Helper()
	within(t, func() {
		if _, err := io.WriteString(r.input, write); err != nil {
			t.Error(err)
		}
	})
	want = styled(want)
	got := make([]byte, len(want))
	within(t, func() { _, _ = io.ReadFull(r.output, got) })
	if string(got) != want {
		t.Fatalf("after writing %q, got output %q, want %q", write, got, want)
	}
}

// expectAtEnd closes stdin and expects the rest of stdout to be want, as
// markup, with exit 0 and no stderr.
func (r *pipedRun) expectAtEnd(t *testing.T, want string) {
	t.Helper()
	_ = r.input.Close()
	var rest []byte
	within(t, func() { rest, _ = io.ReadAll(r.output) })
	if string(rest) != styled(want) {
		t.Errorf("at the end of input, got output %q, want %q", rest, styled(want))
	}
	if code := <-r.exit; code != 0 || r.stderr.Len() > 0 {
		t.Errorf("got exit %d and stderr %q, want exit 0 and no stderr", code, r.stderr.String())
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
