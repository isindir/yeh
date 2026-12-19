// Package cli is yeh's single entry point: it parses arguments and runs a
// command against the standard input, output and error, environment and
// working directory it is given.
package cli

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/isindir/yeh/internal/config"
	"github.com/isindir/yeh/internal/render"
	"github.com/isindir/yeh/internal/stream"
	"github.com/isindir/yeh/internal/theme"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// stdinName is the file argument that means standard input.
const stdinName = "-"

var usage = `Usage: yeh [flags] [FILE...]
       yeh split [flags] [FILE...]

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

` + config.Help + `
Commands:
  split                    write each document to its own file; see
                           yeh split -h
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
	// IdleWait is how long input must pause before the part of a document
	// read so far is written; zero waits for the whole document.
	IdleWait time.Duration
}

// DefaultIdleWait is the IdleWait for interactive use. kubectl get -w writes
// a directives-end marker before each object rather than after it, so without
// it each object would show only when the next one arrives.
const DefaultIdleWait = 100 * time.Millisecond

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
	if len(p.Args) > 0 && p.Args[0] == "split" {
		return runSplit(p, p.Args[1:])
	}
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
	cfg, err := config.Load(*configPath, p.resolve, p.LookupEnv)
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

// openInput opens the named input, which is stdin when name is "-".
func openInput(p Process, name string) (io.ReadCloser, error) {
	if name == stdinName {
		return io.NopCloser(p.Stdin), nil
	}
	return os.Open(p.resolve(name))
}

// highlightInput writes the named input styled from th, or unstyled when th
// is nil, one document at a time as soon as each is read.
func highlightInput(p Process, name string, th *theme.Theme) error {
	r, err := openInput(p, name)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	docs := stream.NewScanner(r, p.IdleWait)
	defer docs.Close()
	for docs.Scan() {
		doc := docs.Document()
		if th != nil {
			var styled bytes.Buffer
			if failure := renderSafely(&styled, doc, *th); failure == nil {
				doc = styled.String()
			} else {
				_, _ = fmt.Fprintf(p.Stderr, "yeh: warning: %s:%d: could not highlight this document, so it is shown unstyled: %v\n",
					name, docs.Line(), failure)
			}
		}
		if _, err := io.WriteString(p.Stdout, doc); err != nil {
			return err
		}
	}
	if err := docs.Err(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// renderDocument is replaced in tests to make highlighting fail.
var renderDocument = render.Render

// renderSafely renders doc into buf and returns the value of any panic while
// rendering, in which case buf holds an unknown part of the output.
func renderSafely(buf *bytes.Buffer, doc string, th theme.Theme) (failure any) {
	defer func() { failure = recover() }()
	_ = renderDocument(buf, doc, th)
	return nil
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
