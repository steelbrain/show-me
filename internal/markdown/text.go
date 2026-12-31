package markdown

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// Colors are from the terminal's own palette, so they follow its theme.
const (
	colorLink    = 34 // blue
	colorHeading = 35 // magenta
	colorCode    = 36 // cyan
)

const (
	escapeReset = "\x1b[0m"
	linkEnd     = "\x1b]8;;\x1b\\"

	// maxAddress is a length that terminals are known to accept for links.
	maxAddress = 2000
)

type style struct {
	bold      bool
	dim       bool
	italic    bool
	underline bool
	strike    bool
	color     int
}

type link struct {
	address string
	id      int
	// destination is the address as written in the document.
	destination string
}

type attributes struct {
	style style
	link  link
}

// wrap returns s with the escape sequences that turn the attributes on and off.
func (a *attributes) wrap(s string) string {
	var codes []string
	for _, attribute := range []struct {
		on   bool
		code int
	}{
		{a.style.bold, 1},
		{a.style.dim, 2},
		{a.style.italic, 3},
		{a.style.underline, 4},
		{a.style.strike, 9},
		{a.style.color != 0, a.style.color},
	} {
		if attribute.on {
			codes = append(codes, strconv.Itoa(attribute.code))
		}
	}
	if len(codes) > 0 {
		s = "\x1b[" + strings.Join(codes, ";") + "m" + s + escapeReset
	}
	if a.link.address != "" {
		s = fmt.Sprintf("\x1b]8;id=%d;%s\x1b\\%s%s", a.link.id, a.link.address, s, linkEnd)
	}
	return s
}

func dim(s string) string {
	return (&attributes{style: style{dim: true}}).wrap(s)
}

// escapeAddress makes an address safe inside an escape sequence. It returns ""
// for one that is too long for terminals.
func escapeAddress(address string) string {
	var out strings.Builder
	for i := range len(address) {
		if c := address[i]; c <= ' ' || c >= 0x7f {
			fmt.Fprintf(&out, "%%%02X", c)
		} else {
			out.WriteByte(c)
		}
	}
	if out.Len() > maxAddress {
		return ""
	}
	return out.String()
}

// glyph is one user-perceived character.
type glyph struct {
	text  string
	width int
	// lineBreak says whether a line can, must, or must not end after the glyph.
	lineBreak int
	attrs     *attributes
}

// glyphs splits the text of p. Splitting it as a whole finds the right breaks in
// words that are only partly styled.
func (p *part) glyphs() []glyph {
	rest := p.text.String()
	glyphs := make([]glyph, 0, len(rest))
	offset, current, state := 0, 0, -1
	for rest != "" {
		for current+1 < len(p.runs) && p.runs[current+1].start <= offset {
			current++
		}
		var g glyph
		var boundaries int
		g.text, rest, boundaries, state = uniseg.StepString(rest, state)
		g.width = boundaries >> uniseg.ShiftWidth
		g.lineBreak = boundaries & uniseg.MaskLine
		// Keep paths, addresses, and flags such as --no-fit in one piece. Unicode
		// allows breaks after their slashes and hyphens.
		if g.lineBreak == uniseg.LineCanBreak && !isSpace(g) && g.text[0] < utf8.RuneSelf && rest[0] < utf8.RuneSelf {
			g.lineBreak = uniseg.LineDontBreak
		}
		g.attrs = p.runs[current].attrs
		glyphs = append(glyphs, g)
		offset += len(g.text)
	}
	return glyphs
}

// wrap splits glyphs into lines of at most width columns. It drops the spaces and
// newlines at line ends, and blank lines at the start and end.
func wrap(glyphs []glyph, width int) [][]glyph {
	var lines [][]glyph
	add := func(line []glyph) {
		line = trimRight(line)
		if len(line) > 0 || len(lines) > 0 {
			lines = append(lines, line)
		}
	}

	start, used := 0, 0
	breakAt, usedAtBreak := 0, 0 // the last place where the line can end
	for i, g := range glyphs {
		// Spaces may hang over the edge, because they are dropped there.
		for used+g.width > width && !isSpace(g) && i > start {
			if breakAt <= start {
				breakAt, usedAtBreak = i, used
			}
			add(glyphs[start:breakAt])
			start = breakAt
			used -= usedAtBreak
		}
		used += g.width
		switch g.lineBreak {
		case uniseg.LineMustBreak:
			add(glyphs[start : i+1])
			start, used = i+1, 0
		case uniseg.LineCanBreak:
			breakAt, usedAtBreak = i+1, used
		}
	}
	add(glyphs[start:])
	for len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func isSpace(g glyph) bool {
	return g.text == " " || g.text == "\n"
}

func trimRight(line []glyph) []glyph {
	for len(line) > 0 && isSpace(line[len(line)-1]) {
		line = line[:len(line)-1]
	}
	return line
}

func lineWidth(line []glyph) int {
	width := 0
	for _, g := range line {
		width += g.width
	}
	return width
}

// naturalWidth returns the width of the text when it is not wrapped, and the
// width of its longest piece that cannot be wrapped.
func naturalWidth(glyphs []glyph) (natural int, longest int) {
	for _, line := range wrap(glyphs, math.MaxInt) {
		natural = max(natural, lineWidth(line))
	}
	word := 0
	for _, g := range glyphs {
		if !isSpace(g) {
			word += g.width
			longest = max(longest, word)
		}
		if g.lineBreak != uniseg.LineDontBreak {
			word = 0
		}
	}
	return natural, longest
}

// paint returns a line as text with escape sequences. All styles and links are
// closed at its end.
func paint(line []glyph) string {
	var out, text strings.Builder
	for i, g := range line {
		text.WriteString(g.text)
		if i+1 == len(line) || *line[i+1].attrs != *g.attrs {
			out.WriteString(g.attrs.wrap(text.String()))
			text.Reset()
		}
	}
	return out.String()
}

func expandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var out strings.Builder
	column := 0
	for _, c := range s {
		if c == '\t' {
			spaces := tabWidth - column%tabWidth
			out.WriteString(strings.Repeat(" ", spaces))
			column += spaces
			continue
		}
		out.WriteRune(c)
		column++
	}
	return out.String()
}
