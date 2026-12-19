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
	"strconv"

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

var colorModeNames = map[string]ColorMode{"auto": ColorAuto, "always": ColorAlways, "never": ColorNever}

// Config is what a config file sets.
type Config struct {
	Color ColorMode
	Theme theme.Theme
}

type file struct {
	Color colorModeValue       `yaml:"color"`
	Theme map[string]styleFile `yaml:"theme"`
}

type styleFile struct {
	Fg        colorValue `yaml:"fg"`
	Bg        colorValue `yaml:"bg"`
	Bold      bool       `yaml:"bold"`
	Italic    bool       `yaml:"italic"`
	Underline bool       `yaml:"underline"`
}

func (s styleFile) style() theme.Style {
	return theme.Style{
		Fg:        theme.Color(s.Fg),
		Bg:        theme.Color(s.Bg),
		Bold:      s.Bold,
		Italic:    s.Italic,
		Underline: s.Underline,
	}
}

var attributes = []string{"bold", "italic", "underline"}

// Load reads the config file named by flagPath, else by YEH_CONFIG, else at
// the default location, resolving a relative path against dir. It returns the
// defaults when the default location has no config file.
func Load(flagPath, dir string, lookupEnv func(string) (string, bool)) (Config, error) {
	cfg := Config{Theme: theme.Default()}
	path, optional := locate(flagPath, lookupEnv)
	if path == "" {
		return cfg, nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	data, err := os.ReadFile(path)
	if optional && errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, err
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

// locate returns the config file's path, and whether it may be missing, or ""
// when the environment names no config directory. A relative XDG_CONFIG_HOME
// is ignored.
func locate(flagPath string, lookupEnv func(string) (string, bool)) (path string, optional bool) {
	if flagPath != "" {
		return flagPath, false
	}
	if env, _ := lookupEnv("YEH_CONFIG"); env != "" {
		return env, false
	}
	dir, _ := lookupEnv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home, _ := lookupEnv("HOME")
		if home == "" {
			return "", true
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "yeh", "config.yaml"), true
}

func parse(data []byte) (file, error) {
	doc, err := parser.ParseBytes(data, 0)
	if err != nil {
		return file{}, err
	}
	if len(doc.Docs) > 1 {
		second := doc.Docs[1]
		tk := second.GetToken()
		if second.Start != nil {
			tk = second.Start
		}
		return file{}, &configError{tk: tk, msg: "the config file must hold one document"}
	}
	if len(doc.Docs) == 1 {
		if err := check(doc.Docs[0].Body); err != nil {
			return file{}, err
		}
	}
	var f file
	if err := yaml.UnmarshalWithOptions(data, &f, yaml.Strict()); err != nil {
		return file{}, err
	}
	return f, nil
}

// check finds the mistakes that decoding cannot report: unknown element
// names, which decoding into a map accepts, values left empty, which decoding
// cannot tell apart from values left out, and attributes that are not bools,
// whose decoding errors cannot name the attribute.
func check(body ast.Node) error {
	top, ok := body.(*ast.MappingNode)
	if !ok {
		return nil
	}
	for _, entry := range top.Values {
		switch entry.Key.GetToken().Value {
		case "color":
			if isNull(entry.Value) {
				return errorAt(entry.Key, "color has no value; want auto, always or never")
			}
		case "theme":
			if err := checkTheme(entry.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkTheme(node ast.Node) error {
	switch th := node.(type) {
	case *ast.NullNode:
		return nil
	case *ast.MappingNode:
		for _, el := range th.Values {
			if err := checkElement(el); err != nil {
				return err
			}
		}
		return nil
	default:
		return errorAt(node, "theme must map element names to styles")
	}
}

func checkElement(entry *ast.MappingValueNode) error {
	name := entry.Key.GetToken().Value
	if _, ok := theme.ElementNamed(name); !ok || !isPlainKey(entry.Key) {
		return errorAt(entry.Key, fmt.Sprintf("unknown element %q", name))
	}
	value := entry.Value
	if anchor, ok := value.(*ast.AnchorNode); ok {
		value = anchor.Value
	}
	if _, ok := value.(*ast.AliasNode); ok {
		return nil
	}
	style, ok := value.(*ast.MappingNode)
	if !ok {
		return errorAt(entry.Key, fmt.Sprintf("style of %s must be a mapping of fg, bg, bold, italic and underline", name))
	}
	for _, attr := range style.Values {
		key := attr.Key.GetToken().Value
		switch {
		case (key == "fg" || key == "bg") && isNull(attr.Value):
			return errorAt(attr.Key, key+` has no color; quote "#rrggbb" colors, since an unquoted # starts a comment`)
		case slices.Contains(attributes, key) && isNull(attr.Value):
			return errorAt(attr.Key, key+" has no value; want true or false")
		case slices.Contains(attributes, key) && !isBoolOrAlias(attr.Value):
			return errorAt(attr.Value, fmt.Sprintf("invalid %s %q: want true or false", key, text(attr.Value)))
		}
	}
	return nil
}

func isNull(node ast.Node) bool {
	_, ok := node.(*ast.NullNode)
	return ok
}

func isBoolOrAlias(node ast.Node) bool {
	switch node.(type) {
	case *ast.BoolNode, *ast.AliasNode:
		return true
	default:
		return false
	}
}

// isPlainKey reports whether key is a string, or the null that an unquoted
// "null" key reads as.
func isPlainKey(key ast.MapKeyNode) bool {
	switch key.(type) {
	case *ast.StringNode:
		return true
	case *ast.NullNode:
		return key.GetToken().Value == "null"
	default:
		return false
	}
}

type colorModeValue ColorMode

func (m *colorModeValue) UnmarshalYAML(node ast.Node) error {
	mode, ok := colorModeNames[text(node)]
	if !ok {
		return errorAt(node, fmt.Sprintf("invalid color mode %q: want auto, always or never", text(node)))
	}
	*m = colorModeValue(mode)
	return nil
}

type colorValue theme.Color

func (c *colorValue) UnmarshalYAML(node ast.Node) error {
	color, ok := parseColor(node)
	if !ok {
		return errorAt(node, fmt.Sprintf(`invalid color %q: want a name such as bright-red, a number 0–255 or "#rrggbb"`, text(node)))
	}
	*c = colorValue(color)
	return nil
}

// parseColor reads a color name, a decimal 256-color number or "#rrggbb".
func parseColor(node ast.Node) (theme.Color, bool) {
	switch n := node.(type) {
	case *ast.IntegerNode:
		// YAML reads 010 as octal, so the number is read from the source text.
		digits := n.GetToken().Value
		if len(digits) > 1 && digits[0] == '0' {
			return theme.Color{}, false
		}
		if v, err := strconv.ParseUint(digits, 10, 8); err == nil {
			return theme.Indexed(uint8(v)), true
		}
	case *ast.StringNode:
		if c, ok := theme.ColorNamed(n.Value); ok {
			return c, true
		}
		if len(n.Value) == len("#rrggbb") && n.Value[0] == '#' {
			if v, err := strconv.ParseUint(n.Value[1:], 16, 32); err == nil {
				return theme.RGB(uint8(v>>16), uint8(v>>8), uint8(v)), true
			}
		}
	}
	return theme.Color{}, false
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
