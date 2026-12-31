package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/steelbrain/show-me/internal/imgdecode"
	"github.com/steelbrain/show-me/internal/kitty"
	"github.com/steelbrain/show-me/internal/markdown"
)

const defaultMarkdownColumns = 80

// markdownFormats are the file name extensions of Markdown files.
var markdownFormats = []string{"markdown", "md"}

func isMarkdown(path string) bool {
	extension := strings.TrimPrefix(filepath.Ext(path), ".")
	return slices.Contains(markdownFormats, strings.ToLower(extension))
}

func supportedFormats() []string {
	formats := append(imgdecode.SupportedFormats(), markdownFormats...)
	slices.Sort(formats)
	return formats
}

// renderMarkdown writes Markdown as styled text. Relative links and images start
// from directory. canShowImages is only called when there is a local image.
func renderMarkdown(label string, directory string, r io.Reader, stdout io.Writer, opts renderOptions, canShowImages func() bool) error {
	source, err := readMarkdown(r, opts.decode.MaxBytes)
	if err != nil {
		return newInputError(label, err)
	}
	document := markdown.Parse(source)

	// As for images, the first signal stops cleanly and a second one at once.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	// Links must be absolute, because the terminal does not know the directory.
	if absolute, err := filepath.Abs(directory); err == nil {
		directory = absolute
	}
	err = document.Render(contextWriter{ctx, stdout}, markdown.Options{
		Width: markdownColumns(opts),
		Link: func(destination string) string {
			return linkAddress(directory, destination)
		},
		ShowAddresses: !opts.hyperlinks,
		Image: func(destination string, width int, columns int) func() error {
			path, ok := localPath(directory, destination)
			if !ok {
				return nil
			}
			return prepareMarkdownImage(ctx, path, stdout, opts, width, columns, canShowImages)
		},
	})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled):
		return ErrInterrupted
	default:
		return fmt.Errorf("%s: %w", label, err)
	}
}

// contextWriter stops writing once its context is done.
type contextWriter struct {
	ctx context.Context
	w   io.Writer
}

func (w contextWriter) Write(data []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.w.Write(data)
}

func readMarkdown(r io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = imgdecode.DefaultMaxBytes
	}
	data, err := io.ReadAll(io.LimitReader(r, min(maxBytes, math.MaxInt64-1)+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file exceeds byte limit of %d", maxBytes)
	}
	return data, nil
}

// markdownColumns returns the width to wrap text to. Lines wider than the
// terminal would be wrapped a second time.
func markdownColumns(opts renderOptions) int {
	columns := opts.placement.Columns
	if opts.hasTerminalSize && opts.terminalSize.Columns > 0 {
		if columns <= 0 || columns > opts.terminalSize.Columns {
			columns = opts.terminalSize.Columns
		}
	}
	if columns <= 0 {
		columns = defaultMarkdownColumns
	}
	return columns
}

// prepareMarkdownImage decodes an image and returns a function that writes it, or
// nil when it cannot be shown.
func prepareMarkdownImage(ctx context.Context, path string, stdout io.Writer, opts renderOptions, width int, columns int, canShowImages func() bool) func() error {
	// Opening something like a named pipe could block forever.
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || !canShowImages() {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	decode := opts.decode
	decode.Resize = func(imageWidth int, imageHeight int) (int, int) {
		return transferSize(markdownPlacement(opts, width, columns, imageWidth, imageHeight), opts, imageWidth, imageHeight)
	}
	result, err := imgdecode.DecodeToPNG(file, decode)
	if err != nil {
		return nil
	}
	placement := markdownPlacement(opts, width, columns, result.Width, result.Height)
	return func() error {
		return kitty.WritePNG(ctx, stdout, result.PNG, placement)
	}
}

// markdownPlacement shows an image at its own size, or at the width in pixels
// that the document asks for, and shrinks it to fit. Enlarging images to the
// terminal, as for image files, would blow up icons and logos.
func markdownPlacement(opts renderOptions, width int, maxColumns int, imageWidth int, imageHeight int) kitty.Placement {
	size := opts.terminalSize
	cellWidth, _ := cellPixelSize(size)
	if size.PixelWidth <= 0 || size.PixelHeight <= 0 {
		cellWidth = 8 // A guess, for terminals that do not report pixels.
	}
	if width <= 0 {
		width = imageWidth
	}
	columns := max(int(math.Ceil(min(float64(width)/cellWidth, float64(maxColumns)))), 1)

	maxRows := opts.placement.Rows
	if maxRows <= 0 && opts.hasTerminalSize {
		maxRows = max(size.Rows-1, 1)
	}
	if maxRows > 0 && rowsForColumns(columns, size, imageWidth, imageHeight) > maxRows {
		return kitty.Placement{Rows: maxRows}
	}
	return kitty.Placement{Columns: columns}
}

// addressScheme matches the scheme of an address. One letter is a Windows drive.
var addressScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]+:`)

// linkAddress returns the absolute address for a link in a file in directory, or
// "" for a link within the file.
func linkAddress(directory string, destination string) string {
	switch {
	case addressScheme.MatchString(destination):
		return destination
	case strings.HasPrefix(destination, "//"):
		return "https:" + destination
	}
	path, ok := localPath(directory, destination)
	if !ok {
		return ""
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // A Windows drive.
	}
	_, fragment, _ := strings.Cut(destination, "#")
	address := (&url.URL{Scheme: "file", Path: path}).String()
	if fragment != "" {
		address += "#" + fragment
	}
	return address
}

// localPath returns the path of the local file that a destination refers to.
func localPath(directory string, destination string) (string, bool) {
	// Two slashes start a host name. Windows would connect to that host, and send
	// it the user's credentials, just to look for the file.
	if len(destination) >= 2 && strings.Trim(destination[:2], `/\`) == "" {
		return "", false
	}
	if addressScheme.MatchString(destination) {
		return "", false
	}
	path, _, _ := strings.Cut(destination, "#")
	path, _, _ = strings.Cut(path, "?")
	if unescaped, err := url.PathUnescape(path); err == nil {
		path = unescaped
	}
	if path == "" || strings.ContainsRune(path, 0) {
		return "", false
	}
	path = filepath.FromSlash(path)
	if filepath.IsAbs(path) {
		return filepath.Clean(path), true
	}
	return filepath.Join(directory, path), true
}
