package markdown

import (
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
)

var escapeSequence = regexp.MustCompile("\x1b\\[[0-9;]*m|\x1b\\]8;[^\x1b]*\x1b\\\\")

func render(t *testing.T, source string, opts Options) string {
	t.Helper()
	var out strings.Builder
	if err := Parse([]byte(source)).Render(&out, opts); err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	return out.String()
}

func TestRenderLayout(t *testing.T) {
	tests := []struct {
		name   string
		width  int
		source string
		want   string
	}{
		{name: "empty", source: ""},
		{name: "only a comment", source: "<!-- hidden -->\n"},
		{name: "headings", source: "# One\nSub\n---\n### Three", want: "One\n━━━\n\nSub\n───\n\nThree"},
		{name: "wrapping", width: 10, source: "aaa bbb ccc ddd", want: "aaa bbb\nccc ddd"},
		{name: "soft and hard breaks", source: "a\nb  \nc\\\nd", want: "a b\nc\nd"},
		{name: "long word", width: 4, source: "abcdefghij k", want: "abcd\nefgh\nij k"},
		{name: "word with mixed styles", width: 8, source: "one two**three**", want: "one\ntwothree"},
		{name: "flags stay whole", width: 12, source: "use the `--no-fit` flag", want: "use the\n--no-fit\nflag"},
		{name: "wide characters", width: 6, source: "日本語テキスト", want: "日本語\nテキス\nト"},
		{name: "wide characters at an odd width", width: 5, source: "a日本語", want: "a日本\n語"},
		{name: "windows newlines", source: "a\r\n\r\nb\r\n", want: "a\n\nb"},
		{name: "byte order mark", source: "\ufeff# A", want: "A\n━"},
		{name: "escapes and entities", source: `\*a\* &amp;lt; &copy;`, want: "*a* &lt; ©"},
		{name: "collapsed whitespace", source: "a   b\t`c  d`", want: "a b c  d"},
		{name: "rule", width: 5, source: "a\n\n***\n\nb", want: "a\n\n─────\n\nb"},
		{name: "code is not wrapped", width: 6, source: "```sh\nlong command line\n\n\tx\n```", want: "    long command line\n\n        x"},
		{name: "tight list", source: "- a\n- b\n  - c\n    d", want: "• a\n• b\n  • c d"},
		{name: "loose list", source: "- a\n\n  b\n\n- c", want: "• a\n\n  b\n\n• c"},
		{name: "ordered list", source: "9. a\n1. b", want: " 9. a\n10. b"},
		{name: "wrapped list item", width: 8, source: "1. aa bb cc", want: "1. aa bb\n   cc"},
		{name: "empty item", source: "- a\n-\n- c", want: "• a\n• \n• c"},
		{name: "task list", source: "- [x] a\n- [ ] b", want: "☑ a\n☐ b"},
		{name: "quote", source: "> a\n>\n> > b\n\nc", want: "│ a\n│\n│ │ b\n\nc"},
		{name: "alert", source: "> [!NOTE]\n> a *b*\n>\n> c", want: "│ Note\n│ a b\n│\n│ c"},
		{name: "alert in lower case with a separate paragraph", source: "> [!warning]  \n>\n> a", want: "│ Warning\n│ a"},
		{name: "alert in an html table", source: "<table><tr><td>\n\n> [!TIP]\n> a\n\n</td></tr></table>", want: "┌─────┐\n│ Tip │\n│ a   │\n└─────┘"},
		{name: "not an alert", source: "> [!NOTE] a\n\n> [!OTHER]\n> a\n\n[!NOTE]", want: "│ [!NOTE] a\n\n│ [!OTHER] a\n\n[!NOTE]"},
		{name: "alert marker that is a link", source: "> [!NOTE]\n> a\n\n[!NOTE]: u", want: "│ !NOTE a"},
		{name: "footnote", source: "a[^x]\n\n[^x]: Note.", want: "a[1]\n\n────────────────────\n[1] Note."},
		{name: "front matter", source: "---\ntitle: A\n---\n# B", want: "    title: A\n\nB\n━"},
		{name: "rule is not front matter", source: "---\nSome text\n\n---", want: strings.Repeat("─", 80) + "\n\nSome text\n\n" + strings.Repeat("─", 80)},
		{
			name:   "table",
			source: "| A | B | C |\n|:--|:-:|--:|\n| 日本 | x\\|y | 1 |\n| b | long | 100 |",
			want: "┌──────┬──────┬─────┐\n│ A    │  B   │   C │\n├──────┼──────┼─────┤\n" +
				"│ 日本 │ x|y  │   1 │\n│ b    │ long │ 100 │\n└──────┴──────┴─────┘",
		},
		{
			name: "table with wrapped cells", width: 20,
			source: "| A | B |\n|---|---|\n| x | aaaa bbbb cccc |\n| y | z<br>w |",
			want: "┌───┬──────────────┐\n│ A │ B            │\n├───┼──────────────┤\n│ x │ aaaa bbbb    │\n│   │ cccc         │\n" +
				"├───┼──────────────┤\n│ y │ z            │\n│   │ w            │\n└───┴──────────────┘",
		},
		{name: "table too narrow for its columns", width: 12, source: "|A|B|C|\n|-|-|-|\n|1111|2222|3333|\n|4|5|6|", want: "A: 1111\nB: 2222\nC: 3333\n\nA: 4\nB: 5\nC: 6"},
		{name: "html", source: "<div align=center>\n<h1>Title</h1>\n<p>a<br>b &amp; c</p>\n<ul><li>x</li><li>y</li></ul>\n<script>evil()</script>\n</div>", want: "Title\na\nb & c\n• x\n• y"},
		{name: "html preformatted text", width: 12, source: "<pre>\none <b>two</b> three four\n\tx &lt;\n\n  y\n</pre>", want: "    one two three four\n        x <\n\n      y"},
		{name: "text around preformatted text", source: "<div>a  b<pre>c  d</pre>e  f</div>", want: "a b\n    c  d\ne f"},
		{name: "html ordered list", source: "<ol start=3><li>a<ul><li>b</li></ul></li><li><p>c</p></li></ol>\nd", want: "3. a\n  • b\n4. c\nd"},
		{name: "html list without content", source: "<ul><li></li><li>a</ul>", want: "•\n• a"},
		{
			name:   "html table",
			source: "<table>\n<caption>Cap</caption>\n<thead><tr><th>A</th><th align=right>B</th><th>C</th></tr></thead>\n<tr><td>x</td><td></td><td>y</td></tr>\n<tr><td></td><td>10</td><td>a<br><i>b</i></td></tr>\n</table>\nend",
			want: "Cap\n┌───┬────┬───┐\n│ A │  B │ C │\n├───┼────┼───┤\n│ x │    │ y │\n├───┼────┼───┤\n" +
				"│   │ 10 │ a │\n│   │    │ b │\n└───┴────┴───┘\nend",
		},
		{
			name:   "html table with spans",
			source: "<table><tr><td rowspan=2>a<td colspan=2>b<tr><td>c<td>d<tr><td>e</table>",
			want:   "┌───┬───┬───┐\n│ a │ b │   │\n│   │ c │ d │\n│ e │   │   │\n└───┴───┴───┘",
		},
		{name: "html table around Markdown", source: "<table><tr><td>\n\n**a**\n\n</td></tr></table>", want: "┌───┐\n│ a │\n└───┘"},
		{name: "html table without an end and with blank lines", source: "<table>\n<tr><th>A</th></tr>\n<tr><td>\n\nx\n\n</td></tr>\n<tr><td>Or</td></tr>\n<tr><td>\n\ny\n\n</td></tr>", want: "┌───┐\n│ A │\n└───┘\n\nx\n\n┌────┐\n│ Or │\n└────┘\n\ny"},
		{
			name: "html table with Markdown blocks", width: 40,
			source: "before\n\n<table>\n<tr><th>npm</th><th>B</th></tr>\n\n<tr><td>\n\n```sh\nnpm  i\n\n  x\n```\n\n</td><td>\n\n1. one\n   - [x] two\n2. **three**\n\ntext</td></tr>\n\n</table>\n\nafter",
			want:   "before\n\n┌────────┬───────────┐\n│ npm    │ B         │\n├────────┼───────────┤\n│ npm  i │ 1. one    │\n│        │   • ☑ two │\n│   x    │ 2. three  │\n│        │ text      │\n└────────┴───────────┘\n\nafter",
		},
		{name: "html list with a blank line in a table", source: "<table><tr><td><ol><li>a\n\nb\n\n</li><li>c</li></ol></td></tr></table>", want: "┌──────┐\n│ 1. a │\n│ b    │\n│ 2. c │\n└──────┘"},
		{
			name: "html table with code that does not fit", width: 24,
			source: "<table>\n<tr><th>npm</th><th>yarn</th><th>note</th></tr>\n<tr><td>\n\n```\nnpm install package\n```\n\n</td><td><pre>yarn add package</pre></td><td>none</td></tr>\n<tr><td colspan=2>Or</td><td></td></tr>\n</table>",
			want:   "npm:\n    npm install package\nyarn:\n    yarn add package\nnote: none\n\nOr",
		},
		{name: "html table with one column of long code", width: 12, source: "<table><tr><th>A</th></tr><tr><td><pre>long command line</pre></td></tr></table>", want: "A:\n    long command line"},
		{
			name: "html table that wraps text before code", width: 30,
			source: "<table><tr><td><pre>npm install x</pre></td><td>some longer words</td></tr></table>",
			want:   "┌───────────────┬────────────┐\n│ npm install x │ some       │\n│               │ longer     │\n│               │ words      │\n└───────────────┴────────────┘",
		},
		{name: "html table ended in a paragraph", source: "<table><tr><td>\n\na</td></tr></table>\n\nb", want: "┌───┐\n│ a │\n└───┘\n\nb"},
		{name: "adjacent html tables", source: "<table><tr><td>\n\na\n\n</td></tr></table><table><tr><td>\n\nb\n\n</td></tr></table>\n\nc", want: "┌───┐\n│ a │\n└───┘\n┌───┐\n│ b │\n└───┘\n\nc"},
		{name: "html list ended in a paragraph", source: "<ol>\n<li>\n\na</li></ol>\n\n<ul><li>b</li></ul>", want: "1.\n\na\n\n• b"},
		{name: "html list ended in a list item", source: "<ul>\n\n- a\n  </ul>\n\n<ul><li>b</li></ul>", want: "• a\n\n• b"},
		{name: "scripts", source: "2<sup>10</sup> 10<sup>-6</sup> H<sub>2</sub>O x<sub>max</sub> e<sup>kT</sup> 1<sup>st</sup> a<sup>[1]</sup> <sub>small print</sub>", want: "2¹⁰ 10⁻⁶ H₂O x_max e^kT 1st a[1] small print"},
		{name: "html list with a blank line", source: "<ol>\n<li>a\n\nb\n\n</li>\n<li>c</li>\n</ol>\n\n<ul><li>d</li></ul>", want: "1. a\n\nb\n\n2. c\n\n• d"},
		{name: "html list with a table", source: "<ol><li>a<table><tr><td>1</td></tr></table></li><li>b</li></ol>", want: "1. a\n┌───┐\n│ 1 │\n└───┘\n2. b"},
		{name: "html list left open in a quote", source: "> <ol><li>a\n\n<ul><li>b</li></ul>", want: "│ 1. a\n\n• b"},
		{name: "nested html table", source: "<table><tr><td>a<table><tr><td>b</td><td>c</td></tr></table></td><td>d</td></tr></table>", want: "┌───────┬───┐\n│ a     │ d │\n│ b │ c │   │\n└───────┴───┘"},
		{name: "inline html", source: "press <kbd>Ctrl</kbd>+<b>C</b><br/>now", want: "press Ctrl+C\nnow"},
		{name: "image description", source: "![Build](https://x.org/b.svg) ![](a/b.png)", want: "[image: Build] [image: b.png]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.width == 0 {
				tt.width = 80
			}
			got := escapeSequence.ReplaceAllString(render(t, tt.source, Options{Width: tt.width}), "")
			if got != tt.want {
				t.Fatalf("unexpected output:\nwant %q\n got %q", tt.want, got)
			}
		})
	}
}

