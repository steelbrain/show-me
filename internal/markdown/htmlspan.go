package markdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	xhtml "golang.org/x/net/html"
)

// htmlSpans tells how far the HTML elements reach that start in one block and end
// in a later one, because blank lines split HTML into blocks. Both have the index
// of the last block for each block, or 0.
type htmlSpans struct {
	tables []int
	links  []int
}

// findHTMLSpans matches start and end tags across sibling blocks. Elements that
// never end are left out, so that a missing tag does not affect the rest of the
// document.
func (r *renderer) findHTMLSpans(blocks []ast.Node) htmlSpans {
	needed := false
	for _, block := range blocks {
		if html, ok := block.(*ast.HTMLBlock); ok && !needed {
			source := strings.ToLower(r.htmlSource(html))
			needed = strings.Contains(source, "<table") || strings.Contains(source, "<a")
		}
	}
	if !needed {
		return htmlSpans{}
	}

	spans := htmlSpans{tables: make([]int, len(blocks)), links: make([]int, len(blocks))}
	var tables []int // blocks with an open table
	link := -1       // the block with an open link
	for i, block := range blocks {
		_ = ast.Walk(block, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			var source string
			switch n := n.(type) {
			case *ast.HTMLBlock:
				source = r.htmlSource(n)
			case *ast.RawHTML:
				source = r.rawHTML(n)
			}
			if !entering || source == "" {
				return ast.WalkContinue, nil
			}
			tokens := xhtml.NewTokenizer(strings.NewReader(source))
			for {
				kind := tokens.Next()
				if kind == xhtml.ErrorToken {
					return ast.WalkContinue, nil
				}
				if kind != xhtml.StartTagToken && kind != xhtml.EndTagToken {
					continue
				}
				name, _ := tokens.TagName()
				switch start := kind == xhtml.StartTagToken; string(name) {
				case "table":
					if start {
						tables = append(tables, i)
					} else if len(tables) > 0 {
						spans.tables[tables[len(tables)-1]] = i
						tables = tables[:len(tables)-1]
					}
				case "a":
					if start {
						link = i
					} else if link >= 0 {
						spans.links[link] = i
						link = -1
					}
				}
			}
		})
	}
	return spans
}

func (r *renderer) htmlSource(n *ast.HTMLBlock) string {
	var source strings.Builder
	for i := range n.Lines().Len() {
		segment := n.Lines().At(i)
		source.Write(segment.Value(r.source))
	}
	if n.HasClosure() {
		source.Write(n.ClosureLine.Value(r.source))
	}
	return source.String()
}

func (r *renderer) rawHTML(n *ast.RawHTML) string {
	var source strings.Builder
	for i := range n.Segments.Len() {
		segment := n.Segments.At(i)
		source.Write(segment.Value(r.source))
	}
	return source.String()
}

// block adds a Markdown block as lines of text, for Markdown in an HTML table.
func (b *builder) block(n ast.Node, depth int) {
	if depth > maxDepth {
		return
	}
	b.startLine()
	switch n := n.(type) {
	case *ast.HTMLBlock:
		b.html(b.r.htmlSource(n))
		return
	case *ast.Paragraph, *ast.TextBlock:
		b.children(n, 0)
	case *ast.Heading:
		b.styled(func() {
			b.style.bold = true
			b.style.color = colorHeading
			b.children(n, 0)
		})
	case *ast.CodeBlock, *ast.FencedCodeBlock:
		if b.cell != nil {
			b.split()
			b.current.preformatted = true
		}
		b.styled(func() {
			b.style.color = colorCode
			b.addVerbatim(strings.Join(b.r.codeLines(n), "\n"))
		})
		if b.cell != nil {
			b.split()
		}
	case *ast.Blockquote:
		if kind := b.r.alertOf(n); kind != nil {
			b.styled(func() {
				b.style = kind.style()
				b.write(kind.title)
			})
		}
		for child := n.FirstChild(); child != nil; child = child.NextSibling() {
			b.block(child, depth+1)
		}
	case *ast.List:
		b.lists = append(b.lists, htmlList{ordered: n.IsOrdered(), number: n.Start})
		for item := n.FirstChild(); item != nil; item = item.NextSibling() {
			b.endLine()
			b.write(b.listMarker())
			if box := taskCheckBox(item); box != nil {
				b.write(checkMark(box))
			}
			b.fresh = true
			for child := item.FirstChild(); child != nil; child = child.NextSibling() {
				b.block(child, depth+1)
			}
		}
		// An end tag inside the list can have closed it already.
		b.lists = b.lists[:max(len(b.lists)-1, 0)]
	case *extast.Table:
		for row := n.FirstChild(); row != nil; row = row.NextSibling() {
			b.endLine()
			for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
				if cell != row.FirstChild() {
					b.write(" │ ")
				}
				b.children(cell, 0)
			}
		}
	default:
		for child := n.FirstChild(); child != nil; child = child.NextSibling() {
			b.block(child, depth+1)
		}
	}
	b.endLine()
}
