// Package config reads yeh's config file: the color mode and a theme that
// restyles elements.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"github.com/isindir/yeh/internal/theme"
)

// ColorMode is whether highlighting applies styles.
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
	Bold      flagValue  `yaml:"bold"`
	Italic    flagValue  `yaml:"italic"`
	Underline flagValue  `yaml:"underline"`
}

// Load reads the config file at path, or at the default location when path is
// "". It returns the defaults when there is no config file.
func Load(path string, lookupEnv func(string) (string, bool)) (Config, error) {
	cfg := Config{Theme: theme.Default()}
	optional := path == ""
	if optional {
		path = defaultPath(lookupEnv)
	}
	if path == "" {
		return cfg, nil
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
		return Config{}, locate(path, err)
	}
	cfg.Color = ColorMode(f.Color)
	for name, s := range f.Theme {
		if name == "" {
			// YAML reads the unquoted key null as a null key.
			name = "null"
		}
		el, _ := theme.ElementNamed(name)
		cfg.Theme[el] = theme.Style{
			Fg:        theme.Color(s.Fg),
			Bg:        theme.Color(s.Bg),
			Bold:      bool(s.Bold),
			Italic:    bool(s.Italic),
			Underline: bool(s.Underline),
		}
	}
	return cfg, nil
}

// defaultPath is where the config file lives when no path is given, or ""
// when the environment names no config directory. The XDG base directory spec
// says a relative XDG_CONFIG_HOME is invalid and must be ignored.
func defaultPath(lookupEnv func(string) (string, bool)) string {
	dir, _ := lookupEnv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home, _ := lookupEnv("HOME")
		if home == "" {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "yeh", "config.yaml")
}

func parse(data []byte) (file, error) {
	doc, err := parser.ParseBytes(data, 0)
	if err != nil {
		return file{}, err
	}
	for _, d := range doc.Docs {
		if err := checkTheme(d.Body); err != nil {
			return file{}, err
		}
	}
	var f file
	if err := yaml.UnmarshalWithOptions(data, &f, yaml.Strict()); err != nil {
		return file{}, err
	}
	return f, nil
}

// checkTheme finds the mistakes in the theme that decoding cannot report:
// unknown element names, which decoding into a map accepts, and colors left
// empty, which decoding cannot tell apart from colors left out.
func checkTheme(body ast.Node) error {
	top, ok := body.(*ast.MappingNode)
	if !ok {
		return nil
	}
	for _, entry := range top.Values {
		if entry.Key.GetToken().Value != "theme" {
			continue
		}
		switch th := entry.Value.(type) {
		case *ast.NullNode:
		case *ast.MappingNode:
			for _, el := range th.Values {
				if err := checkElement(el); err != nil {
					return err
				}
			}
		default:
			return errorAt(entry.Value, "theme must map element names to styles")
		}
	}
	return nil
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
		if _, null := attr.Value.(*ast.NullNode); null && (key == "fg" || key == "bg") {
			return errorAt(attr.Key, key+` has no color; quote "#rrggbb" colors, since an unquoted # starts a comment`)
		}
	}
	return nil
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

// parseColor reads a color name, a 256-color number or "#rrggbb".
func parseColor(node ast.Node) (theme.Color, bool) {
	switch n := node.(type) {
	case *ast.IntegerNode:
		if v, ok := n.Value.(uint64); ok && v <= 255 {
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

type flagValue bool

func (f *flagValue) UnmarshalYAML(node ast.Node) error {
	b, ok := node.(*ast.BoolNode)
	if !ok {
		return errorAt(node, fmt.Sprintf("invalid %q: want true or false", text(node)))
	}
	*f = flagValue(b.Value)
	return nil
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

// locate prefixes err with the path, line and column it is about, the way
// compilers do, so terminals and editors can jump to it.
func locate(path string, err error) error {
	var located interface {
		GetToken() *token.Token
		GetMessage() string
	}
	if errors.As(err, &located) && located.GetToken() != nil && located.GetToken().Position != nil {
		pos := located.GetToken().Position
		return fmt.Errorf("%s:%d:%d: %s", path, pos.Line, pos.Column, located.GetMessage())
	}
	return fmt.Errorf("%s: %w", path, err)
}