func TestRenderStyles(t *testing.T) {
	tests := []struct {
		source string
		want   string
	}{
		{source: "**b** *i* ~~s~~ `c`", want: "\x1b[1mb\x1b[0m \x1b[3mi\x1b[0m \x1b[9ms\x1b[0m \x1b[36mc\x1b[0m"},
		{source: "***x***", want: "\x1b[1;3mx\x1b[0m"},
		{source: "a *<b>b* c", want: "a \x1b[1;3mb\x1b[0m c"},
	}
	for _, tt := range tests {
		if got := render(t, tt.source, Options{Width: 80}); got != tt.want {
			t.Errorf("%q:\nwant %q\n got %q", tt.source, tt.want, got)
		}
	}
}

func TestRenderLinks(t *testing.T) {
	link := func(destination string) string {
		if strings.HasPrefix(destination, "#") {
			return ""
		}
		return destination
	}
	tests := []struct {
		name   string
		width  int
		source string
		want   string
	}{
		{name: "link", source: "[a](https://x.org/?a=1&amp;b=2)", want: "\x1b]8;id=1;https://x.org/?a=1&b=2\x1b\\\x1b[4;34ma\x1b[0m\x1b]8;;\x1b\\"},
		{name: "wrapped", width: 3, source: "[aa bb](u)", want: "\x1b]8;id=1;u\x1b\\\x1b[4;34maa\x1b[0m\x1b]8;;\x1b\\\n\x1b]8;id=1;u\x1b\\\x1b[4;34mbb\x1b[0m\x1b]8;;\x1b\\"},
		{name: "reference", source: "[a]\n\n[a]: u", want: "\x1b]8;id=1;u\x1b\\\x1b[4;34ma\x1b[0m\x1b]8;;\x1b\\"},
		{name: "email", source: "<a@b.c>", want: "\x1b]8;id=1;mailto:a@b.c\x1b\\\x1b[4;34ma@b.c\x1b[0m\x1b]8;;\x1b\\"},
		{name: "bare", source: "www.x.org", want: "\x1b]8;id=1;http://www.x.org\x1b\\\x1b[4;34mwww.x.org\x1b[0m\x1b]8;;\x1b\\"},
		{name: "html", source: `<a href="u">a</a>`, want: "\x1b]8;id=1;u\x1b\\\x1b[4;34ma\x1b[0m\x1b]8;;\x1b\\"},
		{name: "anchor", source: "[a](#b)", want: "\x1b[4;34ma\x1b[0m"},
		{name: "image in link", source: "[![b](i)](u)", want: "\x1b]8;id=1;u\x1b\\\x1b[4;34m[image: b]\x1b[0m\x1b]8;;\x1b\\"},
		{name: "too long", source: "[a](" + strings.Repeat("u", maxAddress+1) + ")", want: "\x1b[4;34ma\x1b[0m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.width == 0 {
				tt.width = 80
			}
			if got := render(t, tt.source, Options{Width: tt.width, Link: link}); got != tt.want {
				t.Fatalf("unexpected output:\nwant %q\n got %q", tt.want, got)
			}
		})
	}
}

