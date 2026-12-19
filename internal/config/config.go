// Package config reads yeh's config file: the color mode and a theme that
// restyles elements.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"github.com/isindir/yeh/internal/theme"
)

// ColorMode is whether highlighting applies styles. Its zero value must be
// ColorAuto, which a config file without a color key means.
type ColorMode int

const (
	ColorAuto ColorMode = iota // only when stdout is a terminal and NO_COLOR is not set
	ColorAlways
	ColorNever
)

var colorModeNames = [...]string{ColorAuto: "auto", ColorAlways: "always", ColorNever: "never"}

// Config is what a config file sets.
type Config struct {
	Color ColorMode
	Theme theme.Theme
}

// fileSchema is what decoding a config file fills in.
type fileSchema struct {
	Color colorModeValue         `yaml:"color"`
	Theme map[string]styleSchema `yaml:"theme"`
}

type styleSchema struct {
	Fg        colorValue `yaml:"fg"`
	Bg        colorValue `yaml:"bg"`
	Bold      bool       `yaml:"bold"`
	Italic    bool       `yaml:"italic"`
	Underline bool       `yaml:"underline"`
}

func (s styleSchema) style() theme.Style {
	return theme.Style{
		Fg:        theme.Color(s.Fg),
		Bg:        theme.Color(s.Bg),
		Bold:      s.Bold,
		Italic:    s.Italic,
		Underline: s.Underline,
	}
}

// styleKeys are the keys a style takes, matching styleSchema's fields.
var (
	styleKeys  = []string{"fg", "bg", "bold", "italic", "underline"}
	colorKeys  = styleKeys[:2]
	attributes = styleKeys[2:]
)

// Help describes the config file in yeh's usage.
var Help = `Config file:
  Read from --config PATH, else YEH_CONFIG, else
  $XDG_CONFIG_HOME/yeh/config.yaml when XDG_CONFIG_HOME is an absolute
  path, else ~/.config/yeh/config.yaml. It may set the color mode and
  restyle elements; elements it leaves out keep their style:

    color: auto            # ` + joinNames(colorModeNames[:], "or") + `
    theme:
      key: {fg: bright-red, bold: true}
      string: {fg: 214}    # 0-255
      comment: {fg: "#808080", italic: true}

` + wrap("Styles take "+joinNames(styleKeys, "and")+". Elements: "+joinNames(theme.ElementNames(), "and")+".", "  ", 72)

// joinNames lists names the way a sentence does, e.g. "a, b and c".
func joinNames(names []string, conjunction string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " " + conjunction + " " + names[len(names)-1]
}

// wrap breaks text into lines of at most width bytes, each starting with
// indent.
func wrap(text, indent string, width int) string {
	var b strings.Builder
	line := indent
	for _, word := range strings.Fields(text) {
		if line != indent && len(line)+1+len(word) > width {
			b.WriteString(line + "\n")
			line = indent
		}
		if line != indent {
			line += " "
		}
		line += word
	}
	return b.String() + line + "\n"
}

// Load reads the config file named by flagPath, else by YEH_CONFIG, else at
// the default location, at the path resolve gives for it. It returns the
// defaults when the default location has no config file.
func Load(flagPath string, resolve func(path string) string, lookupEnv func(string) (string, bool)) (Config, error) {
	cfg := Config{Theme: theme.Default()}
	path, source := locate(flagPath, lookupEnv)
	if path == "" {
		return cfg, nil
	}
	path = resolve(path)
	data, err := os.ReadFile(path)
	if source == defaultLocation && errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("config file from %s: %w", source, err)
	}
	f, err := parse(data)
	if err != nil {
		return Config{}, withPosition(path, err)
	}
	cfg.Color = ColorMode(f.Color)
	for name, s := range f.Theme {
		if name == "" {
			// YAML reads the unquoted key null as a null key.
			name = "null"
		}
		el, _ := theme.ElementNamed(name)
		cfg.Theme[el] = s.style()
	}
	return cfg, nil
}

// defaultLocation is the source of a config file that no flag or variable
// names, which may be missing.
const defaultLocation = "the default location"

