package cli_test

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/isindir/yeh/internal/cli"
)

// yamlWhitespace is what YAML counts as whitespace and line breaks, along with
// a byte order mark.
const yamlWhitespace = " \t\r\n\ufeff"

// FuzzSplitting checks for any input that splitting succeeds and that the
// split files hold every line of the input exactly once and in order, apart
// from blank lines and bare markers, with none holding only whitespace.
func FuzzSplitting(f *testing.F) {
	for _, input := range goldenInputs(f) {
		f.Add(readFile(f, input))
	}
	f.Add("# h\n\n%YAML 1.2\n---\na: |\n  # c\n# above\n---\r\n...\n# n\nb\n--- # x\n--- |\n  t\n...")

	f.Fuzz(func(t *testing.T, input string) {
		dir := t.TempDir()
		got := runIn(t, dir, input, "split")
		if got.code != 0 || got.stderr != "" {
			t.Fatalf("got exit %d and stderr %q, want exit 0 and no stderr", got.code, got.stderr)
		}

		var joined strings.Builder
		for _, path := range strings.Fields(got.stdout) {
			content := readFile(t, filepath.Join(dir, path))
			if strings.Trim(content, yamlWhitespace) == "" {
				t.Fatalf("%s holds only whitespace: %q", path, content)
			}
			joined.WriteString(content)
		}
		if gotLines, wantLines := significantLines(joined.String()), significantLines(input); !slices.Equal(gotLines, wantLines) {
			t.Fatalf("split files hold lines %q, want %q", gotLines, wantLines)
		}
	})
}

// yamlLine is a line up to and including its line break, which YAML takes to
// be a line feed, a carriage return and line feed, or a lone carriage return.
var yamlLine = regexp.MustCompile(`[^\r\n]*(\r\n|\r|\n)|[^\r\n]+$`)

// significantLines returns the lines of s that are neither blank nor a bare
// marker.
func significantLines(s string) []string {
	var lines []string
	for _, l := range yamlLine.FindAllString(s, -1) {
		switch strings.TrimRight(l, yamlWhitespace) {
		case "", "---", "...":
		default:
			lines = append(lines, l)
		}
	}
	return lines
}

// FuzzHighlighting checks for any input that highlighting succeeds, keeps
// fidelity and never wraps whitespace in a style.
func FuzzHighlighting(f *testing.F) {
	for _, input := range goldenInputs(f) {
		f.Add(readFile(f, input))
	}
	f.Add("a: \"x\r\n  y\"\r\n? [a, {b: &c *d}]\n: !t |-2\n   z\n...\n%TAG !e! tag:e,2000:\n--- >\n\tq\n")
	f.Add("----\n---x\n ---\n--- |\n  b\n---\r\n...\t# e\n...x\nq: \"r\n---\ns\"\n...")

	f.Fuzz(func(t *testing.T, input string) {
		if strings.Contains(input, "\x1b") {
			t.Skip("input escape codes cannot be told apart from yeh's")
		}

		got := runWith(t, func(p *cli.Process) {
			p.Stdin = strings.NewReader(input)
			p.Dir = "."
		})

		if got.code != 0 || got.stderr != "" {
			t.Fatalf("got exit %d and stderr %q, want exit 0 and no stderr", got.code, got.stderr)
		}
		if plain := stripStyles(got.stdout); plain != input {
			t.Fatalf("output with styles removed is %q, want the input %q", plain, input)
		}
		for _, span := range styledSpan.FindAllStringSubmatch(got.stdout, -1) {
			text := span[1]
			if text == "" || strings.ContainsAny(text, "\r\n") || strings.Trim(text, " \t\ufeff") != text {
				t.Fatalf("style wraps %q, want visible text only", text)
			}
		}
	})
}
