package markdown

import (
	"html"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	xhtml "golang.org/x/net/html"
)

// run is a stretch of text with the same attributes. It ends where the next run
// starts.
type run struct {
	start int
	attrs *attributes
}

// part is styled text, an image, or an HTML table.
type part struct {
	text strings.Builder
	runs []run
	// preformatted text is laid out like a code block.
	preformatted bool
	image        func() error
	table        *htmlTable
}

// builder collects the inline content of one block.
type builder struct {
	r     *renderer
	style style
	link  link
	// plain collects only text, for image descriptions.
	plain bool
	// inTable describes images instead of showing them, except in HTML cells.
	inTable bool

	done    []*part
	current *part
	// fresh is true at the start of a line, and space after a space. Whitespace
	// there is dropped, as in HTML.
	fresh bool
	space bool

	openTags []openTag
	// verbatim is true inside <pre>, where whitespace is kept.
	verbatim bool
	lists    []htmlList
	table    *htmlTable // the open one, if any
	cell     *htmlCell  // the open one in table, if any
	// script is '^' or '_' at the start of superscript or subscript text.
	script rune
}

// htmlList is an open HTML list. Number is that of the next item, for lists that
// are ordered.
type htmlList struct {
	ordered bool
	number  int
}

// openTag is an HTML tag waiting for its end, with the state to restore then.
type openTag struct {
	name  string
	style style
	link  link
	start position
}

// position is a place in the collected text.
type position struct {
	part   *part
	offset int
}

func (r *renderer) newBuilder() *builder {
	b := &builder{r: r, current: &part{}, fresh: true, lists: r.htmlLists}
	if r.htmlLink != (link{}) {
		b.openTags = []openTag{{name: "a"}}
		b.setLink(r.htmlLink)
	}
	return b
}

func (b *builder) parts() []*part {
	b.endTable() // A blank line ends an HTML block, even inside a table.
	return append(b.done, b.current)
}

func (b *builder) write(s string) {
	if s == "" {
		return
	}
	attrs := attributes{style: b.style, link: b.link}
	runs := b.current.runs
	if len(runs) == 0 || *runs[len(runs)-1].attrs != attrs {
		b.current.runs = append(runs, run{start: b.current.text.Len(), attrs: &attrs})
	}
	b.current.text.WriteString(s)
	b.fresh = false
	b.space = false
}

// addText adds text with runs of whitespace collapsed.
func (b *builder) addText(s string) {
	s = sanitize(s)
	if b.script != 0 {
		s = b.scriptText(s)
		b.script = 0
	}
	var out strings.Builder
	space := b.fresh || b.space
	for _, c := range s {
		if c == ' ' {
			if !space {
				out.WriteByte(' ')
			}
			space = true
			continue
		}
		out.WriteRune(c)
		space = false
	}
	if out.Len() > 0 {
		b.write(out.String())
		b.space = space
	}
}

func (b *builder) newline() {
	b.write("\n")
	b.fresh = true
}

// startLine moves to a new line unless already at the start of one.
func (b *builder) startLine() {
	if !b.fresh {
		b.newline()
	}
}

// endLine ends the current line unless it is empty. Unlike startLine, it also ends
// a line that has only a list marker.
func (b *builder) endLine() {
	if text := b.current.text.String(); text != "" && !strings.HasSuffix(text, "\n") {
		b.newline()
	}
}

// split puts what follows in a new part.
func (b *builder) split(parts ...*part) {
	previous := b.current
	b.current = &part{}
	if b.cell != nil {
		b.cell.parts = append(append(b.cell.parts, parts...), b.current)
	} else {
		b.done = append(append(b.done, previous), parts...)
	}
	b.fresh = true
}

// addVerbatim adds text with its whitespace.
func (b *builder) addVerbatim(s string) {
	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			b.newline()
		}
		b.write(sanitize(expandTabs(line)))
	}
}

func (b *builder) children(n ast.Node, depth int) {
	if depth > maxDepth {
		return
	}
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		b.inline(child, depth+1)
	}
}

