package markdown

import (
	"slices"
	"strconv"
	"strings"

	extast "github.com/yuin/goldmark/extension/ast"
)

// maxHTMLColumns bounds the empty cells that a small document can ask for with
// column and row spans.
const maxHTMLColumns = 200

// htmlCell has several parts when it has images or code.
type htmlCell struct {
	parts []*part
	wide  bool // whether it spans several columns
}

// htmlTable collects the cells of an HTML table. A nil cell is empty.
type htmlTable struct {
	rows [][]*htmlCell
	// header is true while the first row has only header cells.
	header bool
	// spans has the number of further rows that a cell above covers, by column.
	spans      []int
	alignments []extast.Alignment

	// outside collects text that is not in a cell, such as a caption.
	outside *part
	// addresses are written below the table.
	addresses []tableAddress
	nested    int // open tables inside a cell, which are written as text

	// The state to restore for each cell and after the table.
	style    style
	link     link
	openTags int
	lists    []htmlList
}

// startTableTag handles a start tag that belongs to an HTML table, and reports
// whether it did.
func (b *builder) startTableTag(name string, attribute func(string) string) bool {
	t := b.table
	if t == nil {
		// A row can come without its table, because blank lines split HTML.
		if b.inTable || b.plain || name != "table" && name != "tr" {
			return false
		}
		b.startLine()
		b.split()
		b.table = &htmlTable{
			header: true, outside: b.current,
			style: b.style, link: b.link, openTags: len(b.openTags), lists: b.lists,
		}
		b.inTable = true
		if name == "tr" {
			b.startRow()
		}
		return true
	}
	if name == "table" {
		t.nested++
		return false
	}
	if t.nested > 0 {
		return false
	}
	switch name {
	case "tr":
		b.startRow()
	case "td", "th":
		b.startCell(name == "th", attribute)
	case "thead", "tbody", "tfoot", "colgroup", "col":
	default:
		return false
	}
	return true
}

// endTableTag is startTableTag for end tags.
func (b *builder) endTableTag(name string) bool {
	t := b.table
	if t == nil {
		return false
	}
	if t.nested > 0 {
		if name == "table" {
			t.nested--
		}
		return false
	}
	switch name {
	case "table":
		b.endTable()
	case "td", "th", "tr":
		b.leaveCell()
	case "thead", "tbody", "tfoot", "colgroup":
	default:
		return false
	}
	return true
}

// leaveCell closes what the current cell left open. Cells need no end tag.
func (b *builder) leaveCell() {
	t := b.table
	b.style, b.link = t.style, t.link
	b.openTags = b.openTags[:min(t.openTags, len(b.openTags))]
	b.verbatim = false
	b.lists = nil
	b.cell = nil
	b.current = t.outside
	b.fresh, b.space = true, false
}

func (b *builder) startRow() {
	b.leaveCell()
	b.table.fillSpans()
	b.table.rows = append(b.table.rows, nil)
}

func (b *builder) startCell(header bool, attribute func(string) string) {
	b.leaveCell()
	t := b.table
	if len(t.rows) == 0 {
		t.rows = append(t.rows, nil)
	}
	row := &t.rows[len(t.rows)-1]
	for len(*row) < len(t.spans) && t.spans[len(*row)] > 0 {
		t.spans[len(*row)]--
		*row = append(*row, nil)
	}

	if len(*row) >= maxHTMLColumns {
		return // Its text goes outside the table.
	}
	span := func(name string) int {
		n, _ := strconv.Atoi(attribute(name))
		return max(n, 1)
	}
	b.current = &part{}
	b.cell = &htmlCell{parts: []*part{b.current}, wide: span("colspan") > 1}
	for i := range min(span("colspan"), maxHTMLColumns-len(*row)) {
		column := len(*row)
		for len(t.spans) <= column {
			t.spans = append(t.spans, 0)
			t.alignments = append(t.alignments, extast.AlignNone)
		}
		t.spans[column] = span("rowspan") - 1
		switch strings.ToLower(attribute("align")) {
		case "center":
			t.alignments[column] = extast.AlignCenter
		case "right":
			t.alignments[column] = extast.AlignRight
		}
		if i == 0 {
			*row = append(*row, b.cell)
		} else {
			*row = append(*row, nil)
		}
	}
	if header {
		b.style.bold = true
	} else if len(t.rows) == 1 {
		t.header = false
	}
}

