package split

import (
	"strings"
	"text/template"
	"unicode"

	"github.com/goccy/go-yaml"
)

// fields are what a document's split file name is made from, as written in
// the document, each empty when absent.
type fields struct {
	Kind, Name, Namespace, APIVersion string
}

// readFields reads the naming fields of doc, or reports that doc cannot be
// read for naming.
func readFields(doc string) (fields, bool) {
	var m struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string `yaml:"kind"`
		Metadata   struct {
			Name      string `yaml:"name"`
			Namespace string `yaml:"namespace"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(doc), &m); err != nil {
		return fields{}, false
	}
	return fields{Kind: m.Kind, Name: m.Metadata.Name, Namespace: m.Metadata.Namespace, APIVersion: m.APIVersion}, true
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
	f, ok := readFields(doc)
	if !ok {
		return index + ".yaml", nil
	}
	if n.template == nil {
		return join(index, defaultStem(f), ".yaml"), nil
	}
	var rendered strings.Builder
	data := map[string]string{"Kind": f.Kind, "Name": f.Name, "Namespace": f.Namespace, "APIVersion": f.APIVersion}
	if err := n.template.Execute(&rendered, data); err != nil {
		return "", err
	}
	stem, ext := strings.ToLower(strings.TrimSpace(rendered.String())), ".yaml"
	for _, e := range []string{".yaml", ".yml"} {
		if trimmed, ok := strings.CutSuffix(stem, e); ok {
			stem, ext = trimmed, e
			break
		}
	}
	return join(index, safeName(stem), ext), nil
}

// defaultStem names a document by its kind, namespace and name, or not at all
// when it lacks a kind or a name.
func defaultStem(f fields) string {
	kind, name, namespace := safeName(f.Kind), safeName(f.Name), safeName(f.Namespace)
	switch {
	case kind == "" || name == "":
		return ""
	case namespace == "":
		return kind + "-" + name
	default:
		return kind + "-" + namespace + "-" + name
	}
}

// join returns the file name made of index, then stem unless it is empty, then
// ext.
func join(index, stem, ext string) string {
	if stem == "" {
		return index + ext
	}
	return index + "-" + stem + ext
}

// safeName returns s lowercased and usable in a file name on any platform:
// every run of characters other than letters, digits, '.', '_' and '-'
// becomes a single '-', and dots and dashes are trimmed from both ends.
func safeName(s string) string {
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