func (b *builder) inline(n ast.Node, depth int) {
	source := b.r.source
	switch n := n.(type) {
	case *ast.Text:
		if n.IsRaw() {
			b.addText(string(n.Value(source)))
		} else {
			b.addText(b.r.decode(n.Value(source)))
		}
		switch {
		case n.HardLineBreak():
			b.newline()
		case n.SoftLineBreak():
			b.addText(" ")
		}
	case *ast.String:
		b.addText(string(n.Value))
	case *ast.CodeSpan:
		b.styled(func() {
			b.style.color = colorCode
			for child := n.FirstChild(); child != nil; child = child.NextSibling() {
				if text, ok := child.(*ast.Text); ok {
					b.write(sanitize(string(text.Value(source))))
				}
			}
		})
	case *ast.Emphasis:
		b.styled(func() {
			if n.Level >= 2 {
				b.style.bold = true
			} else {
				b.style.italic = true
			}
			b.children(n, depth)
		})
	case *extast.Strikethrough:
		b.styled(func() {
			b.style.strike = true
			b.children(n, depth)
		})
	case *ast.Link:
		b.linked(b.r.decode(n.Destination), func() {
			b.children(n, depth)
		})
	case *ast.AutoLink:
		destination := string(n.URL(source))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(destination), "mailto:") {
			destination = "mailto:" + destination
		}
		b.linked(destination, func() {
			b.addText(string(n.Label(source)))
		})
	case *ast.Image:
		description := b.r.newBuilder()
		description.plain = true
		description.children(n, depth)
		b.image(b.r.decode(n.Destination), description.current.text.String(), 0)
	case *ast.RawHTML:
		b.html(b.r.rawHTML(n))
	case *extast.FootnoteLink:
		b.styled(func() {
			b.style.color = colorLink
			b.write("[" + strconv.Itoa(n.Index) + "]")
		})
	case *extast.TaskCheckBox, *extast.FootnoteBacklink:
		// The list marker shows the check box. A back link has nowhere to go.
	default:
		b.children(n, depth)
	}
}

// styled runs f and then restores the style and link, closing any HTML tags that
// f left open.
func (b *builder) styled(f func()) {
	style, link, open := b.style, b.link, len(b.openTags)
	f()
	b.style, b.link = style, link
	b.openTags = b.openTags[:min(open, len(b.openTags))]
}

// linked runs f to add the text of a link.
func (b *builder) linked(destination string, f func()) {
	var added link
	start := b.position()
	b.styled(func() {
		b.startLink(destination)
		added = b.link
		f()
	})
	b.addAddress(added, start)
}

func (b *builder) position() position {
	return position{part: b.current, offset: b.current.text.Len()}
}

// addAddress adds the address of a link that has ended, unless the text since
// start already is the address. In a table it is kept for the end, because cells
// are too narrow for most addresses.
func (b *builder) addAddress(l link, start position) {
	if !b.r.opts.ShowAddresses || b.plain || l == (link{}) || strings.HasPrefix(strings.ToLower(l.destination), "data:") {
		return
	}
	short := func(address string) string {
		address = strings.TrimSpace(address)
		for _, scheme := range []string{"https://", "http://", "mailto:"} {
			address = strings.TrimPrefix(address, scheme)
		}
		return strings.TrimSuffix(address, "/")
	}
	text := b.current.text.String()
	if start.part == b.current {
		text = text[start.offset:]
	} // Otherwise an image started a new part, which has only its caption.
	if short(text) == short(l.destination) {
		if b.inTable {
			b.r.addresses = append(b.r.addresses, tableAddress{line: sanitize(l.destination), onlyIfCut: l.id})
		}
		return
	}
	if b.inTable {
		name := strings.Join(strings.Fields(text), " ")
		if name != "" {
			name += ": "
		}
		b.r.addresses = append(b.r.addresses, tableAddress{line: name + sanitize(l.destination)})
		return
	}
	b.styled(func() {
		b.style = style{dim: true}
		b.link = link{}
		b.addText(" (" + l.destination + ")")
	})
}

func (b *builder) startLink(destination string) {
	b.setLink(b.r.newLink(destination))
}

func (b *builder) setLink(l link) {
	b.style.color = colorLink
	b.style.underline = true
	b.link = l
}

