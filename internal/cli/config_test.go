package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/isindir/yeh/internal/cli"
)

func lookupIn(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
}

func runWithEnv(t *testing.T, env map[string]string, stdin string, args ...string) result {
	t.Helper()
	return runWith(t, func(p *cli.Process) {
		p.Stdin = strings.NewReader(stdin)
		p.LookupEnv = lookupIn(env)
	}, args...)
}

func writeConfig(t *testing.T, dir, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const (
	greenKeys = "theme:\n  key:\n    fg: green\n"
	redKeys   = "theme:\n  key:\n    fg: red\n"
)

var greenKeyOutput = "\x1b[32mfoo\x1b[0m: " + styled("⟦str|bar⟧\n")

func TestConfigThemeRestylesOnlyTheElementsItNames(t *testing.T) {
	xdg := t.TempDir()
	writeConfig(t, filepath.Join(xdg, "yeh"), greenKeys)

	got := runWithEnv(t, map[string]string{"XDG_CONFIG_HOME": xdg}, "foo: bar\n")

	assertOutput(t, got, greenKeyOutput)
}

func TestConfigInHomeIsUsedWithoutXDGConfigHome(t *testing.T) {
	home := t.TempDir()
	writeConfig(t, filepath.Join(home, ".config", "yeh"), greenKeys)

	got := runWithEnv(t, map[string]string{"HOME": home}, "foo: bar\n")

	assertOutput(t, got, greenKeyOutput)
}

func TestXDGConfigHomeReplacesConfigInHome(t *testing.T) {
	home := t.TempDir()
	writeConfig(t, filepath.Join(home, ".config", "yeh"), greenKeys)

	got := runWithEnv(t, map[string]string{"HOME": home, "XDG_CONFIG_HOME": t.TempDir()}, "foo: bar\n")

	assertOutput(t, got, styledInput)
}

func TestConfigStyleForms(t *testing.T) {
	cases := []struct{ style, sgr string }{
		{"fg: red", "\x1b[31m"},
		{"fg: white", "\x1b[37m"},
		{"fg: bright-black", "\x1b[90m"},
		{"fg: bright-cyan", "\x1b[96m"},
		{"fg: 0", "\x1b[38;5;0m"},
		{"fg: 208", "\x1b[38;5;208m"},
		{"fg: 255", "\x1b[38;5;255m"},
		{`fg: "208"`, "\x1b[38;5;208m"},
		{`fg: "#ff8000"`, "\x1b[38;2;255;128;0m"},
		{`fg: "#FF8000"`, "\x1b[38;2;255;128;0m"},
		{"bg: blue", "\x1b[44m"},
		{"bg: bright-white", "\x1b[107m"},
		{"bg: 17", "\x1b[48;5;17m"},
		{`bg: "#000080"`, "\x1b[48;2;0;0;128m"},
		{"bold: true", "\x1b[1m"},
		{"italic: true", "\x1b[3m"},
		{"underline: true", "\x1b[4m"},
		{"{fg: green, bg: black, bold: true, italic: true, underline: true}", "\x1b[1;3;4;32;40m"},
	}
	for _, c := range cases {
		t.Run(c.style, func(t *testing.T) {
			style := c.style
			if !strings.HasPrefix(style, "{") {
				style = "{" + style + "}"
			}
			path := writeConfig(t, t.TempDir(), "theme:\n  key: "+style+"\n")

			got := runWithEnv(t, nil, "foo: bar\n", "--config", path)

			assertOutput(t, got, c.sgr+"foo\x1b[0m: "+styled("⟦str|bar⟧\n"))
		})
	}
}

func TestEveryElementCanBeStyled(t *testing.T) {
	names := []string{
		"key", "string", "number", "bool", "null", "comment", "block-scalar",
		"anchor", "alias", "tag", "document", "indicator", "invalid",
	}
	var config strings.Builder
	config.WriteString("theme:\n")
	for i, name := range names {
		config.WriteString("  " + name + ": {fg: " + strconv.Itoa(200+i) + "}\n")
	}
	path := writeConfig(t, t.TempDir(), config.String())

	got := runWithEnv(t, nil, "foo: bar\n", "--config", path)

	assertOutput(t, got, "\x1b[38;5;200mfoo\x1b[0m\x1b[38;5;211m:\x1b[0m \x1b[38;5;201mbar\x1b[0m\n")
}

func TestStyleOfANamedElementReplacesItsDefault(t *testing.T) {
	path := writeConfig(t, t.TempDir(), "theme:\n  key: {bold: true}\n")

	got := runWithEnv(t, nil, "foo: bar\n", "--config", path)

	assertOutput(t, got, "\x1b[1mfoo\x1b[0m: "+styled("⟦str|bar⟧\n"))
}

// TestConfigColorModePrecedence covers every combination of the config file's
// color mode, NO_COLOR and terminal, each without a flag, with -C and with -M:
// flags beat the config file, whose always and never beat NO_COLOR, while auto
// or no color key leaves the choice to NO_COLOR and the terminal.
func TestConfigColorModePrecedence(t *testing.T) {
	cases := []struct {
		color                               string
		noColor, terminal                   bool
		stylesWithoutFlag, stylesC, stylesM bool
	}{
		{"", false, true, true, true, false},
		{"", false, false, false, true, false},
		{"", true, true, false, true, false},
		{"", true, false, false, true, false},
		{"auto", false, true, true, true, false},
		{"auto", false, false, false, true, false},
		{"auto", true, true, false, true, false},
		{"auto", true, false, false, true, false},
		{"always", false, true, true, true, false},
		{"always", false, false, true, true, false},
		{"always", true, true, true, true, false},
		{"always", true, false, true, true, false},
		{"never", false, true, false, true, false},
		{"never", false, false, false, true, false},
		{"never", true, true, false, true, false},
		{"never", true, false, false, true, false},
	}
	for _, c := range cases {
		config := "theme: {}\n"
		if c.color != "" {
			config = "color: " + c.color + "\n"
		}
		env := map[string]string{"YEH_CONFIG": writeConfig(t, t.TempDir(), config)}
		if c.noColor {
			env["NO_COLOR"] = "1"
		}
		for flag, styles := range map[string]bool{"": c.stylesWithoutFlag, "-C": c.stylesC, "-M": c.stylesM} {
			name := fmt.Sprintf("color=%s NO_COLOR=%t terminal=%t flag=%q", c.color, c.noColor, c.terminal, flag)
			t.Run(name, func(t *testing.T) {
				var args []string
				if flag != "" {
					args = []string{flag}
				}

				got := runWith(t, func(p *cli.Process) {
					p.Stdin = strings.NewReader(plainInput)
					p.StdoutIsTerminal = c.terminal
					p.LookupEnv = lookupIn(env)
				}, args...)

				want := plainInput
				if styles {
					want = styledInput
				}
				assertOutput(t, got, want)
			})
		}
	}
}

func TestInvalidConfigFailsNamingTheProblemAndWhereItIs(t *testing.T) {
	const wantColor = `want a name such as bright-red, a number 0–255 or "#rrggbb"`
	cases := []struct{ name, config, problem string }{
		{"unknown top-level key", "colour: auto\n", `1:1: unknown field "colour"`},
		{"unknown color mode", "color: sometimes\n", `1:8: invalid color mode "sometimes": want auto, always or never`},
		{"color mode not a string", "color: [auto]\n", `1:8: invalid color mode "[auto]": want auto, always or never`},
		{"unknown element", "theme:\n  kee: {fg: red}\n", `2:3: unknown element "kee"`},
		{"null element", "theme:\n  ~: {fg: red}\n", `2:3: unknown element "~"`},
		{"theme not a mapping", "theme: [key]\n", `1:8: theme must map element names to styles`},
		{"style not a mapping", "theme:\n  key: red\n", `2:3: style of key must be a mapping of fg, bg, bold, italic and underline`},
		{"empty style", "theme:\n  key:\n", `2:3: style of key must be a mapping of fg, bg, bold, italic and underline`},
		{"unknown style key", "theme:\n  key: {colr: red}\n", `2:9: unknown field "colr"`},
		{"unknown color name", "theme:\n  key: {fg: brigth-red}\n", `2:13: invalid color "brigth-red": ` + wantColor},
		{"color number out of range", "theme:\n  key: {bg: 256}\n", `2:13: invalid color "256": ` + wantColor},
		{"aliased color not a color", "color: &c always\ntheme:\n  key: {fg: *c}\n", `3:13: invalid color "always": ` + wantColor},
		{"unknown element under an anchored top-level mapping", "&top\ntheme:\n  keyy: {fg: green}\n", `3:3: unknown element "keyy"`},
		{"color with a trailing comment", "theme:\n  key:\n    bg: 300 # orange\n", `3:9: invalid color "300": ` + wantColor},
		{"negative color number", "theme:\n  key: {bg: -1}\n", `2:13: invalid color "-1": ` + wantColor},
		{"short hex color", "theme:\n  key: {fg: \"#f80\"}\n", `2:13: invalid color "#f80": ` + wantColor},
		{"unquoted hex color", "theme:\n  key:\n    fg: #ff8000\n", `3:5: fg has no color; quote "#rrggbb" colors, since an unquoted # starts a comment`},
		{"hex color number", "theme:\n  key: {fg: 0x10}\n", `2:13: invalid color "0x10": ` + wantColor},
		{"color number with a leading zero", "theme:\n  key: {fg: 010}\n", `2:13: invalid color "010": ` + wantColor},
		{"quoted color number with a leading zero", "theme:\n  key: {fg: \"010\"}\n", `2:13: invalid color "010": ` + wantColor},
		{"color number with a fraction", "theme:\n  key: {fg: 1.5}\n", `2:13: invalid color "1.5": ` + wantColor},
		{"octal color number", "theme:\n  key: {fg: 0o17}\n", `2:13: invalid color "0o17": ` + wantColor},
		{"color number with underscore", "theme:\n  key: {fg: 1_0}\n", `2:13: invalid color "1_0": ` + wantColor},
		{"attribute not a bool", "theme:\n  key: {bold: maybe}\n", `2:15: invalid bold "maybe": want true or false`},
		{"anchored attribute not a bool", "theme:\n  key: {bold: &b maybe}\n", `2:18: invalid bold "maybe": want true or false`},
		{"aliased attribute not a bool", "color: &m maybe\ntheme:\n  key: {bold: *m}\n", `3:15: invalid bold "maybe": want true or false`},
		{"element aliasing a scalar", "color: &c auto\ntheme:\n  key: *c\n", `3:3: style of key must be a mapping of fg, bg, bold, italic and underline`},
		{"empty attribute", "theme:\n  key:\n    underline:\n", `3:5: underline has no value; want true or false`},
		{"empty color mode", "color:\n", `1:1: color has no value; want auto, always or never`},
		{"sequence at the top", "- color\n", `1:1: sequence was used where mapping is expected`},
		{"scalar at the top", "auto\n", `1:1: string was used where mapping is expected`},
		{"second document", "theme: {}\n---\ncolor: never\n", `2:1: the config file must hold one document`},
		{"second document after a leading marker", "---\ntheme: {}\n---\ncolor: never\n", `3:1: the config file must hold one document`},
		{"duplicate element", "theme:\n  key: {}\n  key: {}\n", `3:3: mapping key "key" already defined at [2:3]`},
		{"syntax error", "theme:\n  key: [\n", `2:8: sequence end token ']' not found`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeConfig(t, t.TempDir(), c.config)

			got := runWithEnv(t, nil, "foo: bar\n", "--config", path)

			want := "yeh: " + path + ":" + c.problem + "\n"
			if got.code != 1 || got.stdout != "" || got.stderr != want {
				t.Errorf("got exit %d, stdout %q and stderr\n %q\nwant exit 1, no stdout and stderr\n %q", got.code, got.stdout, got.stderr, want)
			}
		})
	}
}