func TestRenderReplacesControlCharacters(t *testing.T) {
	const command = "\x1b]0;x\a\u009b2J\x00"
	sources := []string{
		command,
		"&#27;]0;x&#7; &#x9b;2J",
		"`" + command + "`",
		"```\n" + command + "\n```",
		"    " + command,
		"---\na: " + command + "\n---\n",
		"[a](<u" + command + "> \"" + command + "\")",
		"[a](u&#27;&#7;)",
		"<https://x.org/" + command + ">",
		"![" + command + "](u" + command + ")",
		"|" + command + "|\n|-|\n|" + command + "|",
		"<p title='" + command + "'>" + command + "&#27;[2J<a href='&#27;" + command + "'>x</a><img src='" + command + "'></p>",
		"<pre>" + command + "&#27;[2J</pre><table><tr><td align='" + command + "'>" + command + "</table>",
		"a[^" + command + "]\n\n[^" + command + "]: b",
	}
	for _, source := range sources {
		output := render(t, source, Options{Width: 80, Link: func(destination string) string { return destination }})
		rest := escapeSequence.ReplaceAllString(output, "")
		if strings.ContainsAny(rest, "\x1b\a\x00\u009b") {
			t.Errorf("%q: control characters in output %q", source, output)
		}
		for _, sequence := range escapeSequence.FindAllString(output, -1) {
			if strings.ContainsAny(sequence, "\a\x00\u009b") {
				t.Errorf("%q: control characters in link %q", source, sequence)
			}
		}
	}
}

