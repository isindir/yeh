package split

import (
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	"github.com/goccy/go-yaml"
)

const defaultExt = ".yaml"

// readFields returns what a document's split file name is made from by
// template field name, each as written in doc and empty when absent, or
// reports that doc cannot be read for naming.
func readFields(doc string) (map[string]string, bool) {
	var m struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string `yaml:"kind"`
		Metadata   struct {
			Name      string `yaml:"name"`
			Namespace string `yaml:"namespace"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(doc), &m); err != nil {
		return nil, false
	}
	// A map rather than a struct, so that missingkey=error rejects a field
	// that does not exist with a message naming only that field.
	return map[string]string{
		"Kind":       m.Kind,
		"Name":       m.Metadata.Name,
		"Namespace":  m.Metadata.Namespace,
		"APIVersion": m.APIVersion,
	}, true
}

// Namer names split files from a document's fields, by a template or by
// default.
type Namer struct {
	template *template.Template
}

// NewNamer returns a Namer that renders text as a Go template for the part of
// each name after the index, or names by kind, namespace and name when text
// is empty. It fails when text does not parse as a template.
func NewNamer(text string) (Namer, error) {
	if text == "" {
		return Namer{}, nil
	}
	t, err := template.New("name").Option("missingkey=error").Parse(text)
	if err != nil {
		return Namer{}, err
	}
	return Namer{template: t}, nil
}

// FileName returns the split file name of doc, starting with index, which is
// all there is to it when doc cannot be read for naming.
func (n Namer) FileName(index, doc string) (string, error) {
	fields, ok := readFields(doc)
	if !ok {
		return IndexName(index), nil
	}
	if n.template == nil {
		return withIndex(index, defaultAfterIndex(fields), defaultExt), nil
	}
	var rendered strings.Builder
	if err := n.template.Execute(&rendered, fields); err != nil {
		return "", err
	}
	afterIndex, ext := strings.ToLower(strings.TrimSpace(rendered.String())), defaultExt
	for _, e := range []string{".yaml", ".yml"} {
		if trimmed, ok := strings.CutSuffix(afterIndex, e); ok {
			afterIndex, ext = trimmed, e
			break
		}
	}
	return withIndex(index, safeRendered(afterIndex), ext), nil
}

// IndexName returns the split file name of a document that cannot be read for
// naming: the index alone.
func IndexName(index string) string { return withIndex(index, "", defaultExt) }

// defaultAfterIndex returns the part of a default name after the index: the
// kind, namespace and name joined by dashes, or nothing when the kind or the
// name is missing.
func defaultAfterIndex(fields map[string]string) string {
	kind, name, namespace := safePart(fields["Kind"]), safePart(fields["Name"]), safePart(fields["Namespace"])
	switch {
	case kind == "" || name == "":
		return ""
	case namespace == "":
		return kind + "-" + name
	default:
		return kind + "-" + namespace + "-" + name
	}
}

// maxFileNameBytes is the longest file name most file systems allow.
const maxFileNameBytes = 255

// withIndex returns the file name made of index, then afterIndex unless it is
// empty, then ext, with afterIndex cut so that the name fits in
// maxFileNameBytes.
func withIndex(index, afterIndex, ext string) string {
	afterIndex = strings.Trim(cut(afterIndex, maxFileNameBytes-len(index)-len("-")-len(ext)), "._-")
	if afterIndex == "" {
		return index + ext
	}
	return index + "-" + afterIndex + ext
}

// cut returns the longest start of s that is at most n bytes long and does
// not split a character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	n = max(n, 0)
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// safePart returns s as one part of a default name: every run of characters
// other than letters, digits, marks and dots, dashes and underscores
// included, becomes a single '_', so that a dash only separates parts.
func safePart(s string) string {
	return safeName(s, func(rune) rune { return '_' })
}

// safeRendered returns s, rendered by a --name template, made safe: every
// character other than letters, digits, marks, dots and underscores becomes a
// '-', and each run of dashes or of underscores becomes a single one.
func safeRendered(s string) string {
	return safeName(s, func(r rune) rune {
		if r == '_' {
			return '_'
		}
		return '-'
	})
}

// safeName returns s lowercased and usable in a file name on any platform,
// with every character other than letters, digits, marks and dots replaced
// by replace and each run of one replacement collapsed to a single one, and
// dots and replacements trimmed from both ends.
func safeName(s string, replace func(rune) rune) string {
	var b strings.Builder
	var last rune
	for _, r := range strings.ToLower(s) {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && r != '.' {
			if r = replace(r); r == last {
				continue
			}
		}
		b.WriteRune(r)
		last = r
	}
	return strings.Trim(b.String(), "._-")
}