// locate returns the config file's path and what named it, or "" when the
// environment names no config directory. A relative XDG_CONFIG_HOME is
// ignored.
func locate(flagPath string, lookupEnv func(string) (string, bool)) (path, source string) {
	if flagPath != "" {
		return flagPath, "--config"
	}
	if env, _ := lookupEnv("YEH_CONFIG"); env != "" {
		return env, "YEH_CONFIG"
	}
	dir, _ := lookupEnv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home, _ := lookupEnv("HOME")
		if home == "" {
			return "", defaultLocation
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "yeh", "config.yaml"), defaultLocation
}

func parse(data []byte) (fileSchema, error) {
	doc, err := parser.ParseBytes(data, 0)
	if err != nil {
		return fileSchema{}, err
	}
	if len(doc.Docs) > 1 {
		second := doc.Docs[1]
		tk := second.GetToken()
		if second.Start != nil {
			tk = second.Start
		}
		return fileSchema{}, &configError{tk: tk, msg: "the config file must hold one document"}
	}
	if len(doc.Docs) == 1 {
		if err := newChecker(doc.Docs[0].Body).firstMistake(); err != nil {
			return fileSchema{}, err
		}
	}
	var f fileSchema
	if err := yaml.UnmarshalWithOptions(data, &f, yaml.Strict()); err != nil {
		return fileSchema{}, err
	}
	return f, nil
}

// checker finds the mistakes that decoding cannot report: unknown element
// names, which decoding into a map accepts, values left empty, which decoding
// cannot tell apart from values left out, and attributes or styles of the
// wrong kind, whose decoding errors cannot name the attribute or element.
type checker struct {
	body ast.Node
	// anchors are in document order, since an alias refers to the last
	// anchor of its name before it.
	anchors []*ast.AnchorNode
}

func newChecker(body ast.Node) *checker {
	c := &checker{body: body}
	ast.Walk(c, body)
	return c
}

func (c *checker) Visit(node ast.Node) ast.Visitor {
	if anchor, ok := node.(*ast.AnchorNode); ok {
		c.anchors = append(c.anchors, anchor)
	}
	return c
}

// resolve returns the value node stands for, through anchors and aliases. An
// alias that refers to no anchor is returned as it is, for decoding to report.
func (c *checker) resolve(node ast.Node) ast.Node {
	for {
		switch n := node.(type) {
		case *ast.AnchorNode:
			node = n.Value
		case *ast.AliasNode:
			anchor := c.anchorFor(n)
			if anchor == nil {
				return n
			}
			node = anchor.Value
		default:
			return node
		}
	}
}

func (c *checker) anchorFor(alias *ast.AliasNode) *ast.AnchorNode {
	name := alias.Value.GetToken().Value
	at := alias.GetToken().Position.Offset
	for _, anchor := range slices.Backward(c.anchors) {
		if anchor.GetToken().Position.Offset < at && anchor.Name.GetToken().Value == name {
			return anchor
		}
	}
	return nil
}

// site is where node is written: past an anchor, but not through an alias.
func site(node ast.Node) ast.Node {
	if anchor, ok := node.(*ast.AnchorNode); ok {
		return anchor.Value
	}
	return node
}

