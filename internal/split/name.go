package split

import (
	"strings"
	"text/template"
	"unicode"

	"github.com/goccy/go-yaml"
)

// fields are what a document's split file name is made from, as written in
// the document, each empty when absent or when the document cannot be read.
type fields struct {
	Kind, Name, Namespace, APIVersion string
}

// readFields reads the naming fields of doc.
func readFields(doc string) fields {
	var m struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string `yaml:"kind"`
		Metadata   struct {
			Name      string `yaml:"name"`
			Namespace string `yaml:"namespace"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(doc), &m); err != nil {
		return fields{}
	}
	return fields{Kind: m.Kind, Name: m.Metadata.Name, Namespace: m.Metadata.Namespace, APIVersion: m.APIVersion}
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
	t, err := template.New("name").Parse(text)
	if err != nil {
		return Namer{}, err
	}
	return Namer{template: t}, nil
}

// FileName returns the split file name of doc, starting with index.
func (n Namer) FileName(index, doc string) (string, error) {
	f := readFields(doc)
	if n.template == nil {
		return defaultFileName(index, f), nil
	}
	var rendered strings.Builder
	if err := n.template.Execute(&rendered, f); err != nil {
		return "", err
	}
	stem, ext := strings.ToLower(rendered.String()), ".yaml"
	for _, e := range []string{".yaml", ".yml"} {
		if trimmed, ok := strings.CutSuffix(stem, e); ok {
			stem, ext = trimmed, e
			break
		}
	}
	if name := safe(stem); name != "" {
		return index + "-" + name + ext, nil
	}
	return index + ext, nil
}

// defaultFileName names a document by its kind, namespace and name, or by
// index alone when it lacks a kind or a name.
func defaultFileName(index string, f fields) string {
	kind, name, namespace := safe(f.Kind), safe(f.Name), safe(f.Namespace)
	if kind == "" || name == "" {
		return index + ".yaml"
	}
	parts := []string{index, kind}
	if namespace != "" {
		parts = append(parts, namespace)
	}
	return strings.Join(append(parts, name), "-") + ".yaml"
}

// safe returns s lowercased and usable in a file name on any platform: every
// run of characters other than letters, digits, '.', '_' and '-' becomes a
// single '-', and dots and dashes are trimmed from both ends.
func safe(s string) string {
	var b strings.Builder
	replaced := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._-", r) {
			b.WriteRune(r)
			replaced = false
		} else if !replaced {
			b.WriteByte('-')
			replaced = true
		}
	}
	return strings.Trim(b.String(), ".-")
}