// newLink numbers links so the terminal treats the pieces of a wrapped link as
// one.
func (r *renderer) newLink(destination string) link {
	if r.opts.Link == nil {
		return link{}
	}
	address := escapeAddress(r.opts.Link(destination))
	if address == "" {
		return link{}
	}
	r.links++
	return link{address: address, id: r.links, destination: destination}
}

func (b *builder) image(destination string, description string, width int) {
	if b.plain {
		b.addText(description)
		return
	}
	if b.r.opts.Image != nil && (!b.inTable || b.cell != nil) {
		if show := b.r.opts.Image(destination, width, b.r.available()); show != nil {
			preformatted := b.current.preformatted
			b.split(&part{image: show})
			b.current.preformatted = preformatted
			if b.link != (link{}) {
				// Terminals cannot link an image, so link a caption below it.
				if strings.TrimSpace(description) == "" {
					description = b.link.destination
				}
				b.addText(description)
				b.newline()
			}
			return
		}
	}
	if strings.TrimSpace(description) == "" {
		if strings.HasPrefix(destination, "data:") {
			description = "embedded"
		} else {
			description = path.Base(destination)
		}
	}
	add := func() { b.addText("[image: " + description + "]") }
	if b.link == (link{}) {
		b.linked(destination, add)
	} else {
		add()
	}
}

