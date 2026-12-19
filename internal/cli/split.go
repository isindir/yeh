package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/isindir/yeh/internal/split"
)

var splitUsage = `Usage: yeh split [flags] [FILE...]

Write each document of the stream from each FILE in order, or from stdin when
no FILE is given or FILE is -, to its own split file named NNN.yaml by its
index, and print the path of each file written. Comments go with the document
they belong to, and nothing else is changed.

Nothing is written when any split file already exists, unless --force is given.

Flags:
  -o, --output-dir DIR     write split files to DIR, creating it if missing;
                           the default is the current directory
      --force              overwrite existing split files
  -h, --help               show this help
`

// runSplit runs the split command with the arguments that follow "split".
func runSplit(p Process, args []string) int {
	flags := flag.NewFlagSet("yeh split", flag.ContinueOnError)
	flags.SetOutput(p.Stderr)
	flags.Usage = func() { _, _ = fmt.Fprint(p.Stderr, splitUsage) }
	var showHelp bool
	flags.BoolVar(&showHelp, "h", false, "")
	flags.BoolVar(&showHelp, "help", false, "")
	var outputDir string
	flags.StringVar(&outputDir, "o", ".", "")
	flags.StringVar(&outputDir, "output-dir", ".", "")
	force := flags.Bool("force", false, "")

	inputs, err := parseInterspersed(flags, args)
	if err != nil {
		return exitUsage
	}
	if showHelp {
		return writeOrFail(p, splitUsage)
	}
	if outputDir == "" {
		return usageError(p, flags, "-o/--output-dir needs a directory")
	}
	if len(inputs) == 0 {
		inputs = []string{stdinName}
	}

	var docs []string
	for _, name := range inputs {
		src, err := readInput(p, name)
		if err != nil {
			reportError(p, err)
			return exitFailure
		}
		docs = append(docs, split.Documents(src)...)
	}
	width := max(3, len(strconv.Itoa(len(docs))))
	paths := make([]string, len(docs))
	for i := range docs {
		paths[i] = filepath.Join(outputDir, fmt.Sprintf("%0*d.yaml", width, i+1))
	}

	if info, err := os.Stat(p.resolve(outputDir)); err == nil && !info.IsDir() {
		reportError(p, fmt.Errorf("%s is not a directory", outputDir))
		return exitFailure
	}
	if ok := checkTargets(p, paths, *force); !ok {
		return exitFailure
	}
	if err := os.MkdirAll(p.resolve(outputDir), 0o755); err != nil {
		reportError(p, err)
		return exitFailure
	}
	for i, doc := range docs {
		if err := writeSplitFile(p.resolve(paths[i]), doc, *force); err != nil {
			reportError(p, err)
			return exitFailure
		}
		if code := writeOrFail(p, paths[i]+"\n"); code != exitOK {
			return code
		}
	}
	return exitOK
}

// checkTargets reports every path that cannot be written: one that exists
// unless force is set, a directory even then, and one that cannot be checked.
func checkTargets(p Process, paths []string, force bool) (ok bool) {
	ok = true
	clash := false
	for _, path := range paths {
		info, err := os.Lstat(p.resolve(path))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			reportError(p, err)
		case info.IsDir():
			reportError(p, fmt.Errorf("%s is a directory", path))
		case !force:
			reportError(p, fmt.Errorf("%s already exists", path))
			clash = true
		default:
			continue
		}
		ok = false
	}
	if clash {
		reportError(p, errors.New("nothing was written; use --force to overwrite"))
	} else if !ok {
		reportError(p, errors.New("nothing was written"))
	}
	return ok
}

// writeSplitFile writes doc to a new file at path. With force, a file or
// symlink already there is removed first rather than written through.
func writeSplitFile(path, doc string, force bool) (err error) {
	if force {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = io.WriteString(f, doc)
	return err
}

// readInput reads all of the named input.
func readInput(p Process, name string) (string, error) {
	r, err := openInput(p, name)
	if err != nil {
		return "", err
	}
	defer func() { _ = r.Close() }()
	src, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(src), nil
}
