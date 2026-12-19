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
no FILE is given or FILE is -, to its own split file, and print the path of
each file written. Comments go with the document they belong to, and nothing
else is changed.

Split files are named NNN-<kind>-<namespace>-<name>.yaml from the document's
kind and metadata, where NNN is its index, the namespace only appears when
set, and every part is lowercased and made safe for file names. Documents
without a kind or a name, or that are not valid YAML, are named NNN.yaml.

Nothing is written when any split file already exists, unless --force is given.

Flags:
  -o, --output-dir DIR     write split files to DIR, creating it if missing;
                           the default is the current directory
      --name TPL           name split files NNN-<TPL>.yaml instead, where TPL
                           is a Go template using .Kind, .Name, .Namespace and
                           .APIVersion, each empty when absent; .yaml is not
                           added when the name already ends in .yaml or .yml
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
	nameTemplate := flags.String("name", "", "")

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
	namer, err := split.NewNamer(*nameTemplate)
	if err != nil {
		return usageError(p, flags, fmt.Sprintf("--name is not a valid template: %v", err))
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
	for i, doc := range docs {
		index := fmt.Sprintf("%0*d", width, i+1)
		name, err := namer.FileName(index, doc)
		if err != nil {
			reportError(p, fmt.Errorf("--name failed for document %s: %w", index, err))
			reportError(p, errors.New("nothing was written"))
			return exitFailure
		}
		paths[i] = filepath.Join(outputDir, name)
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