func TestRenderImages(t *testing.T) {
	type call struct {
		destination    string
		width, columns int
	}
	var calls []call
	var out strings.Builder
	opts := Options{Width: 40, Image: func(destination string, width int, columns int) func() error {
		calls = append(calls, call{destination, width, columns})
		if destination == "missing.png" {
			return nil
		}
		return func() error {
			out.WriteString("<" + destination + ">")
			return nil
		}
	}}
	source := "> a ![x](one%20.png) b ![gone](missing.png)\n\n<img src=\"two.png\" width=\"50\">\n\n|![t](three.png)|\n|-|\n"

	if err := Parse([]byte(source)).Render(&out, opts); err != nil {
		t.Fatalf("Render returned error: %v", err)
	}

	got := escapeSequence.ReplaceAllString(out.String(), "")
	want := "│ a\n│ <one%20.png>\n│ b [image: gone]\n\n<two.png>\n\n┌────────────┐\n│ [image: t] │\n└────────────┘"
	if got != want {
		t.Fatalf("unexpected output:\nwant %q\n got %q", want, got)
	}
	wantCalls := []call{{"one%20.png", 0, 38}, {"missing.png", 0, 38}, {"two.png", 50, 40}}
	if len(calls) != len(wantCalls) {
		t.Fatalf("calls = %v, want %v", calls, wantCalls)
	}
	for i := range calls {
		if calls[i] != wantCalls[i] {
			t.Fatalf("calls = %v, want %v", calls, wantCalls)
		}
	}
}

