package cli_test

import (
	"bytes"
	"io"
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
		t.Fatal("timed out waiting for output")
	}
}
