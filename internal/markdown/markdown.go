// Package markdown renders Markdown as styled terminal text.
package markdown

import (
	"bufio"
	"bytes"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

const (
	// maxWidth bounds the padding and rules drawn for a very large width.
	maxWidth = 1000
	// maxDepth bounds recursion into nested blocks and nested inline styles.
	maxDepth = 1000

	codeIndent = "    "
	tabWidth   = 4
)

// Options controls how a document is rendered.
type Options struct {
	// Width is the number of terminal columns to wrap text to.
	Width int
	// Link returns the absolute address a link opens, or "" when the link has no
	// target outside the document. Nil leaves links without a target.
	Link func(destination string) string
	// ShowAddresses writes the address of a link after its text, for terminals
	// where links cannot be clicked.
	ShowAddresses bool
	// Image prepares an image to be shown at most columns wide, and returns a
	// function that writes it at the cursor. It returns nil when the image cannot
	// be shown, and its description is rendered instead. Width is the requested
	// width in pixels, or 0. Nil shows descriptions only.
	Image func(destination string, width int, columns int) func() error
}

// Document is a parsed Markdown document.
type Document struct {
	source []byte
	// frontMatter is the metadata block that precedes the Markdown.
	frontMatter []byte
	root        ast.Node
}

// Parse parses GitHub Flavored Markdown with footnotes. Any input is valid.
func Parse(source []byte) *Document {
	source = bytes.TrimPrefix(source, []byte("\ufeff"))
	source = bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n"))
	source = bytes.ReplaceAll(source, []byte("\r"), []byte("\n"))

	doc := &Document{}
	doc.frontMatter, doc.source = splitFrontMatter(source)
	parser := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote)).Parser()
	doc.root = parser.Parse(text.NewReader(doc.source))
	return doc
}

var frontMatterStart = regexp.MustCompile(`^---[ \t]*\n[A-Za-z_][\w-]*:(?:[ \t\n]|$)`)

// splitFrontMatter separates leading YAML metadata from the Markdown after it.
// A document can also start with a thematic break, so the first line inside must
// look like a YAML key.
func splitFrontMatter(source []byte) (frontMatter []byte, rest []byte) {
	if !frontMatterStart.Match(source) {
		return nil, source
	}
	start := bytes.IndexByte(source, '\n') + 1
	for offset := start; offset < len(source); {
		line, _, _ := bytes.Cut(source[offset:], []byte("\n"))
		next := min(offset+len(line)+1, len(source))
		if string(bytes.TrimRight(line, " \t")) == "---" {
			return source[start:offset], source[next:]
		}
		offset = next
	}
	return nil, source
}

// Render writes the document to w, one Write call per line. Styles and links are
// closed at the end of each line, so stopping between writes is always clean. The
// last line does not end with a newline.
func (d *Document) Render(w io.Writer, opts Options) error {
	r := &renderer{
		w:      w,
		source: d.source,
		opts:   opts,
		width:  min(max(opts.Width, 1), maxWidth),
		gap:    -1,
	}
	r.decoder = bufio.NewWriter(&r.decoded)
	if len(d.frontMatter) > 0 {
		r.code(strings.Split(strings.TrimRight(string(d.frontMatter), "\n"), "\n"))
		r.gap = 0
	}
	r.children(d.root, false, 0)
	return r.err
}

// prefix is written before the lines of a container, such as a quote bar.
type prefix struct {
	first string // on the first line, then replaced by rest
	rest  string
	width int
}

type renderer struct {
	w      io.Writer
	source []byte
	opts   Options
	width  int
	err    error

	lines    int // written so far
	prefixes []prefix
	indent   int // total width of prefixes
	// gap is the number of prefixes on a blank line due before the next line, or
	// -1 when none is due. Waiting avoids blank lines around empty blocks.
	gap   int
	links int // used to number links
	// addresses are those of the links in the current table, with their text.
	addresses []tableAddress
	// cutLinks are the links, by number, whose text continues on another line.
	cutLinks map[int]bool
	// htmlLists are the HTML lists left open by earlier blocks of the same
	// container. Blank lines split a list into several blocks.
	htmlLists []htmlList
	// htmlLink is an HTML link that started in an earlier block, and lastLink the
	// one that the last block left open.
	htmlLink link
	lastLink link

	decoder *bufio.Writer
	decoded bytes.Buffer
}

