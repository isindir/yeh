package cli_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/isindir/yeh/internal/cli"
)

const plainInput = "foo: bar\n"

var styledInput = styled("⟦key|foo⟧: ⟦str|bar⟧\n")

// noColor is the state of the NO_COLOR environment variable.
type noColor string

const (
	noColorUnset noColor = "unset"
	noColorEmpty noColor = "empty"
	noColorSet   noColor = "set"
)

func runWithTerminal(t *testing.T, terminal bool, nc noColor, args ...string) result {
	t.Helper()
	return runWith(t, func(p *cli.Process) {
		p.Stdin = strings.NewReader(plainInput)
		p.StdoutIsTerminal = terminal
		p.LookupEnv = func(key string) (string, bool) {
			switch {
			case key != "NO_COLOR" || nc == noColorUnset:
				return "", false
			case nc == noColorEmpty:
				return "", true
			default:
				return "1", true
			}
		}
	}, args...)
}

func TestStylesOnlyWhenStdoutIsATerminal(t *testing.T) {
	assertOutput(t, runWithTerminal(t, true, noColorUnset), styledInput)
	assertOutput(t, runWithTerminal(t, false, noColorUnset), plainInput)
}

func TestColorOutputFlagForcesStyles(t *testing.T) {
	for _, flag := range []string{"-C", "--color-output"} {
		t.Run(flag, func(t *testing.T) {
			assertOutput(t, runWithTerminal(t, false, noColorUnset, flag), styledInput)
		})
	}
}

func TestMonochromeOutputFlagDisablesStyles(t *testing.T) {
	for _, flag := range []string{"-M", "--monochrome-output"} {
		t.Run(flag, func(t *testing.T) {
			assertOutput(t, runWithTerminal(t, true, noColorUnset, flag), plainInput)
		})
	}
}

func TestColorAndMonochromeFlagsTogetherAreAUsageError(t *testing.T) {
	for _, args := range [][]string{{"-C", "-M"}, {"--monochrome-output", "--color-output"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			assertUsageError(t, runWithTerminal(t, true, noColorUnset, args...), "cannot be used together")
		})
	}
}

func TestHelpAndVersionWinOverConflictingColorFlags(t *testing.T) {
	help := runWithTerminal(t, true, noColorUnset, "-C", "-M", "--help")
	if help.code != 0 || help.stderr != "" || !strings.Contains(help.stdout, "Usage: yeh") {
		t.Errorf("got %+v, want the usage on stdout and exit 0", help)
	}

	assertOutput(t, runWithTerminal(t, true, noColorUnset, "-C", "-M", "--version"), testVersion+"\n")
}

// TestColorModePrecedence covers every combination of color flag, NO_COLOR and
// terminal: flags beat NO_COLOR, which beats terminal detection.
func TestColorModePrecedence(t *testing.T) {
	cases := []struct {
		flag     string
		noColor  noColor
		terminal bool
		styles   bool
	}{
		{"", noColorUnset, true, true},
		{"", noColorUnset, false, false},
		{"", noColorEmpty, true, true},
		{"", noColorEmpty, false, false},
		{"", noColorSet, true, false},
		{"", noColorSet, false, false},
		{"-C", noColorUnset, true, true},
		{"-C", noColorUnset, false, true},
		{"-C", noColorEmpty, true, true},
		{"-C", noColorEmpty, false, true},
		{"-C", noColorSet, true, true},
		{"-C", noColorSet, false, true},
		{"-M", noColorUnset, true, false},
		{"-M", noColorUnset, false, false},
		{"-M", noColorEmpty, true, false},
		{"-M", noColorEmpty, false, false},
		{"-M", noColorSet, true, false},
		{"-M", noColorSet, false, false},
	}
	for _, c := range cases {
		name := fmt.Sprintf("flag=%q NO_COLOR=%s terminal=%t", c.flag, c.noColor, c.terminal)
		t.Run(name, func(t *testing.T) {
			var args []string
			if c.flag != "" {
				args = []string{c.flag}
			}

			got := runWithTerminal(t, c.terminal, c.noColor, args...)

			want := plainInput
			if c.styles {
				want = styledInput
			}
			assertOutput(t, got, want)
		})
	}
}
