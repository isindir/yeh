package cli_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/isindir/yeh/internal/cli"
)

const colorInput = "foo: bar\n"

func runColor(t *testing.T, terminal bool, args ...string) result {
	t.Helper()
	return runWith(t, func(p *cli.Process) {
		p.Stdin = strings.NewReader(colorInput)
		p.StdoutIsTerminal = terminal
	}, args...)
}

func TestStylesOnlyWhenStdoutIsATerminal(t *testing.T) {
	assertOutput(t, runColor(t, true), styled("⟦key|foo⟧: ⟦str|bar⟧\n"))
	assertOutput(t, runColor(t, false), colorInput)
}

func TestColorOutputFlagForcesStyles(t *testing.T) {
	for _, flag := range []string{"-C", "--color-output"} {
		t.Run(flag, func(t *testing.T) {
			assertOutput(t, runColor(t, false, flag), styled("⟦key|foo⟧: ⟦str|bar⟧\n"))
		})
	}
}

func TestMonochromeOutputFlagDisablesStyles(t *testing.T) {
	for _, flag := range []string{"-M", "--monochrome-output"} {
		t.Run(flag, func(t *testing.T) {
			assertOutput(t, runColor(t, true, flag), colorInput)
		})
	}
}

func TestColorAndMonochromeFlagsTogetherAreAUsageError(t *testing.T) {
	for _, args := range [][]string{{"-C", "-M"}, {"--monochrome-output", "--color-output"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			assertUsageError(t, runColor(t, true, args...), "cannot be used together")
		})
	}
}

// TestColorModePrecedence covers every combination of color flag, NO_COLOR and
// terminal: flags beat NO_COLOR, which beats terminal detection.
func TestColorModePrecedence(t *testing.T) {
	const (
		unset = "unset"
		empty = "empty"
		set   = "set"
	)
	cases := []struct {
		flag     string
		noColor  string
		terminal bool
		styles   bool
	}{
		{"", unset, true, true},
		{"", unset, false, false},
		{"", empty, true, true},
		{"", empty, false, false},
		{"", set, true, false},
		{"", set, false, false},
		{"-C", unset, true, true},
		{"-C", unset, false, true},
		{"-C", empty, true, true},
		{"-C", empty, false, true},
		{"-C", set, true, true},
		{"-C", set, false, true},
		{"-M", unset, true, false},
		{"-M", unset, false, false},
		{"-M", empty, true, false},
		{"-M", empty, false, false},
		{"-M", set, true, false},
		{"-M", set, false, false},
	}
	for _, c := range cases {
		name := fmt.Sprintf("flag=%q NO_COLOR=%s terminal=%t", c.flag, c.noColor, c.terminal)
		t.Run(name, func(t *testing.T) {
			var args []string
			if c.flag != "" {
				args = []string{c.flag}
			}
			got := runWith(t, func(p *cli.Process) {
				p.Stdin = strings.NewReader(colorInput)
				p.StdoutIsTerminal = c.terminal
				p.LookupEnv = func(key string) (string, bool) {
					if key != "NO_COLOR" || c.noColor == unset {
						return "", false
					}
					if c.noColor == empty {
						return "", true
					}
					return "1", true
				}
			}, args...)

			want := colorInput
			if c.styles {
				want = styled("⟦key|foo⟧: ⟦str|bar⟧\n")
			}
			assertOutput(t, got, want)
		})
	}
}
