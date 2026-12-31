package markdown

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// alert is a quote that GitHub shows with a title, such as "> [!NOTE]".
type alert struct {
	title string
	color int
}

var alerts = map[string]*alert{
	"note":      {"Note", 34},      // blue
	"tip":       {"Tip", 32},       // green
	"important": {"Important", 35}, // magenta
	"warning":   {"Warning", 33},   // yellow
	"caution":   {"Caution", 31},   // red
}

var alertMarker = regexp.MustCompile(`^\[!([A-Za-z]+)\]\s*$`)

const alertAttribute = "show-me-alert"

// alertOf returns the kind of alert that a quote is, or nil. The first call
// removes the marker from the text and remembers the kind.
func (r *renderer) alertOf(quote *ast.Blockquote) *alert {
	if kind, ok := quote.AttributeString(alertAttribute); ok {
		return kind.(*alert)
	}
	paragraph, ok := quote.FirstChild().(*ast.Paragraph)
	if !ok || paragraph.Lines().Len() == 0 {
		return nil
	}
	line := paragraph.Lines().At(0)
	match := alertMarker.FindSubmatch(line.Value(r.source))
	if match == nil {
		return nil
	}
	kind := alerts[strings.ToLower(string(match[1]))]
	if kind == nil {
		return nil
	}

	var marker []ast.Node
	for child := paragraph.FirstChild(); child != nil; child = child.NextSibling() {
		text, ok := child.(*ast.Text)
		if !ok && len(marker) == 0 {
			return nil // The marker is a link, because the document defines it.
		}
		if !ok || text.Segment.Start >= line.Stop {
			break
		}
		marker = append(marker, child)
	}
	for _, child := range marker {
		paragraph.RemoveChild(paragraph, child)
	}
	quote.SetAttributeString(alertAttribute, kind)
	return kind
}

func (a *alert) style() style {
	return style{bold: true, color: a.color}
}