// fillSpans counts the columns that the last row leaves to cells above it.
func (t *htmlTable) fillSpans() {
	if len(t.rows) == 0 {
		return
	}
	for column := len(t.rows[len(t.rows)-1]); column < len(t.spans); column++ {
		t.spans[column] = max(t.spans[column]-1, 0)
	}
}

// endTable adds the open HTML table, if any, to the parts.
func (b *builder) endTable() {
	if b.table == nil {
		return
	}
	b.leaveCell()
	table := b.table
	b.table = nil
	table.addresses, b.r.addresses = b.r.addresses, nil
	b.lists = table.lists
	b.inTable = false
	b.split(&part{table: table})
}

func (r *renderer) htmlTable(t *htmlTable) {
	defer r.tableAddresses(t.addresses)
	columns := 0
	filled := 0 // rows up to the last one with content
	images := false
	for i, cells := range t.rows {
		columns = max(columns, len(cells))
		for _, cell := range cells {
			if cell == nil {
				continue
			}
			if !cell.empty() {
				filled = i + 1
			}
			images = images || cell.hasImage()
		}
	}
	// Without an end tag, blank lines move what follows them out of the table. Drop
	// the rows that this leaves empty at the end.
	t.rows = t.rows[:filled]
	if filled == 0 {
		return
	}
	// The terminal places images, so they cannot be part of a line of text.
	if images {
		r.htmlTableAsList(t)
		return
	}

	rows := make([]tableRow, len(t.rows))
	code := make([]int, columns)
	for i, cells := range t.rows {
		rows[i] = make(tableRow, len(cells))
		for column, cell := range cells {
			if cell == nil || cell.empty() {
				continue
			}
			for _, part := range cell.parts {
				glyphs := part.glyphs()
				if part.preformatted {
					width, _ := naturalWidth(glyphs)
					code[column] = max(code[column], width)
				}
				rows[i][column] = append(rows[i][column], glyphs...)
			}
		}
	}
	header := make(tableRow, columns)
	if t.header {
		copy(header, rows[0])
		rows = rows[1:]
	}
	if !r.drawTable(header, rows, t.alignments, code) {
		r.htmlTableAsList(t)
	}
}

// htmlTableAsList writes the cells below each other, after the name of their
// column if the table has a header.
func (r *renderer) htmlTableAsList(t *htmlTable) {
	rows := t.rows
	var header []*htmlCell
	if t.header && len(rows) > 1 {
		header = rows[0]
		rows = rows[1:]
	}
	for _, cell := range header {
		if cell != nil && cell.hasImage() {
			header, rows = nil, t.rows // A label cannot show it.
			break
		}
	}

	wrote := false
	for _, cells := range rows {
		if wrote {
			r.gap = len(r.prefixes)
		}
		before := r.lines
		for column, cell := range cells {
			if cell == nil || cell.empty() {
				continue
			}
			var name []glyph
			if column < len(header) && header[column] != nil && !cell.wide {
				for _, part := range header[column].parts {
					name = append(name, part.glyphs()...)
				}
			}
			parts := cell.parts
			first := parts[0]
			switch {
			case len(name) == 0:
			case first.empty() || first.preformatted:
				r.labelled(name, nil)
			default:
				r.labelled(name, first.glyphs())
				parts = parts[1:]
			}
			r.writeParts(parts)
		}
		wrote = wrote || r.lines > before
	}
}

// empty reports whether p has nothing to show.
func (p *part) empty() bool {
	return p.image == nil && p.table == nil && strings.TrimSpace(p.text.String()) == ""
}

func (c *htmlCell) empty() bool {
	return !slices.ContainsFunc(c.parts, func(p *part) bool { return !p.empty() })
}

func (c *htmlCell) hasImage() bool {
	return slices.ContainsFunc(c.parts, func(p *part) bool { return p.image != nil })
}