// html adds the text, links, and images in a piece of HTML, and drops the rest.
func (b *builder) html(source string) {
	tokens := xhtml.NewTokenizer(strings.NewReader(source))
	hidden := ""
	for {
		kind := tokens.Next()
		if kind == xhtml.ErrorToken {
			return
		}
		token := tokens.Token()
		switch kind {
		case xhtml.TextToken:
			switch {
			case hidden != "":
			case b.verbatim:
				b.addVerbatim(token.Data)
			default:
				b.addText(token.Data)
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			switch token.Data {
			case "script", "style", "title":
				hidden = token.Data
			}
			b.startTag(token)
		case xhtml.EndTagToken:
			if token.Data == hidden {
				hidden = ""
			}
			b.endTag(token.Data)
		}
	}
}

func (b *builder) startTag(token xhtml.Token) {
	attribute := func(name string) string {
		for _, a := range token.Attr {
			if a.Key == name {
				return a.Val
			}
		}
		return ""
	}

	if b.startTableTag(token.Data, attribute) {
		return
	}

	saved := openTag{name: token.Data, style: b.style, link: b.link, start: b.position()}
	switch token.Data {
	case "br":
		b.newline()
		return
	case "img":
		width, _ := strconv.Atoi(strings.TrimSuffix(attribute("width"), "px"))
		b.image(attribute("src"), attribute("alt"), max(width, 0))
		return
	case "a":
		if destination := attribute("href"); destination != "" {
			b.startLink(destination)
		}
	case "b", "strong", "summary", "th", "dt":
		b.style.bold = true
	case "h1", "h2", "h3", "h4", "h5", "h6":
		b.style.bold = true
		b.style.color = colorHeading
	case "i", "em", "cite", "var":
		b.style.italic = true
	case "s", "del", "strike":
		b.style.strike = true
	case "u", "ins":
		b.style.underline = true
	case "code", "kbd", "samp", "tt", "pre":
		b.style.color = colorCode
	}
	switch {
	case token.Data == "td" || token.Data == "th":
		if !b.fresh {
			b.write(" │ ")
			b.space = true
		}
	case token.Data == "li":
		b.endLine()
		b.write(b.listMarker())
		b.fresh = true // An inner paragraph starts on the same line.
	case isBlockTag(token.Data):
		b.startLine()
	}
	switch token.Data {
	case "sup":
		b.script = '^'
	case "sub":
		b.script = '_'
	case "ul", "ol":
		number, err := strconv.Atoi(attribute("start"))
		if err != nil {
			number = 1
		}
		b.lists = append(b.lists, htmlList{ordered: token.Data == "ol", number: number})
	case "pre":
		if (!b.inTable || b.cell != nil) && !b.plain {
			b.split()
			b.current.preformatted = true
		}
		b.verbatim = true
	}
	// Browsers also ignore the slash in tags like <b/>.
	if b.style != saved.style || b.link != saved.link {
		b.openTags = append(b.openTags, saved)
	}
}

// listMarker returns the marker for the next item of the innermost HTML list.
func (b *builder) listMarker() string {
	if len(b.lists) == 0 {
		return "• "
	}
	indent := strings.Repeat("  ", min(len(b.lists)-1, 10))
	list := &b.lists[len(b.lists)-1]
	if !list.ordered {
		return indent + "• "
	}
	list.number++
	return indent + strconv.Itoa(list.number-1) + ". "
}

func (b *builder) endTag(name string) {
	if b.endTableTag(name) {
		return
	}
	for i := len(b.openTags) - 1; i >= 0; i-- {
		if b.openTags[i].name == name {
			tag, ended := b.openTags[i], b.link
			b.style, b.link = tag.style, tag.link
			b.openTags = b.openTags[:i]
			if name == "a" {
				b.addAddress(ended, tag.start)
			}
			break
		}
	}
	if isBlockTag(name) {
		b.endLine()
	}
	switch name {
	case "sup", "sub":
		b.script = 0
	case "ul", "ol":
		b.lists = b.lists[:max(len(b.lists)-1, 0)]
	case "pre":
		if b.current.preformatted {
			b.split()
		}
		b.verbatim = false
	}
}

var (
	superscripts = strings.NewReplacer("0", "⁰", "1", "¹", "2", "²", "3", "³", "4", "⁴", "5", "⁵", "6", "⁶", "7", "⁷", "8", "⁸", "9", "⁹",
		"+", "⁺", "-", "⁻", "−", "⁻", "=", "⁼", "(", "⁽", ")", "⁾", "n", "ⁿ", "i", "ⁱ")
	subscripts = strings.NewReplacer("0", "₀", "1", "₁", "2", "₂", "3", "₃", "4", "₄", "5", "₅", "6", "₆", "7", "₇", "8", "₈", "9", "₉",
		"+", "₊", "-", "₋", "−", "₋", "=", "₌", "(", "₍", ")", "₎")
)

// scriptText marks superscript and subscript text that directly follows a word or
// number, because 2 to the power of 10 must not read as 210. Elsewhere the tags
// only make text small.
func (b *builder) scriptText(s string) string {
	previous, _ := utf8.DecodeLastRuneInString(b.current.text.String())
	first, _ := utf8.DecodeRuneInString(s)
	if b.fresh || !unicode.IsLetter(previous) && !unicode.IsDigit(previous) && previous != ')' {
		return s
	}
	replacer, characters := superscripts, "0123456789+-−=()ni"
	if b.script == '_' {
		replacer, characters = subscripts, "0123456789+-−=()"
	}
	switch {
	case strings.Trim(s, characters) == "":
		return replacer.Replace(s)
	case b.script == '^' && (s == "st" || s == "nd" || s == "rd" || s == "th"):
		return s // 1st reads well as it is.
	case unicode.IsLetter(first) || unicode.IsDigit(first) || first == '-' || first == '+':
		return string(b.script) + s
	}
	return s
}

func isBlockTag(name string) bool {
	switch name {
	case "address", "article", "aside", "blockquote", "center", "dd", "details", "div", "dl", "dt",
		"figcaption", "figure", "footer", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hr", "li",
		"main", "nav", "ol", "p", "pre", "section", "summary", "table", "tr", "ul":
		return true
	}
	return false
}

// decode resolves the backslash escapes and character references in raw text.
func (r *renderer) decode(raw []byte) string {
	if !strings.ContainsAny(string(raw), `\&`) {
		return string(raw)
	}
	// The HTML writer resolves both in one pass, which avoids resolving anything
	// twice. Undo the escaping that it adds.
	r.decoded.Reset()
	gmhtml.DefaultWriter.Write(r.decoder, raw)
	_ = r.decoder.Flush()
	return html.UnescapeString(r.decoded.String())
}

// sanitize replaces whitespace with plain spaces and control characters with a
// visible placeholder, so a document cannot send commands to the terminal.
func sanitize(s string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c == '\t' || c == '\n' || c == '\u2028' || c == '\u2029':
			return ' '
		case unicode.IsControl(c):
			return unicode.ReplacementChar
		default:
			return c // Invalid UTF-8 arrives here as the replacement character.
		}
	}, s)
}
