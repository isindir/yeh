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
kind and metadata, where NNN is its index and the namespace only appears when
set. Each part is lowercased, and every run of characters other than letters,
digits and dots, dashes and underscores included, becomes a single _, so a
dash only separates parts. Documents without a kind or a name are named
NNN.yaml.

With --name TPL, split files are named NNN-<TPL>.yaml instead, where TPL is a
Go template using .Kind, .Name, .Namespace and .APIVersion, each as written in
the document and empty when absent. The rendered name is lowercased, every
character other than letters, digits, dots and underscores becomes a -, and
each run of dashes or of underscores becomes a single - or a single _. When
nothing is left, the name is NNN.yaml. .yaml is not added when the rendered
name already ends in .yaml or .yml.

Documents that are not valid YAML are named NNN.yaml, with or without --name.

Either way, the part of a name between NNN- and its ending is cut short where
needed so that the name fits in 255 bytes.

Every split file is checked before any is written: when one already exists and
--force is not given, or is a directory, nothing is written. An error while
writing, such as a full disk, stops the run and leaves the split files already
written, whose paths have been printed.

Flags:
  -o, --output-dir DIR     write split files to DIR, creating it if missing;
                           the default is the current directory
      --name TPL           name split files from the template TPL; see above
      --force              overwrite existing split files
  -h, --help               show this help
`

var errNothingWritten = errors.New("nothing was written")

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
		found, failure := documentsSafely(src)
		if failure != nil {
			reportError(p, fmt.Errorf("%s: could not split: %v", name, failure))
			return exitFailure
		}
		docs = append(docs, found...)
	}
	width := max(3, len(strconv.Itoa(len(docs))))
	paths := make([]string, len(docs))
	for i, doc := range docs {
		index := fmt.Sprintf("%0*d", width, i+1)
		name, failure, err := fileNameSafely(namer, index, doc)
		if failure != nil {
			_, _ = fmt.Fprintf(p.Stderr, "yeh: warning: document %s: could not read its kind and metadata, so it is named %s: %v\n",
				index, name, failure)
		}
		if err != nil {
			reportError(p, fmt.Errorf("--name failed for document %s: %w", index, err))
			reportError(p, errNothingWritten)
			return exitUsage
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

// splitDocuments and nameFile are replaced in tests to make splitting and
// naming fail.
var (
	splitDocuments = split.Documents
	nameFile       = split.Namer.FileName
)

// documentsSafely returns the documents of src, or the value of any panic
// while cutting src into them.
func documentsSafely(src string) (docs []string, failure any) {
	defer func() { failure = recover() }()
	return splitDocuments(src), nil
}

// fileNameSafely returns the split file name of doc from namer. When naming
// panics, it returns the name by index alone and the value of the panic.
func fileNameSafely(namer split.Namer, index, doc string) (name string, failure any, err error) {
	defer func() {
		if failure = recover(); failure != nil {
			name, err = split.IndexName(index), nil
		}
	}()
	name, err = nameFile(namer, index, doc)
	return name, nil, err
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
		reportError(p, fmt.Errorf("%w; use --force to overwrite", errNothingWritten))
	} else if !ok {
		reportError(p, errNothingWritten)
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
