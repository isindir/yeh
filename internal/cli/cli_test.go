package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/isindir/yeh/internal/cli"
)

const testVersion = "v1.2.3"

type result struct {
	stdout string
	stderr string
	code   int
}

func run(t *testing.T, dir, stdin string, args ...string) result {
	t.Helper()
	return runWith(t, func(env *cli.Env) {
		env.Dir = dir
		env.Stdin = strings.NewReader(stdin)
	}, args...)
}

func runWith(t *testing.T, adjust func(*cli.Env), args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := cli.Env{
		Args:      args,
		Stdin:     strings.NewReader(""),
		Stdout:    &stdout,
		Stderr:    &stderr,
		LookupEnv: func(string) (string, bool) { return "", false },
		Dir:       t.TempDir(),
		Version:   testVersion,
	}
	adjust(&env)
	code := cli.Run(env)
	return result{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHighlightsStdin(t *testing.T) {
	got := run(t, t.TempDir(), "foo: bar\n")

	want := "\x1b[91mfoo\x1b[0m: \x1b[33mbar\x1b[0m\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("got %+v, want stdout %q and exit 0", got, want)
	}
}

func TestHighlightsFileArgumentsInOrder(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.yaml", "a: 1\n")
	writeFile(t, dir, "b.yaml", "b: x\n")

	got := run(t, dir, "ignored: stdin\n", "b.yaml", "a.yaml")

	want := "\x1b[91mb\x1b[0m: \x1b[33mx\x1b[0m\n" + "\x1b[91ma\x1b[0m: \x1b[34m1\x1b[0m\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("got %+v, want stdout %q and exit 0", got, want)
	}
}

func TestHighlightsAbsoluteFilePath(t *testing.T) {
	elsewhere := t.TempDir()
	writeFile(t, elsewhere, "a.yaml", "a: 1\n")

	got := run(t, t.TempDir(), "", filepath.Join(elsewhere, "a.yaml"))

	want := "\x1b[91ma\x1b[0m: \x1b[34m1\x1b[0m\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("got %+v, want stdout %q and exit 0", got, want)
	}
}

func TestDashReadsStdinAtItsPosition(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.yaml", "a: 1\n")

	got := run(t, dir, "s: y\n", "-", "a.yaml")

	want := "\x1b[91ms\x1b[0m: \x1b[33my\x1b[0m\n" + "\x1b[91ma\x1b[0m: \x1b[34m1\x1b[0m\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("got %+v, want stdout %q and exit 0", got, want)
	}
}

func TestUnreadableFileReportsErrorAndContinues(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.yaml", "a: 1\n")

	got := run(t, dir, "", "missing.yaml", "a.yaml")

	want := "\x1b[91ma\x1b[0m: \x1b[34m1\x1b[0m\n"
	if got.code != 1 || got.stdout != want {
		t.Errorf("got %+v, want stdout %q and exit 1", got, want)
	}
	if !strings.HasPrefix(got.stderr, "yeh: ") || !strings.Contains(got.stderr, "missing.yaml") {
		t.Errorf("stderr %q should name the unreadable file", got.stderr)
	}
}

func TestVersionFlagPrintsBuildVersion(t *testing.T) {
	got := run(t, t.TempDir(), "", "--version")

	if got.code != 0 || got.stdout != "v1.2.3\n" || got.stderr != "" {
		t.Errorf("got %+v, want stdout %q and exit 0", got, "v1.2.3\n")
	}
}

func TestHelpFlagsPrintUsage(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		t.Run(flag, func(t *testing.T) {
			got := run(t, t.TempDir(), "", flag)

			if got.code != 0 || got.stderr != "" {
				t.Fatalf("got %+v, want exit 0 and empty stderr", got)
			}
			for _, want := range []string{"Usage: yeh [flags] [FILE...]", "-h, --help", "--version", "stdin", "split"} {
				if !strings.Contains(got.stdout, want) {
					t.Errorf("usage is missing %q:\n%s", want, got.stdout)
				}
			}
		})
	}
}

func TestUnknownFlagPrintsUsageToStderrAndFails(t *testing.T) {
	got := run(t, t.TempDir(), "a: 1\n", "--bogus")

	if got.code == 0 || got.stdout != "" {
		t.Errorf("got %+v, want non-zero exit and empty stdout", got)
	}
	for _, want := range []string{"bogus", "Usage: yeh"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr is missing %q:\n%s", want, got.stderr)
		}
	}
}

func TestOldSubcommandsAreTreatedAsFiles(t *testing.T) {
	for _, arg := range []string{"help", "version"} {
		t.Run(arg, func(t *testing.T) {
			got := run(t, t.TempDir(), "", arg)

			if got.code == 0 || got.stdout != "" || !strings.Contains(got.stderr, arg) {
				t.Errorf("got %+v, want a non-zero exit with an error naming %q", got, arg)
			}
		})
	}
}

func TestVersionFlagFallsBackToBuildInfo(t *testing.T) {
	got := runWith(t, func(env *cli.Env) { env.Version = "" }, "--version")

	if got.code != 0 || strings.TrimSpace(got.stdout) == "" || got.stderr != "" {
		t.Errorf("got %+v, want a non-empty version and exit 0", got)
	}
}
