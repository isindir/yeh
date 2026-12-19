package main

import (
	"os"

	"github.com/isindir/yeh/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version string

func main() {
	os.Exit(cli.Run(cli.Process{
		Args:             os.Args[1:],
		Stdin:            os.Stdin,
		Stdout:           os.Stdout,
		Stderr:           os.Stderr,
		LookupEnv:        os.LookupEnv,
		Dir:              ".",
		Version:          version,
		StdoutIsTerminal: isTerminal(os.Stdout),
		IdleWait:         cli.DefaultIdleWait,
	}))
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
