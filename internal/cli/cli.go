// Package cli is yeh's single entry point: it parses arguments and runs a
// command against the streams, environment and directory it is given.
package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/isindir/yeh/internal/highlight"
)

// Env is everything a run may touch. main fills it from the real process.
type Env struct {
	Args      []string
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	LookupEnv func(key string) (string, bool)
	// Dir is the working directory; relative paths resolve against it.
	Dir string
	// Version is the release version set at build time.
	Version string
}

const usage = `Usage: yeh [flags] [FILE...]

Highlight YAML from each FILE in order, or from stdin when no FILE is given
or FILE is -.

Flags:
  -h, --help     show this help
      --version  print the version

Commands:
  split          split a stream into one file per document (not yet available)
`

func (env Env) resolve(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(env.Dir, path)
}

// Run executes yeh and returns its exit code.
func Run(env Env) int {
	flags := flag.NewFlagSet("yeh", flag.ContinueOnError)
	flags.SetOutput(env.Stderr)
	flags.Usage = func() { _, _ = fmt.Fprint(env.Stderr, usage) }
	var showHelp bool
	flags.BoolVar(&showHelp, "h", false, "")
	flags.BoolVar(&showHelp, "help", false, "")
	showVersion := flags.Bool("version", false, "")
	if err := flags.Parse(env.Args); err != nil {
		return 2
	}

	if showHelp {
		return writeOrFail(env, usage)
	}
	if *showVersion {
		return writeOrFail(env, resolveVersion(env.Version)+"\n")
	}

	inputs := flags.Args()
	if len(inputs) == 0 {
		inputs = []string{"-"}
	}
	code := 0
	for _, name := range inputs {
		if err := highlightInput(env, name); err != nil {
			reportError(env, err)
			code = 1
		}
	}
	return code
}

func highlightInput(env Env, name string) error {
	r := env.Stdin
	if name != "-" {
		f, err := os.Open(env.resolve(name))
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	h, err := highlight.Highlight(r)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	_, err = io.WriteString(env.Stdout, h)
	return err
}

func writeOrFail(env Env, s string) int {
	if _, err := io.WriteString(env.Stdout, s); err != nil {
		reportError(env, err)
		return 1
	}
	return 0
}

func reportError(env Env, err error) {
	_, _ = fmt.Fprintln(env.Stderr, "yeh:", err)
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
	return "(devel)"
}