func TestRenderLinksImageCaption(t *testing.T) {
	var out strings.Builder
	opts := Options{
		Width: 40,
		Link:  func(destination string) string { return destination },
		Image: func(string, int, int) func() error {
			return func() error { out.WriteString("<image>"); return nil }
		},
	}
	if err := Parse([]byte("[![logo](a.png)](u) [![](a.png)](v) ![x](a.png)")).Render(&out, opts); err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	want := "<image>\n\x1b]8;id=1;u\x1b\\\x1b[4;34mlogo\x1b[0m\x1b]8;;\x1b\\\n<image>\n\x1b]8;id=2;v\x1b\\\x1b[4;34mv\x1b[0m\x1b]8;;\x1b\\\n<image>"
	if out.String() != want {
		t.Fatalf("unexpected output:\nwant %q\n got %q", want, out.String())
	}
}

func TestRenderAlertStyle(t *testing.T) {
	document := Parse([]byte("> [!CAUTION]\n> a"))
	want := "\x1b[31m│\x1b[0m \x1b[1;31mCaution\x1b[0m\n\x1b[31m│\x1b[0m a"
	for range 2 { // Rendering must not use up the marker.
		var out strings.Builder
		if err := document.Render(&out, Options{Width: 40}); err != nil {
			t.Fatalf("Render returned error: %v", err)
		}
		if out.String() != want {
			t.Fatalf("unexpected output:\nwant %q\n got %q", want, out.String())
		}
	}
}

