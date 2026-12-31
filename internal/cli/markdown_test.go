package cli

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/steelbrain/show-me/internal/kitty"
)

// writeMarkdown creates a file in a directory that also has a 30x20 image.png.
func writeMarkdown(t *testing.T, name string, source string) string {
	t.Helper()

	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	for path, data := range map[string][]byte{filepath.Join(dir, "image.png"): data.Bytes(), path: []byte(source)} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}
	return path
}

func runMarkdown(t *testing.T, terminal Terminal, args ...string) string {
	t.Helper()

	var stdout, stderr bytes.Buffer
	if err := Run(args, strings.NewReader(""), &stdout, &stderr, terminal); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	return stdout.String()
}

func TestRunRendersMarkdownWithoutGraphicsSupport(t *testing.T) {
	path := writeMarkdown(t, "a.MD", "one two three\n\n![pic](image.png)\n")
	terminals := map[string]fakeTerminal{
		"unsupported": {terminal: true, columns: 8, rows: 10, kittySupportKnown: true},
		"probe error": {terminal: true, columns: 8, rows: 10, kittySupportErr: errFakeProbe},
	}
	for name, terminal := range terminals {
		t.Run(name, func(t *testing.T) {
			got := runMarkdown(t, terminal, path)
			if !strings.HasPrefix(got, "one two\nthree\n\n") || !strings.HasSuffix(got, "\n") {
				t.Fatalf("unexpected output: %q", got)
			}
			if !strings.Contains(got, "[image:") || strings.Contains(got, "\x1b_G") {
				t.Fatalf("image should be replaced by its description: %q", got)
			}
		})
	}
}

func TestRunRejectsMarkdownOutsideTerminalWithoutForce(t *testing.T) {
	path := writeMarkdown(t, "a.md", "text")
	var stdout, stderr bytes.Buffer

	err := Run([]string{path}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})

	if err == nil || !strings.Contains(err.Error(), "stdout is not a terminal") {
		t.Fatalf("expected non-terminal error, got %v", err)
	}
}

func TestRunRequiresGraphicsSupportForImagesBesideMarkdown(t *testing.T) {
	path := writeMarkdown(t, "a.md", "text")
	var stdout, stderr bytes.Buffer

	err := Run([]string{path, filepath.Join(filepath.Dir(path), "image.png")}, strings.NewReader(""), &stdout, &stderr,
		fakeTerminal{terminal: true, kittySupportKnown: true})

	if err == nil || !strings.Contains(err.Error(), "Kitty graphics support") {
		t.Fatalf("expected Kitty support error, got %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("unexpected output before the error: %q", stdout.String())
	}
}

func TestRunShowsMarkdownImages(t *testing.T) {
	path := writeMarkdown(t, "a.markdown", "> ![pic](image.png#x)\n\nend")
	// Cells are 10x20 pixels, so the image is 3 columns wide.
	got := runMarkdown(t, fakeTerminal{terminal: true, columns: 80, rows: 24, pixelWidth: 800, pixelHeight: 480}, path)

	if !strings.HasPrefix(got, "\x1b[2m│\x1b[0m \x1b_Ga=T,f=100,t=d,c=3;") || !strings.HasSuffix(got, "\x1b\\\n\nend\n") {
		t.Fatalf("unexpected output: %q", got)
	}
}

func TestRunWrapsMarkdownToWidth(t *testing.T) {
	path := writeMarkdown(t, "a.md", strings.Repeat("word ", 30))
	tests := []struct {
		name    string
		args    []string
		columns int
		want    int
	}{
		{name: "terminal", columns: 40, want: 39},
		{name: "flag", args: []string{"--width=20"}, columns: 40, want: 19},
		{name: "flag beyond terminal", args: []string{"--width=60"}, columns: 40, want: 39},
		{name: "unknown", want: 79},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runMarkdown(t, fakeTerminal{terminal: true, columns: tt.columns, rows: 24}, append(tt.args, path)...)
			if line, _, _ := strings.Cut(got, "\n"); len(line) != tt.want {
				t.Fatalf("first line %q has %d columns, want %d", line, len(line), tt.want)
			}
		})
	}
}

func TestRunReadsMarkdownFromStdinAndOtherNames(t *testing.T) {
	path := writeMarkdown(t, "NOTES", "# Two")
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--markdown", "-", path}, strings.NewReader("# One"), &stdout, &stderr,
		fakeTerminal{terminal: true, kittySupportKnown: true})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	for _, want := range []string{"One", "Two"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("output missing %q: %q", want, stdout.String())
		}
	}
}

