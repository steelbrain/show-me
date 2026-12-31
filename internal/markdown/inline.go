package markdown

import (
	"html"
	"path"
	"strconv"
	"strings"
	"unicode"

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

// part is either styled text or an image.
type part struct {
	text  strings.Builder
	runs  []run
	image func() error
}

// builder collects the inline content of one block.
type builder struct {
	r     *renderer
	style style
	link  link
	// plain collects only text, for image descriptions.
	plain bool
	// inTable describes images instead of showing them.
	inTable bool

	done    []*part
	current *part
	// fresh is true at the start of a line, and space after a space. Whitespace
	// there is dropped, as in HTML.
	fresh bool
	space bool

	openTags []openTag
}

// openTag is an HTML tag waiting for its end, with the state to restore then.
type openTag struct {
	name  string
	style style
	link  link
}

func (r *renderer) newBuilder() *builder {
	return &builder{r: r, current: &part{}, fresh: true}
}

func (b *builder) parts() []*part {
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
		b.styled(func() {
			b.startLink(b.r.decode(n.Destination))
			b.children(n, depth)
		})
	case *ast.AutoLink:
		b.styled(func() {
			destination := string(n.URL(source))
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(destination), "mailto:") {
				destination = "mailto:" + destination
			}
			b.startLink(destination)
			b.addText(string(n.Label(source)))
		})
	case *ast.Image:
		description := b.r.newBuilder()
		description.plain = true
		description.children(n, depth)
		b.image(b.r.decode(n.Destination), description.current.text.String(), 0)
	case *ast.RawHTML:
		var tag strings.Builder
		for i := range n.Segments.Len() {
			segment := n.Segments.At(i)
			tag.Write(segment.Value(source))
		}
		b.html(tag.String())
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

func (b *builder) startLink(destination string) {
	b.style.color = colorLink
	b.style.underline = true
	b.link = b.r.newLink(destination)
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
	return link{address: address, id: r.links}
}

func (b *builder) image(destination string, description string, width int) {
	if b.plain {
		b.addText(description)
		return
	}
	if b.r.opts.Image != nil && !b.inTable {
		if show := b.r.opts.Image(destination, width, b.r.available()); show != nil {
			b.done = append(b.done, b.current, &part{image: show})
			b.current = &part{}
			b.fresh = true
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
	b.styled(func() {
		if b.link == (link{}) {
			b.startLink(destination)
		}
		b.addText("[image: " + description + "]")
	})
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
			if hidden == "" {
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

	saved := openTag{name: token.Data, style: b.style, link: b.link}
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
	case isBlockTag(token.Data):
		b.startLine()
		if token.Data == "li" {
			b.write("• ")
			b.space = true
		}
	}
	// Browsers also ignore the slash in tags like <b/>.
	if b.style != saved.style || b.link != saved.link {
		b.openTags = append(b.openTags, saved)
	}
}

func (b *builder) endTag(name string) {
	for i := len(b.openTags) - 1; i >= 0; i-- {
		if b.openTags[i].name == name {
			b.style, b.link = b.openTags[i].style, b.openTags[i].link
			b.openTags = b.openTags[:i]
			break
		}
	}
	if isBlockTag(name) {
		b.startLine()
	}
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