func TestRenderShowsAddresses(t *testing.T) {
	opts := Options{Width: 80, ShowAddresses: true, Link: func(destination string) string {
		if strings.HasPrefix(destination, "#") {
			return ""
		}
		return "file:///dir/" + destination
	}}
	for source, want := range map[string]string{
		"<table>\n<p><a href=\"u\">t</a></p>\n</table>":                                "t\nt: u",
		"![pic](data:image/png;base64,AAAA)":                                           "[image: pic]",
		"|[a](u) [a](u)|[u](u)|\n|-|-|\n|[b](v&#27;)||\n\n[c](w)":                      "┌─────┬───┐\n│ a a │ u │\n├─────┼───┤\n│ b   │   │\n└─────┴───┘\na: u\nb: v\ufffd\n\nc (w)",
		"<table><tr><td><a href=u>a</a></table><table><tr><td><a href=v>b</a></table>": "┌───┐\n│ a │\n└───┘\na: u\n┌───┐\n│ b │\n└───┘\nb: v",
		"[a](b.md), c":                           "a (b.md), c",
		"[a](#b)":                                "a",
		"<https://x.org> www.x.org a@b.c":        "https://x.org www.x.org a@b.c",
		"[https://x.org](https://x.org/)":        "https://x.org",
		"[x.org](https://evil.org)":              "x.org (https://evil.org)",
		"![pic](a.png)":                          "[image: pic] (a.png)",
		"[![pic](a.png)](u)":                     "[image: pic] (u)",
		`<a href="u"><b>a</b></a> b`:             "a (u) b",
		"<a href=u>\n\none\n\n</a>\n\ntwo":       "one\n\n(u)\n\ntwo",
		"|A|\n|-|\n|[a](u)|":                     "┌───┐\n│ A │\n├───┤\n│ a │\n└───┘\na: u",
		"[a](u&#27;[2J)":                         "a (u\ufffd[2J)",
		"[a **b**](u)":                           "a b (u)",
		"<a href=u>unclosed":                     "unclosed",
		"<table><tr><td><a href=u>a</a></table>": "┌───┐\n│ a │\n└───┘\na: u",
	} {
		if got := escapeSequence.ReplaceAllString(render(t, source, opts), ""); got != want {
			t.Errorf("%q:\nwant %q\n got %q", source, want, got)
		}
	}
}

func TestRenderShowsAddressesCutByTable(t *testing.T) {
	opts := Options{Width: 17, ShowAddresses: true, Link: func(destination string) string { return destination }}
	source := "|A|B|\n|-|-|\n|https://x.org/ab|u@v.w|"
	want := "┌───────┬───────┐\n│ A     │ B     │\n├───────┼───────┤\n│ https │ u@v.w │\n│ ://x. │       │\n│ org/a │       │\n│ b     │       │\n" +
		"└───────┴───────┘\nhttps://x.org/ab"
	if got := escapeSequence.ReplaceAllString(render(t, source, opts), ""); got != want {
		t.Fatalf("unexpected output:\nwant %q\n got %q", want, got)
	}
}