func TestRunShowsAddressesWithoutHyperlinks(t *testing.T) {
	path := writeMarkdown(t, "a.md", "[a](b.md)")
	for hyperlinks, want := range map[bool]bool{true: false, false: true} {
		got := runMarkdown(t, fakeTerminal{terminal: true, columns: 80, rows: 24, hyperlinks: hyperlinks}, path)
		if strings.Contains(got, "(b.md)") != want {
			t.Fatalf("hyperlinks %v: unexpected output %q", hyperlinks, got)
		}
	}
}

func TestRunRejectsMarkdownOverByteLimit(t *testing.T) {
	path := writeMarkdown(t, "a.md", "12345")
	for limit, wantError := range map[string]bool{"4": true, "5": false} {
		t.Setenv(envMaxBytes, limit)
		var stdout, stderr bytes.Buffer
		err := Run([]string{"--force", path}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})
		if (err != nil) != wantError {
			t.Fatalf("limit %s: error = %v", limit, err)
		}
	}
}

func TestMarkdownPlacement(t *testing.T) {
	pixels := TerminalSize{Columns: 80, Rows: 24, PixelWidth: 800, PixelHeight: 480}
	tests := []struct {
		name          string
		size          TerminalSize
		rows          int
		width         int
		maxColumns    int
		imageWidth    int
		imageHeight   int
		wantPlacement kitty.Placement
	}{
		{name: "own size", size: pixels, maxColumns: 80, imageWidth: 95, imageHeight: 20, wantPlacement: kitty.Placement{Columns: 10}},
		{name: "requested width", size: pixels, width: 200, maxColumns: 80, imageWidth: 1000, imageHeight: 1000, wantPlacement: kitty.Placement{Columns: 20}},
		{name: "too wide", size: pixels, maxColumns: 70, imageWidth: 4000, imageHeight: 1000, wantPlacement: kitty.Placement{Columns: 70}},
		{name: "too tall", size: pixels, maxColumns: 80, imageWidth: 700, imageHeight: 4000, wantPlacement: kitty.Placement{Rows: 23}},
		{name: "height flag", size: pixels, rows: 5, maxColumns: 80, imageWidth: 700, imageHeight: 700, wantPlacement: kitty.Placement{Rows: 5}},
		{name: "unknown pixels", size: TerminalSize{Columns: 80, Rows: 24}, maxColumns: 80, imageWidth: 80, imageHeight: 80, wantPlacement: kitty.Placement{Columns: 10}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := renderOptions{terminalSize: tt.size, hasTerminalSize: true, placement: kitty.Placement{Rows: tt.rows}}
			got := markdownPlacement(opts, tt.width, tt.maxColumns, tt.imageWidth, tt.imageHeight)
			if got != tt.wantPlacement {
				t.Fatalf("placement = %+v, want %+v", got, tt.wantPlacement)
			}
		})
	}
}

func TestLinkAddress(t *testing.T) {
	directory, prefix := "/docs/my dir", "file:///docs/my%20dir"
	if runtime.GOOS == "windows" {
		directory, prefix = `C:\docs\my dir`, "file:///C:/docs/my%20dir"
	}
	for destination, want := range map[string]string{
		"https://x.org/a#b": "https://x.org/a#b",
		"mailto:a@b.c":      "mailto:a@b.c",
		"//x.org/a":         "https://x.org/a",
		"#section":          "",
		"":                  "",
		"a%20b.md#part":     prefix + "/a%20b.md#part",
		"./sub/../c.md?x=1": prefix + "/c.md",
	} {
		if got := linkAddress(directory, destination); got != want {
			t.Errorf("linkAddress(%q) = %q, want %q", destination, got, want)
		}
	}
}

func TestLocalPathRejectsOtherHosts(t *testing.T) {
	for _, destination := range []string{"//host/a.png", `\\host\a.png`, `/\host/a.png`, "https://host/a.png", "data:image/png;base64,AAAA", "", "#a", "%00"} {
		if path, ok := localPath("docs", destination); ok {
			t.Errorf("localPath(%q) = %q, want none", destination, path)
		}
	}
}

func TestContextWriterStopsWhenInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	w := contextWriter{ctx, io.Discard}
	if _, err := w.Write([]byte("a")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	cancel()
	if _, err := w.Write([]byte("a")); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want %v", err, context.Canceled)
	}
}