func TestConfigMayStartWithADirectivesEndMarker(t *testing.T) {
	path := writeConfig(t, t.TempDir(), "---\n"+greenKeys)

	assertOutput(t, runWithEnv(t, nil, "foo: bar\n", "--config", path), greenKeyOutput)
}

func TestEmptyConfigFlagIsAUsageError(t *testing.T) {
	assertUsageError(t, runWithEnv(t, nil, "foo: bar\n", "--config", ""), "--config needs a path")
}

func TestAnchorsAndAliasesWorkInTheTheme(t *testing.T) {
	bothGreen := "\x1b[32mfoo\x1b[0m: \x1b[32mbar\x1b[0m\n"
	for _, tt := range []struct{ name, config, want string }{
		{"aliased style", "theme:\n  string: &green {fg: green}\n  key: *green\n", bothGreen},
		{"alias to a reused anchor name", "theme:\n  key: {fg: &c green}\n  string: {fg: *c}\n  number: {fg: &c red}\n", bothGreen},
		{"anchored top-level mapping", "&top\n" + greenKeys, greenKeyOutput},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, t.TempDir(), tt.config)

			assertOutput(t, runWithEnv(t, nil, "foo: bar\n", "--config", path), tt.want)
		})
	}
}

func TestExplicitKeysNameElements(t *testing.T) {
	path := writeConfig(t, t.TempDir(), "theme:\n  ? key\n  : {fg: green}\n")

	assertOutput(t, runWithEnv(t, nil, "foo: bar\n", "--config", path), greenKeyOutput)
}