// available returns the columns left for content.
func (r *renderer) available() int {
	return max(r.width-r.indent, 1)
}

func (r *renderer) write(s string) {
	if r.err == nil {
		_, r.err = io.WriteString(r.w, s)
	}
}

// line writes one line of already styled content.
func (r *renderer) line(content string) {
	var out strings.Builder
	if r.lines > 0 {
		out.WriteByte('\n')
	}
	if r.gap >= 0 {
		var blank strings.Builder
		for _, p := range r.prefixes[:r.gap] {
			blank.WriteString(p.rest)
		}
		out.WriteString(strings.TrimRight(blank.String(), " "))
		out.WriteByte('\n')
		r.gap = -1
	}
	for i := range r.prefixes {
		p := &r.prefixes[i]
		out.WriteString(p.first)
		p.first = p.rest
	}
	out.WriteString(content)
	r.lines++
	r.write(out.String())
}

// nested calls render to write the content of a container behind a prefix.
// Containers nested past half of the width get no prefix, which leaves room for
// their content.
func (r *renderer) nested(p prefix, render func()) {
	if r.indent+p.width > r.width/2 {
		p = prefix{}
	}
	r.prefixes = append(r.prefixes, p)
	r.indent += p.width
	lists := r.htmlLists
	render()
	// The container can end lists from outside, but not leave its own open.
	r.htmlLists = lists[:min(len(lists), len(r.htmlLists))]
	r.prefixes = r.prefixes[:len(r.prefixes)-1]
	r.indent -= p.width
}

// children renders the child blocks of n with a blank line between them, or
// without one when tight.
func (r *renderer) children(n ast.Node, tight bool, depth int) {
	blocks := make([]ast.Node, 0, n.ChildCount())
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		blocks = append(blocks, child)
	}
	spans := r.findHTMLSpans(blocks)

	wrote := false
	outerLink, linkEnd := r.htmlLink, 0
	for i := 0; i < len(blocks) && r.err == nil; i++ {
		if wrote && !tight {
			r.gap = len(r.prefixes)
		}
		before := r.lines
		first := i
		if spans.tables != nil && spans.tables[i] > i {
			b := r.newBuilder()
			for end := i; i <= end; i++ {
				end = max(end, spans.tables[i])
				b.block(blocks[i], depth+1)
			}
			i--
			r.flow(b)
		} else {
			r.block(blocks[i], depth+1)
		}
		if r.lines > before {
			wrote = true
		}

		if linkEnd > 0 && i >= linkEnd {
			r.htmlLink, linkEnd = outerLink, 0
		}
		if spans.links != nil {
			for ; first <= i; first++ {
				if spans.links[first] > i {
					r.htmlLink, linkEnd = r.lastLink, spans.links[first]
				}
			}
		}
	}
	r.htmlLink = outerLink
}

func (r *renderer) block(n ast.Node, depth int) {
	if depth > maxDepth {
		return
	}
	switch n := n.(type) {
	case *ast.Heading:
		r.heading(n)
	case *ast.Paragraph, *ast.TextBlock:
		b := r.newBuilder()
		b.children(n, 0)
		r.flow(b)
	case *ast.ThematicBreak:
		r.line(dim(strings.Repeat("─", r.available())))
	case *ast.CodeBlock:
		r.code(r.codeLines(n))
	case *ast.FencedCodeBlock:
		r.code(r.codeLines(n))
	case *ast.Blockquote:
		bar := dim("│") + " "
		kind := r.alertOf(n)
		if kind != nil {
			bar = (&attributes{style: style{color: kind.color}}).wrap("│") + " "
		}
		r.nested(prefix{first: bar, rest: bar, width: 2}, func() {
			if kind != nil {
				r.line((&attributes{style: kind.style()}).wrap(kind.title))
			}
			r.children(n, false, depth)
		})
	case *ast.List:
		r.list(n, depth)
	case *ast.HTMLBlock:
		b := r.newBuilder()
		b.html(r.htmlSource(n))
		r.flow(b)
	case *extast.Table:
		r.table(n)
	case *extast.FootnoteList:
		r.footnotes(n, depth)
	default:
		r.children(n, false, depth)
	}
}

