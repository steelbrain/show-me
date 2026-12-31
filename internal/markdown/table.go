package markdown

import (
	"strings"

	"github.com/rivo/uniseg"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
)

// minColumn is the narrowest column worth drawing. Tables that need narrower ones
// are written as a list of rows.
const minColumn = 3

type tableRow [][]glyph

func (r *renderer) table(n *extast.Table) {
	var header tableRow
	var rows []tableRow
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		_, isHeader := child.(*extast.TableHeader)
		row := r.tableRow(child, isHeader)
		if isHeader {
			header = row
		} else {
			rows = append(rows, row)
		}
	}
	if !r.drawTable(header, rows, n.Alignments, make([]int, len(header))) {
		r.tableAsList(header, rows)
	}
	r.tableAddresses(r.addresses)
	r.addresses = nil
}

// tableAddress is a line below a table with the address of a link in it.
type tableAddress struct {
	line string
	// onlyIfCut is the number of a link that shows its address in the table, or 0.
	// It needs the line only if its text did not fit.
	onlyIfCut int
}

// tableAddresses writes the addresses of the links in a table below it. They are
// not wrapped, so that they can be copied.
func (r *renderer) tableAddresses(addresses []tableAddress) {
	written := make(map[string]bool)
	for _, address := range addresses {
		if written[address.line] || address.onlyIfCut != 0 && !r.cutLinks[address.onlyIfCut] {
			continue
		}
		r.line(dim(address.line))
		written[address.line] = true
	}
}

// wrap is like the function wrap, and remembers the links that it cuts.
func (r *renderer) wrap(glyphs []glyph, width int) [][]glyph {
	lines := wrap(glyphs, width)
	for i := 1; i < len(lines); i++ {
		if len(lines[i-1]) == 0 || len(lines[i]) == 0 {
			continue
		}
		id := lines[i][0].attrs.link.id
		if id != 0 && id == lines[i-1][len(lines[i-1])-1].attrs.link.id {
			if r.cutLinks == nil {
				r.cutLinks = make(map[int]bool)
			}
			r.cutLinks[id] = true
		}
	}
	return lines
}

// drawTable writes a table with as many columns as header, which can be empty
// cells. No row may have more. Columns are at least as wide as code, the width of
// their text that must not be wrapped. It reports false, without writing
// anything, when the table does not fit.
func (r *renderer) drawTable(header tableRow, rows []tableRow, alignments []extast.Alignment, code []int) bool {
	widths, ok := columnWidths(append([]tableRow{header}, rows...), code, r.available()-3*len(header)-1)
	if !ok {
		return false
	}

	// Lines between rows are only needed to tell wrapped rows apart.
	separate := false
	for _, row := range rows {
		for i, cell := range row {
			separate = separate || len(wrap(cell, widths[i])) > 1
		}
	}

	r.tableRule(widths, "┌", "┬", "┐")
	hasHeader := false
	for _, cell := range header {
		hasHeader = hasHeader || len(cell) > 0
	}
	if hasHeader {
		r.tableLines(header, widths, alignments)
		if len(rows) > 0 {
			r.tableRule(widths, "├", "┼", "┤")
		}
	}
	for i, row := range rows {
		if i > 0 && separate {
			r.tableRule(widths, "├", "┼", "┤")
		}
		r.tableLines(row, widths, alignments)
	}
	r.tableRule(widths, "└", "┴", "┘")
	return true
}

func (r *renderer) tableRow(n ast.Node, header bool) tableRow {
	var row tableRow
	for cell := n.FirstChild(); cell != nil; cell = cell.NextSibling() {
		b := r.newBuilder()
		b.inTable = true
		b.style.bold = header
		b.children(cell, 0)
		row = append(row, b.current.glyphs())
	}
	return row
}

// columnWidths fits the columns into room, taking space from the widest ones
// first and breaking words only when nothing else is left. It reports false when
// the columns would become too narrow.
func columnWidths(rows []tableRow, code []int, room int) ([]int, bool) {
	columns := len(code)
	widths := make([]int, columns)
	words := make([]int, columns)
	for _, row := range rows {
		for i, cell := range row {
			natural, word := naturalWidth(cell)
			widths[i] = max(widths[i], natural, 1)
			words[i] = max(words[i], word, minColumn)
		}
	}
	total := 0
	for i := range widths {
		if code[i] > max(room, 0) {
			return nil, false
		}
		words[i] = max(words[i], code[i])
		widths[i] = min(widths[i], max(room, 1))
		total += widths[i]
	}
	if total <= room {
		return widths, true
	}
	if room < columns*minColumn {
		return nil, false
	}
	for ; total > room; total-- {
		widest, widestWrappable := 0, -1
		for i, width := range widths {
			if width > widths[widest] {
				widest = i
			}
			if width > words[i] && (widestWrappable < 0 || width > widths[widestWrappable]) {
				widestWrappable = i
			}
		}
		if widestWrappable >= 0 {
			widest = widestWrappable
		}
		widths[widest]--
	}
	for i, width := range widths {
		if width < code[i] {
			return nil, false
		}
	}
	return widths, true
}

func (r *renderer) tableRule(widths []int, left string, middle string, right string) {
	segments := make([]string, len(widths))
	for i, width := range widths {
		segments[i] = strings.Repeat("─", width+2)
	}
	r.line(dim(left + strings.Join(segments, middle) + right))
}

func (r *renderer) tableLines(row tableRow, widths []int, alignments []extast.Alignment) {
	cells := make([][][]glyph, len(widths))
	height := 1
	for i := range min(len(row), len(widths)) {
		cells[i] = r.wrap(row[i], widths[i])
		height = max(height, len(cells[i]))
	}
	bar := dim("│")
	for y := range height {
		var out strings.Builder
		out.WriteString(bar)
		for i, width := range widths {
			var line []glyph
			if y < len(cells[i]) {
				line = cells[i][y]
			}
			space := max(width-lineWidth(line), 0)
			left := 0
			if i < len(alignments) {
				switch alignments[i] {
				case extast.AlignRight:
					left = space
				case extast.AlignCenter:
					left = space / 2
				}
			}
			out.WriteString(strings.Repeat(" ", left+1))
			out.WriteString(paint(line))
			out.WriteString(strings.Repeat(" ", space-left+1))
			out.WriteString(bar)
		}
		r.line(out.String())
	}
}

// tableAsList writes each row as "header: value" lines, for tables with too many
// columns for the width.
func (r *renderer) tableAsList(header tableRow, rows []tableRow) {
	if len(rows) == 0 {
		rows = []tableRow{nil}
	}
	for i, row := range rows {
		if i > 0 {
			r.gap = len(r.prefixes)
		}
		for column, name := range header {
			var value []glyph
			if column < len(row) {
				value = row[column]
			}
			r.labelled(name, value)
		}
	}
}

// labelled writes "name: value", or only the value when there is no name.
func (r *renderer) labelled(name []glyph, value []glyph) {
	var entry []glyph
	if name = trimRight(name); len(name) > 0 {
		bold := &attributes{style: style{bold: true}}
		entry = append(entry, name...)
		entry[len(entry)-1].lineBreak = uniseg.LineDontBreak
		entry = append(entry,
			glyph{text: ":", width: 1, attrs: bold},
			glyph{text: " ", width: 1, lineBreak: uniseg.LineCanBreak, attrs: bold})
	}
	for _, line := range r.wrap(append(entry, value...), r.available()) {
		r.line(paint(line))
	}
}
