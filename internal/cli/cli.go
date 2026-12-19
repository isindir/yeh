// Package cli is yeh's single entry point: it parses arguments and runs a
// command against the standard input, output and error, environment and
// working directory it is given.
package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/isindir/yeh/internal/config"
	"github.com/isindir/yeh/internal/render"
	"github.com/isindir/yeh/internal/theme"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// stdinName is the file argument that means standard input.
const stdinName = "-"

const usage = `Usage: yeh [flags] [FILE...]

Highlight YAML from each FILE in order, or from stdin when no FILE is given
or FILE is -.

Colors are applied only when stdout is a terminal and NO_COLOR is not set,
unless -C, -M or the config file's color: always or never says otherwise.

Flags:
  -C, --color-output       always apply colors, e.g. for less -R
  -M, --monochrome-output  never apply colors
      --config PATH        read the config file at PATH
  -h, --help               show this help
      --version            print the version

Environment:
  NO_COLOR                 when set and not empty, never apply colors;
                           -C, -M and the config file's color: always
                           or never take precedence
  YEH_CONFIG               read the config file at this path; --config
                           takes precedence

Config file:
  Read from --config PATH, else YEH_CONFIG, else
  $XDG_CONFIG_HOME/yeh/config.yaml when XDG_CONFIG_HOME is an absolute
  path, else ~/.config/yeh/config.yaml. It may set the color mode and
  restyle elements; elements it leaves out keep their style:

    color: auto            # auto, always or never
    theme:
      key: {fg: bright-red, bold: true}
      string: {fg: 214}    # 0-255
      comment: {fg: "#808080", italic: true}

  Styles take fg, bg, bold, italic and underline. Elements: key, string,
  number, bool, null, comment, block-scalar, anchor, alias, tag, document,
  indicator, invalid.

Commands:
  split                    split a stream into one file per document
                           (not yet available)
`

// Process is everything a run may touch.
type Process struct {
	Args      []string
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	LookupEnv func(key string) (string, bool)
	// Dir is the working directory; relative paths resolve against it.
	Dir string
	// Version is the release version set at build time.
	Version string
	// StdoutIsTerminal reports whether Stdout is a terminal, which turns
	// styles on in auto color mode.
	StdoutIsTerminal bool
}

func (p Process) resolve(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(p.Dir, path)
}

func (p Process) getenv(key string) string {
	value, _ := p.LookupEnv(key)
	return value
}

// Run executes yeh and returns its exit code.
func Run(p Process) int {
	flags := flag.NewFlagSet("yeh", flag.ContinueOnError)
	flags.SetOutput(p.Stderr)
	flags.Usage = func() { _, _ = fmt.Fprint(p.Stderr, usage) }
	var showHelp bool
	flags.BoolVar(&showHelp, "h", false, "")
	flags.BoolVar(&showHelp, "help", false, "")
	showVersion := flags.Bool("version", false, "")
	var colorOutput bool
	flags.BoolVar(&colorOutput, "C", false, "")
	flags.BoolVar(&colorOutput, "color-output", false, "")
	var monochromeOutput bool
	flags.BoolVar(&monochromeOutput, "M", false, "")
	flags.BoolVar(&monochromeOutput, "monochrome-output", false, "")
	configPath := flags.String("config", "", "")

	inputs, err := parseInterspersed(flags, p.Args)
	if err != nil {
		return exitUsage
	}

	if showHelp {
		return writeOrFail(p, usage)
	}
	if *showVersion {
		return writeOrFail(p, resolveVersion(p.Version)+"\n")
	}
	if colorOutput && monochromeOutput {
		return usageError(p, flags, "-C/--color-output and -M/--monochrome-output cannot be used together")
	}
	if *configPath == "" && isSet(flags, "config") {
		return usageError(p, flags, "--config needs a path")
	}

	if len(inputs) == 0 {
		inputs = []string{stdinName}
	}
	cfg, err := config.Load(*configPath, p.Dir, p.LookupEnv)
	if err != nil {
		reportError(p, err)
		return exitFailure
	}
	mode := cfg.Color
	switch {
	case colorOutput:
		mode = config.ColorAlways
	case monochromeOutput:
		mode = config.ColorNever
	case mode == config.ColorAuto && p.getenv("NO_COLOR") != "":
		mode = config.ColorNever
	}
	var th *theme.Theme
	if mode == config.ColorAlways || (mode == config.ColorAuto && p.StdoutIsTerminal) {
		th = &cfg.Theme
	}
	code := exitOK
	for _, name := range inputs {
		if err := highlightInput(p, name, th); err != nil {
			reportError(p, err)
			code = exitFailure
		}
	}
	return code
}

// parseInterspersed lets flags appear before, between and after file
// arguments; everything after "--" is a file argument.
func parseInterspersed(flags *flag.FlagSet, args []string) ([]string, error) {
	var files []string
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		rest := flags.Args()
		if len(rest) == 0 {
			return files, nil
		}
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			return append(files, rest...), nil
		}
		files = append(files, rest[0])
		args = rest[1:]
	}
}

// highlightInput writes the named input styled from th, or unstyled when th
// is nil.
func highlightInput(p Process, name string, th *theme.Theme) error {
	r := p.Stdin
	if name != stdinName {
		f, err := os.Open(p.resolve(name))
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	src, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if th == nil {
		_, err := p.Stdout.Write(src)
		return err
	}
	return render.Render(p.Stdout, string(src), *th)
}

func isSet(flags *flag.FlagSet, name string) bool {
	set := false
	flags.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

func usageError(p Process, flags *flag.FlagSet, msg string) int {
	_, _ = fmt.Fprintln(p.Stderr, msg)
	flags.Usage()
	return exitUsage
}

func writeOrFail(p Process, s string) int {
	if _, err := io.WriteString(p.Stdout, s); err != nil {
		reportError(p, err)
		return exitFailure
	}
	return exitOK
}

func reportError(p Process, err error) {
	_, _ = fmt.Fprintln(p.Stderr, "yeh:", err)
}

// resolveVersion prefers the build-time version; `go install` builds have
// none, so it falls back to the module version Go embeds in the binary.
func resolveVersion(buildVersion string) string {
	if buildVersion != "" {
		return buildVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}