func (r *renderer) heading(n *ast.Heading) {
	b := r.newBuilder()
	b.style.bold = true
	if n.Level <= 3 {
		b.style.color = colorHeading
	}
	b.children(n, 0)
	width := r.flow(b)
	if width == 0 {
		return
	}
	switch n.Level {
	case 1:
		r.line(dim(strings.Repeat("━", width)))
	case 2:
		r.line(dim(strings.Repeat("─", width)))
	}
}

// flow writes wrapped text and the images and HTML tables between it. It returns the width of
// the widest text line.
func (r *renderer) flow(b *builder) int {
	parts := b.parts()
	r.htmlLists, r.lastLink = b.lists, b.link
	return r.writeParts(parts)
}

func (r *renderer) writeParts(parts []*part) int {
	widest := 0
	for _, part := range parts {
		if part.image != nil {
			r.line("")
			if r.err == nil {
				r.err = part.image()
			}
			continue
		}
		if part.table != nil {
			r.htmlTable(part.table)
			continue
		}
		width, indent := r.available(), ""
		if part.preformatted {
			width, indent = math.MaxInt, codeIndent
		}
		for _, line := range r.wrap(part.glyphs(), width) {
			widest = max(widest, lineWidth(line))
			if len(line) == 0 {
				r.line("")
				continue
			}
			r.line(indent + paint(line))
		}
	}
	return widest
}

func (r *renderer) codeLines(n ast.Node) []string {
	lines := make([]string, n.Lines().Len())
	for i := range lines {
		segment := n.Lines().At(i)
		lines[i] = strings.TrimSuffix(string(segment.Value(r.source)), "\n")
	}
	return lines
}

// code writes lines without wrapping them, so that long commands can be copied
// from the terminal in one piece.
func (r *renderer) code(lines []string) {
	for _, line := range lines {
		line = sanitize(expandTabs(line))
		if line == "" {
			r.line("")
			continue
		}
		r.line(codeIndent + (&attributes{style: style{color: colorCode}}).wrap(line))
	}
}

func (r *renderer) list(n *ast.List, depth int) {
	last := n.Start + n.ChildCount() - 1
	numberWidth := len(strconv.Itoa(last))
	number := n.Start
	r.items(n, n.IsTight, func(item ast.Node) {
		marker := "• "
		if n.IsOrdered() {
			digits := strconv.Itoa(number)
			marker = strings.Repeat(" ", max(numberWidth-len(digits), 0)) + digits + string(rune(n.Marker)) + " "
			number++
		}
		if box := taskCheckBox(item); box != nil {
			check := checkMark(box)
			if n.IsOrdered() {
				marker += check
			} else {
				marker = check
			}
		}
		r.item(item, marker, n.IsTight, depth)
	})
}

func (r *renderer) footnotes(n *extast.FootnoteList, depth int) {
	r.line(dim(strings.Repeat("─", min(r.available(), 20))))
	r.items(n, true, func(item ast.Node) {
		marker := "• "
		if note, ok := item.(*extast.Footnote); ok {
			marker = "[" + strconv.Itoa(note.Index) + "] "
		}
		r.item(item, marker, false, depth)
	})
}

// items calls render for each child of n, separated like the blocks in children.
func (r *renderer) items(n ast.Node, tight bool, render func(item ast.Node)) {
	for item := n.FirstChild(); item != nil && r.err == nil; item = item.NextSibling() {
		if item != n.FirstChild() && !tight {
			r.gap = len(r.prefixes)
		}
		render(item)
	}
}

func (r *renderer) item(n ast.Node, marker string, tight bool, depth int) {
	width := len([]rune(marker))
	before := r.lines
	r.nested(prefix{first: marker, rest: strings.Repeat(" ", width), width: width}, func() {
		r.children(n, tight, depth+1)
	})
	if r.lines == before {
		r.line(marker) // An empty item still has its marker.
	}
}

func checkMark(box *extast.TaskCheckBox) string {
	if box.IsChecked {
		return "☑ "
	}
	return "☐ "
}

// taskCheckBox returns the check box that starts a task list item, if any.
func taskCheckBox(item ast.Node) *extast.TaskCheckBox {
	if item.FirstChild() == nil {
		return nil
	}
	box, _ := item.FirstChild().FirstChild().(*extast.TaskCheckBox)
	return box
}