func (c *checker) firstMistake() error {
	top, ok := c.resolve(c.body).(*ast.MappingNode)
	if !ok {
		return nil
	}
	for _, entry := range top.Values {
		switch keyName(entry) {
		case "color":
			if isNull(c.resolve(entry.Value)) {
				return errorAt(key(entry), "color has no value; want "+joinNames(colorModeNames[:], "or"))
			}
		case "theme":
			if err := c.checkTheme(entry.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *checker) checkTheme(node ast.Node) error {
	switch th := c.resolve(node).(type) {
	case *ast.NullNode:
		return nil
	case *ast.MappingNode:
		for _, el := range th.Values {
			if err := c.checkElement(el); err != nil {
				return err
			}
		}
		return nil
	default:
		return errorAt(site(node), "theme must map element names to styles")
	}
}

func (c *checker) checkElement(entry *ast.MappingValueNode) error {
	name := keyName(entry)
	if _, ok := theme.ElementNamed(name); !ok || !isPlainKey(key(entry)) {
		return errorAt(key(entry), fmt.Sprintf("unknown element %q", name))
	}
	value := c.resolve(entry.Value)
	if isAlias(value) {
		return nil
	}
	style, ok := value.(*ast.MappingNode)
	if !ok {
		return errorAt(key(entry), fmt.Sprintf("style of %s must be a mapping of %s", name, joinNames(styleKeys, "and")))
	}
	for _, attr := range style.Values {
		attrName := keyName(attr)
		attrValue := c.resolve(attr.Value)
		switch {
		case isAlias(attrValue):
		case isNull(attrValue) && slices.Contains(colorKeys, attrName):
			return errorAt(key(attr), attrName+` has no color; quote "#rrggbb" colors, since an unquoted # starts a comment`)
		case isNull(attrValue) && slices.Contains(attributes, attrName):
			return errorAt(key(attr), attrName+" has no value; want true or false")
		case slices.Contains(colorKeys, attrName):
			if _, ok := parseColor(attrValue); !ok {
				return invalidColor(site(attr.Value), attrValue)
			}
		case slices.Contains(attributes, attrName) && !isBool(attrValue):
			return errorAt(site(attr.Value), fmt.Sprintf("invalid %s %q: want true or false", attrName, text(attrValue)))
		}
	}
	return nil
}

// key is the node naming entry's key, inside the ? of an explicit key.
func key(entry *ast.MappingValueNode) ast.Node {
	if explicit, ok := entry.Key.(*ast.MappingKeyNode); ok {
		return explicit.Value
	}
	return entry.Key
}

func keyName(entry *ast.MappingValueNode) string { return key(entry).GetToken().Value }

func isNull(node ast.Node) bool {
	_, ok := node.(*ast.NullNode)
	return ok
}

func isAlias(node ast.Node) bool {
	_, ok := node.(*ast.AliasNode)
	return ok
}

func isBool(node ast.Node) bool {
	_, ok := node.(*ast.BoolNode)
	return ok
}

// isPlainKey reports whether node is a string, or the null that an unquoted
// "null" key reads as.
func isPlainKey(node ast.Node) bool {
	switch node.(type) {
	case *ast.StringNode:
		return true
	case *ast.NullNode:
		return node.GetToken().Value == "null"
	default:
		return false
	}
}

type colorModeValue ColorMode

func (m *colorModeValue) UnmarshalYAML(node ast.Node) error {
	mode := slices.Index(colorModeNames[:], text(node))
	if mode < 0 {
		return errorAt(node, fmt.Sprintf("invalid color mode %q: want %s", text(node), joinNames(colorModeNames[:], "or")))
	}
	*m = colorModeValue(mode)
	return nil
}

type colorValue theme.Color

func (c *colorValue) UnmarshalYAML(node ast.Node) error {
	color, ok := parseColor(node)
	if !ok {
		return invalidColor(node, node)
	}
	*c = colorValue(color)
	return nil
}

// parseColor parses the source text of node, since YAML reads numbers such as
// 010 as octal.
func parseColor(node ast.Node) (theme.Color, bool) {
	switch node.(type) {
	case *ast.IntegerNode, *ast.StringNode:
		return theme.ParseColor(text(node))
	default:
		return theme.Color{}, false
	}
}

// invalidColor reports value at at, which is an alias when value is written
// elsewhere.
func invalidColor(at, value ast.Node) error {
	return errorAt(at, fmt.Sprintf(`invalid color %q: want a name such as bright-red, a number 0–255 or "#rrggbb"`, text(value)))
}

// text is how node reads in the config file.
func text(node ast.Node) string {
	if s, ok := node.(*ast.StringNode); ok {
		return s.Value
	}
	return node.String()
}

// configError is a mistake at a place in the config file.
type configError struct {
	tk  *token.Token
	msg string
}

func errorAt(node ast.Node, msg string) error { return &configError{tk: node.GetToken(), msg: msg} }

func (e *configError) Error() string          { return e.msg }
func (e *configError) GetToken() *token.Token { return e.tk }
func (e *configError) GetMessage() string     { return e.msg }

// withPosition prefixes err with PATH:LINE:COL when it has a position, and
// with PATH otherwise.
func withPosition(path string, err error) error {
	var located interface {
		GetToken() *token.Token
		GetMessage() string
	}
	if errors.As(err, &located) {
		if tk := located.GetToken(); tk != nil && tk.Position != nil {
			return fmt.Errorf("%s:%d:%d: %s", path, tk.Position.Line, tk.Position.Column, located.GetMessage())
		}
	}
	return fmt.Errorf("%s: %w", path, err)
}