func TestHelpAndVersionIgnoreAnInvalidConfig(t *testing.T) {
	path := writeConfig(t, t.TempDir(), "colour: auto\n")

	if got := runWithEnv(t, nil, "", "--config", path, "--help"); got.code != 0 || got.stderr != "" {
		t.Errorf("--help got %+v, want exit 0 and no stderr", got)
	}
	assertOutput(t, runWithEnv(t, nil, "", "--config", path, "--version"), testVersion+"\n")
}

func TestYEHConfigBeatsXDGConfigHome(t *testing.T) {
	xdg := t.TempDir()
	writeConfig(t, filepath.Join(xdg, "yeh"), redKeys)
	explicit := writeConfig(t, t.TempDir(), greenKeys)

	got := runWithEnv(t, map[string]string{"XDG_CONFIG_HOME": xdg, "YEH_CONFIG": explicit}, "foo: bar\n")

	assertOutput(t, got, greenKeyOutput)
}

func TestConfigFlagBeatsYEHConfigAndResolvesAgainstTheWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, filepath.Join(dir, "themes"), greenKeys)
	other := writeConfig(t, t.TempDir(), redKeys)

	got := runWith(t, func(p *cli.Process) {
		p.Dir = dir
		p.Stdin = strings.NewReader("foo: bar\n")
		p.LookupEnv = lookupIn(map[string]string{"YEH_CONFIG": other})
	}, "--config", filepath.Join("themes", "config.yaml"))

	assertOutput(t, got, greenKeyOutput)
}

func TestMissingConfigFileNamedByFlagOrEnvironmentFails(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.yaml")
	for name, got := range map[string]result{
		"--config":   runWithEnv(t, nil, "foo: bar\n", "--config", missing),
		"YEH_CONFIG": runWithEnv(t, map[string]string{"YEH_CONFIG": missing}, "foo: bar\n"),
	} {
		t.Run(name, func(t *testing.T) {
			prefix := "yeh: config file from " + name + ": "
			if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, prefix) || !strings.Contains(got.stderr, missing) {
				t.Errorf("got %+v, want exit 1, no stdout and an error starting %q and naming %s", got, prefix, missing)
			}
		})
	}
}

func TestRelativeXDGConfigHomeIsIgnored(t *testing.T) {
	home := t.TempDir()
	writeConfig(t, filepath.Join(home, ".config", "yeh"), greenKeys)

	got := runWithEnv(t, map[string]string{"HOME": home, "XDG_CONFIG_HOME": "relative"}, "foo: bar\n")

	assertOutput(t, got, greenKeyOutput)
}
