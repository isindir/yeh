// Package theme holds the style of every element and the default theme.
package theme

import (
	"slices"
	"strconv"
	"strings"
)

// Element is a category of YAML syntax that gets its own style.
type Element int

const (
	Key Element = iota
	String
	Number
	Bool
	Null
	Comment
	BlockScalar
	Anchor
	Alias
	Tag
	Document
	Indicator
	Invalid

	elementCount
)

var elementNames = [elementCount]string{
	Key:         "key",
	String:      "string",
	Number:      "number",
	Bool:        "bool",
	Null:        "null",
	Comment:     "comment",
	BlockScalar: "block-scalar",
	Anchor:      "anchor",
	Alias:       "alias",
	Tag:         "tag",
	Document:    "document",
	Indicator:   "indicator",
	Invalid:     "invalid",
}

// ElementNamed returns the element a config file calls name.
func ElementNamed(name string) (Element, bool) {
	el := slices.Index(elementNames[:], name)
	if el < 0 {
		return 0, false
	}
	return Element(el), true
}

// ElementNames returns the name of every element, in order.
func ElementNames() []string { return slices.Clone(elementNames[:]) }

type colorKind uint8

const (
	noColor colorKind = iota
	basic
	indexed
	rgb
)

// Color is a terminal color, or no color when zero.
type Color struct {
	kind    colorKind
	n       uint8
	r, g, b uint8
}

// Basic is one of the 16 standard terminal colors: 0–7 normal, 8–15 bright.
func Basic(n uint8) Color { return Color{kind: basic, n: n} }

// Indexed is a color from the 256-color palette.
func Indexed(n uint8) Color { return Color{kind: indexed, n: n} }

// RGB is a 24-bit color.
func RGB(r, g, b uint8) Color { return Color{kind: rgb, r: r, g: g, b: b} }

var (
	Black     = Basic(0)
	Yellow    = Basic(3)
	Blue      = Basic(4)
	Magenta   = Basic(5)
	Cyan      = Basic(6)
	BrightRed = Basic(9)
)

var basicNames = [16]string{
	"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"bright-black", "bright-red", "bright-green", "bright-yellow",
	"bright-blue", "bright-magenta", "bright-cyan", "bright-white",
}

// ParseColor reads a standard color name such as bright-red, a decimal
// 256-color number without leading zeros, or "#rrggbb".
func ParseColor(s string) (Color, bool) {
	if n := slices.Index(basicNames[:], s); n >= 0 {
		return Basic(uint8(n)), true
	}
	if len(s) == len("#rrggbb") && s[0] == '#' {
		if v, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
			return RGB(uint8(v>>16), uint8(v>>8), uint8(v)), true
		}
		return Color{}, false
	}
	if len(s) > 1 && s[0] == '0' {
		return Color{}, false
	}
	if v, err := strconv.ParseUint(s, 10, 8); err == nil {
		return Indexed(uint8(v)), true
	}
	return Color{}, false
}

func (c Color) params(background bool) string {
	switch c.kind {
	case basic:
		base := 30
		if c.n >= 8 {
			base = 90 - 8
		}
		if background {
			base += 10
		}
		return strconv.Itoa(base + int(c.n))
	case indexed:
		return extendedColorParam(background) + ";5;" + strconv.Itoa(int(c.n))
	case rgb:
		return extendedColorParam(background) + ";2;" + strconv.Itoa(int(c.r)) + ";" + strconv.Itoa(int(c.g)) + ";" + strconv.Itoa(int(c.b))
	default:
		return ""
	}
}

// extendedColorParam is the parameter that introduces a 256-color or 24-bit color.
func extendedColorParam(background bool) string {
	if background {
		return "48"
	}
	return "38"
}

// Style is how one element is drawn.
type Style struct {
	Fg, Bg                  Color
	Bold, Italic, Underline bool
}

// SGR returns the escape sequence that turns the style on, or "" for a style
// that changes nothing.
func (s Style) SGR() string {
	var params []string
	for _, attr := range []struct {
		on    bool
		param string
	}{{s.Bold, "1"}, {s.Italic, "3"}, {s.Underline, "4"}} {
		if attr.on {
			params = append(params, attr.param)
		}
	}
	if p := s.Fg.params(false); p != "" {
		params = append(params, p)
	}
	if p := s.Bg.params(true); p != "" {
		params = append(params, p)
	}
	if len(params) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(params, ";") + "m"
}

// Theme maps every element to its style.
type Theme [elementCount]Style

// Default is yeh's built-in theme, which keeps yh's colors.
func Default() Theme {
	var t Theme
	t[Key] = Style{Fg: BrightRed}
	t[String] = Style{Fg: Yellow}
	t[Number] = Style{Fg: Blue}
	t[Bool] = Style{Fg: Blue}
	t[Null] = Style{Fg: Blue}
	t[Comment] = Style{Fg: Indexed(245)}
	t[BlockScalar] = Style{Fg: Indexed(251)}
	t[Anchor] = Style{Fg: Cyan}
	t[Alias] = Style{Fg: Cyan}
	t[Tag] = Style{Fg: Magenta}
	t[Document] = Style{Fg: Indexed(240)}
	t[Invalid] = Style{Fg: Black, Bg: BrightRed}
	return t
}