func TestRenderShowsImageCaptionAddressOnce(t *testing.T) {
	opts := Options{
		Width: 80, ShowAddresses: true,
		Link:  func(destination string) string { return "file:///" + destination },
		Image: func(string, int, int) func() error { return func() error { return nil } },
	}
	for source, want := range map[string]string{
		"[![](a.png)](u)":     "\nu",
		"[![logo](a.png)](u)": "\nlogo\n(u)",
	} {
		if got := escapeSequence.ReplaceAllString(render(t, source, opts), ""); got != want {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}

func TestRenderHTMLLinkAcrossBlocks(t *testing.T) {
	opts := Options{Width: 40, Link: func(destination string) string { return destination }}
	linked := func(s string) string { return "\x1b]8;id=1;u\x1b\\\x1b[4;34m" + s + "\x1b[0m\x1b]8;;\x1b\\" }
	for source, want := range map[string]string{
		"<a href=u>\n\none\n\ntwo\n\n</a>\n\nthree": linked("one") + "\n\n" + linked("two") + "\n\nthree",
		"<a href=u>\n\n> one</a> two\n\nthree":      "\x1b[2m│\x1b[0m " + linked("one") + " two\n\nthree",
		"<a href=u>\n\none":                         "one", // It never ends.
	} {
		if got := render(t, source, opts); got != want {
			t.Errorf("%q:\nwant %q\n got %q", source, want, got)
		}
	}
}

func TestRenderImagesInHTMLTable(t *testing.T) {
	var out strings.Builder
	opts := Options{Width: 40, Image: func(destination string, width int, columns int) func() error {
		if destination == "gone.png" {
			return nil
		}
		return func() error { out.WriteString("<" + destination + ">"); return nil }
	}}
	source := "<table><tr><th>A</th><th>B</th></tr>\n<tr><td><img src=a.png></td><td>\n\n![](b.png)\ntext\n\n</td></tr></table>\n\n" +
		"<table><tr><td><img src=a.png> Linux</td></tr></table>\n\n" +
		"<table><tr><td><img src=gone.png></td></tr></table>"
	if err := Parse([]byte(source)).Render(&out, opts); err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	want := "A:\n<a.png>\nB:\n<b.png>\ntext\n\n<a.png>\nLinux\n\n┌───────────────────┐\n│ [image: gone.png] │\n└───────────────────┘"
	if got := escapeSequence.ReplaceAllString(out.String(), ""); got != want {
		t.Fatalf("unexpected output:\nwant %q\n got %q", want, got)
	}
}

func TestRenderStaysWithinWidth(t *testing.T) {
	source := "# Heading that is long\n\n- item one two three\n  > quote with several words\n  >\n  > | a | b |\n  > |---|---|\n  > | some words | 日本語テキスト |\n\n" + strings.Repeat("> ", 30) + "deep"
	for width := 1; width <= 60; width++ {
		output := escapeSequence.ReplaceAllString(render(t, source, Options{Width: width}), "")
		for _, line := range strings.Split(output, "\n") {
			columns := 0
			for _, c := range line {
				columns++
				if c >= 0x3000 && c < 0xa000 {
					columns++
				}
			}
			// A wide character cannot fit into one column.
			if columns > max(width, 2) {
				t.Fatalf("width %d: line %q has %d columns", width, line, columns)
			}
		}
	}
}

func TestRenderDeepNesting(t *testing.T) {
	for _, source := range []string{
		strings.Repeat(">", 100_000) + " a",
		strings.Repeat("*a ", 50_000),
		strings.Repeat("[", 50_000),
		strings.Repeat("![", 5_000) + "a" + strings.Repeat("](b)", 5_000),
		strings.Repeat("<b>", 50_000),
		strings.Repeat("<table><tr><td>", 20_000),
		"<table>" + strings.Repeat("<tr><td colspan=1000 rowspan=1000>a", 1_000),
		strings.Repeat("<ol><li>", 20_000),
		strings.Repeat("<a href=u>", 20_000) + strings.Repeat("</a>", 20_000),
		strings.Repeat("<table>\n\n", 5_000) + strings.Repeat("</table>\n\n", 5_000),
		strings.Repeat("<a href=u>\n\nx\n\n", 5_000),
		"<pre>" + strings.Repeat("a\n", 50_000),
	} {
		if err := Parse([]byte(source)).Render(io.Discard, Options{Width: 80}); err != nil {
			t.Fatalf("Render returned error: %v", err)
		}
	}
}

func TestRenderStopsAtWriteError(t *testing.T) {
	w := &failingWriter{}
	err := Parse([]byte("a\n\nb\n\n- c\n- d")).Render(w, Options{Width: 80})
	if !errors.Is(err, errWrite) || w.calls != 1 {
		t.Fatalf("got error %v after %d writes, want %v after 1", err, w.calls, errWrite)
	}
}

var errWrite = errors.New("write failed")

type failingWriter struct{ calls int }

func (w *failingWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, errWrite
}
