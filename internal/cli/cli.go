package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/steelbrain/show-me/internal/imgdecode"
	"github.com/steelbrain/show-me/internal/kitty"
)

const usage = `Usage:
  show-me [flags] <file> [...]

Shows images, and Markdown files ending in .md or .markdown. Use - for standard input.

Flags:
  -h, --help               show help
      --list-formats       list supported input formats
      --markdown           read all inputs as Markdown, whatever their names
  -w, --width int          placement width in terminal cells, or Markdown text width
      --height int         placement height in terminal cells, or the limit for images in Markdown
      --fit                fit within terminal or explicit size while preserving aspect ratio (default true)
      --no-fit             disable automatic aspect-preserving fit
      --center             center placement horizontally when terminal size is known (default true)
      --no-center          disable horizontal centering
      --background string  background for transparent pixels: none, white, black, name, or hex (default "none")
      --force              skip terminal checks and write escape sequences anyway
      --no-newline         do not print a newline after each file
      --no-cursor-move     ask the terminal not to move the cursor after placement

Environment:
  SHOW_ME_FORCE=true       skip terminal checks and write escape sequences anyway
  SHOW_ME_MAX_BYTES=n      maximum input bytes per file (default 104857600)
  SHOW_ME_MAX_PIXELS=n     maximum decoded pixels per image (default 64000000)
`

const (
	envForce     = "SHOW_ME_FORCE"
	envMaxBytes  = "SHOW_ME_MAX_BYTES"
	envMaxPixels = "SHOW_ME_MAX_PIXELS"
)

// ErrInterrupted reports that a signal stopped show-me while it was writing a
// file. The output has been ended cleanly.
var ErrInterrupted = errors.New("interrupted")

// Run executes the show-me command.
func Run(args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer, terminal Terminal) error {
	flags := flag.NewFlagSet("show-me", flag.ContinueOnError)
	// The caller prints the returned error, so keep flag from printing it too.
	flags.SetOutput(io.Discard)

	var (
		help         bool
		listFormats  bool
		markdown     bool
		columns      int
		rows         int
		fit          bool
		noFit        bool
		center       bool
		noCenter     bool
		background   string
		force        bool
		noNewline    bool
		noCursorMove bool
	)

	flags.BoolVar(&help, "help", false, "show help")
	flags.BoolVar(&help, "h", false, "show help")
	flags.BoolVar(&listFormats, "list-formats", false, "list supported input formats")
	flags.BoolVar(&markdown, "markdown", false, "read all inputs as Markdown, whatever their names")
	flags.IntVar(&columns, "width", 0, "placement width in terminal cells")
	flags.IntVar(&columns, "w", 0, "placement width in terminal cells")
	flags.IntVar(&rows, "height", 0, "placement height in terminal cells")
	flags.BoolVar(&fit, "fit", true, "fit within terminal or explicit size while preserving aspect ratio")
	flags.BoolVar(&noFit, "no-fit", false, "disable automatic aspect-preserving fit")
	flags.BoolVar(&center, "center", true, "center placement horizontally when terminal size is known")
	flags.BoolVar(&noCenter, "no-center", false, "disable horizontal centering")
	flags.StringVar(&background, "background", "none", "background for transparent pixels: none, white, black, name, or hex")
	flags.BoolVar(&force, "force", false, "skip terminal checks and write escape sequences anyway")
	flags.BoolVar(&noNewline, "no-newline", false, "do not print a newline after each file")
	flags.BoolVar(&noCursorMove, "no-cursor-move", false, "ask the terminal not to move the cursor")
	flags.Usage = func() {
		fmt.Fprint(stderr, usage)
	}

	paths, err := parseArgs(flags, normalizeBoolFlagArgs(args, "fit", "center"))
	if err != nil {
		return err
	}
	if noFit {
		fit = false
	}
	if noCenter {
		center = false
	}
	if help {
		fmt.Fprint(stdout, usage)
		return nil
	}
	if listFormats {
		fmt.Fprintln(stdout, strings.Join(supportedFormats(), "\n"))
		return nil
	}
	forceFromEnv, err := envBool(envForce)
	if err != nil {
		return err
	}
	force = force || forceFromEnv
	if columns < 0 || rows < 0 {
		return errors.New("width and height must be non-negative")
	}
	parsedBackground, err := imgdecode.ParseBackground(background)
	if err != nil {
		return err
	}
	decodeOpts, err := decodeOptionsFromEnv()
	if err != nil {
		return err
	}
	decodeOpts.Background = parsedBackground
	if len(paths) == 0 {
		return errors.New("at least one image or Markdown path is required")
	}
	stdinPaths := 0
	for _, path := range paths {
		if path == "-" {
			stdinPaths++
		}
	}
	if stdinPaths > 1 {
		return errors.New("stdin path '-' can only be used once")
	}
	readAsMarkdown := func(path string) bool { return markdown || isMarkdown(path) }
	if terminal == nil {
		terminal = noTerminal{}
	}
	if !force {
		if !terminal.IsTerminal() {
			return errors.New("stdout is not a terminal; use --force or SHOW_ME_FORCE=true to write escape sequences anyway")
		}
		// Markdown is mostly text, so it does not need graphics support.
		if slices.ContainsFunc(paths, func(path string) bool { return !readAsMarkdown(path) }) {
			supported, err := terminal.SupportsKittyGraphics()
			if err != nil {
				return fmt.Errorf("could not detect Kitty graphics support: %w; use --force or SHOW_ME_FORCE=true if this terminal supports Kitty graphics", err)
			}
			if !supported {
				return errors.New("terminal does not report Kitty graphics support; use --force or SHOW_ME_FORCE=true if this terminal supports Kitty graphics")
			}
		}
	}
	canShowImages := sync.OnceValue(func() bool {
		if force {
			return true
		}
		supported, err := terminal.SupportsKittyGraphics()
		return err == nil && supported
	})

	basePlacement := kitty.Placement{
		Columns:      columns,
		Rows:         rows,
		NoCursorMove: noCursorMove,
	}
	terminalSize, hasTerminalSize := terminal.Size()

	// A bad input does not stop the ones after it. Failing to write does.
	var failed []error
	for _, path := range paths {
		renderOpts := renderOptions{
			decode:          decodeOpts,
			placement:       basePlacement,
			fit:             fit,
			center:          center,
			newline:         !noNewline,
			terminalSize:    terminalSize,
			hasTerminalSize: hasTerminalSize,
			markdown:        readAsMarkdown(path),
			hyperlinks:      terminal.SupportsHyperlinks(),
		}
		if err := renderPath(path, stdin, stdout, renderOpts, canShowImages); err != nil {
			var badInput *inputError
			if errors.As(err, &badInput) {
				failed = append(failed, err)
				continue
			}
			return err
		}
		if !noNewline {
			if _, err := fmt.Fprintln(stdout); err != nil {
				return err
			}
		}
	}

	return errors.Join(failed...)
}

// parseArgs parses flags placed before, between, or after image paths and
// returns the paths. Everything after "--" is a path.
func parseArgs(flags *flag.FlagSet, args []string) ([]string, error) {
	var paths []string
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		parsed := len(args) - flags.NArg()
		if flags.NArg() == 0 || parsed > 0 && args[parsed-1] == "--" {
			return append(paths, flags.Args()...), nil
		}
		paths = append(paths, flags.Arg(0))
		args = flags.Args()[1:]
	}
}

type renderOptions struct {
	decode          imgdecode.Options
	placement       kitty.Placement
	fit             bool
	center          bool
	newline         bool
	terminalSize    TerminalSize
	hasTerminalSize bool
	markdown        bool
	hyperlinks      bool // whether links are clickable
}

func renderPath(path string, stdin io.Reader, stdout io.Writer, opts renderOptions, canShowImages func() bool) error {
	if path == "-" {
		if opts.markdown {
			return renderMarkdown("stdin", ".", stdin, stdout, opts, canShowImages)
		}
		return renderReader("stdin", stdin, stdout, opts)
	}

	file, err := os.Open(path)
	if err != nil {
		return newInputError(path, err)
	}
	defer file.Close()

	if opts.markdown {
		return renderMarkdown(path, filepath.Dir(path), file, stdout, opts, canShowImages)
	}
	return renderReader(path, file, stdout, opts)
}

func renderReader(label string, r io.Reader, stdout io.Writer, opts renderOptions) error {
	opts.decode.Resize = func(width int, height int) (int, int) {
		return transferSize(resolvePlacement(opts, width, height), opts, width, height)
	}
	result, err := imgdecode.DecodeToPNG(r, opts.decode)
	if err != nil {
		return newInputError(label, err)
	}
	placement := resolvePlacement(opts, result.Width, result.Height)

	// Stopping in the middle of a transfer would leave the terminal waiting for
	// the rest, so finish cleanly on the first signal. A second one stops show-me
	// at once, in case the terminal no longer reads.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	if err := writeCenterPadding(stdout, opts, placement, result.Width, result.Height); err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	if err := kitty.WritePNG(ctx, stdout, result.PNG, placement); err != nil {
		if errors.Is(err, context.Canceled) {
			return ErrInterrupted
		}
		return fmt.Errorf("%s: %w", label, err)
	}
	return nil
}

// inputError reports an input that could not be read or decoded.
type inputError struct {
	label string
	err   error
}

func (e *inputError) Error() string { return e.label + ": " + e.err.Error() }

func (e *inputError) Unwrap() error { return e.err }

// newInputError adds the input's name to err. File errors already contain the
// path, so only their cause is kept.
func newInputError(label string, err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	return &inputError{label: label, err: err}
}

func resolvePlacement(opts renderOptions, imageWidth int, imageHeight int) kitty.Placement {
	placement := opts.placement
	if !opts.fit || imageWidth <= 0 || imageHeight <= 0 {
		return placement
	}

	if placement.Columns > 0 && placement.Rows > 0 {
		return fitWithinBounds(placement, placement.Columns, placement.Rows, opts.terminalSize, imageWidth, imageHeight)
	}
	if placement.Columns > 0 || placement.Rows > 0 {
		return placement
	}
	if !opts.hasTerminalSize || opts.terminalSize.Columns <= 0 || opts.terminalSize.Rows <= 0 {
		return placement
	}

	// The newline after a full-height image would scroll its top row away.
	rows := opts.terminalSize.Rows
	if opts.newline && rows > 1 {
		rows--
	}
	return fitWithinBounds(placement, opts.terminalSize.Columns, rows, opts.terminalSize, imageWidth, imageHeight)
}

// transferSize returns the pixel size to send for an image: the size of its
// placement on screen when the terminal reports pixels, or else its full size.
// Sending more pixels than the terminal shows only makes the transfer slower.
func transferSize(placement kitty.Placement, opts renderOptions, imageWidth int, imageHeight int) (int, int) {
	size := opts.terminalSize
	if !opts.hasTerminalSize || size.Columns <= 0 || size.Rows <= 0 || size.PixelWidth <= 0 || size.PixelHeight <= 0 {
		return imageWidth, imageHeight
	}

	cellWidth, cellHeight := cellPixelSize(size)
	width, height := float64(imageWidth), float64(imageHeight)
	scaleX, scaleY := 1.0, 1.0
	if placement.Columns > 0 {
		scaleX = min(1, float64(placement.Columns)*cellWidth/width)
	}
	if placement.Rows > 0 {
		scaleY = min(1, float64(placement.Rows)*cellHeight/height)
	}
	// With only one bound the terminal keeps the aspect ratio, so scale both.
	switch {
	case placement.Rows <= 0:
		scaleY = scaleX
	case placement.Columns <= 0:
		scaleX = scaleY
	}
	// Round down, because an extra pixel could spill into another row. The small
	// addition keeps whole numbers whole despite floating-point error.
	return int(width*scaleX + 1e-6), int(height*scaleY + 1e-6)
}

func fitWithinBounds(base kitty.Placement, maxColumns int, maxRows int, size TerminalSize, imageWidth int, imageHeight int) kitty.Placement {
	placement := kitty.Placement{NoCursorMove: base.NoCursorMove}
	if maxColumns <= 0 && maxRows <= 0 {
		return placement
	}
	if maxColumns <= 0 {
		placement.Rows = maxRows
		return placement
	}
	if maxRows <= 0 {
		placement.Columns = maxColumns
		return placement
	}

	rowsForFullWidth := rowsForColumns(maxColumns, size, imageWidth, imageHeight)
	if rowsForFullWidth <= maxRows {
		placement.Columns = maxColumns
		return placement
	}

	placement.Rows = maxRows
	return placement
}

func rowsForColumns(columns int, size TerminalSize, imageWidth int, imageHeight int) int {
	cellWidth, cellHeight := cellPixelSize(size)
	rows := (float64(columns) * cellWidth * float64(imageHeight)) / (cellHeight * float64(imageWidth))
	if rows < 1 {
		return 1
	}
	return int(math.Ceil(rows))
}

func writeCenterPadding(w io.Writer, opts renderOptions, placement kitty.Placement, imageWidth int, imageHeight int) error {
	padding := centerPadding(opts, placement, imageWidth, imageHeight)
	if padding <= 0 {
		return nil
	}
	_, err := io.WriteString(w, strings.Repeat(" ", padding))
	return err
}

func centerPadding(opts renderOptions, placement kitty.Placement, imageWidth int, imageHeight int) int {
	if !opts.center || !opts.hasTerminalSize || opts.terminalSize.Columns <= 0 {
		return 0
	}

	displayColumns := placementDisplayColumns(placement, opts.terminalSize, imageWidth, imageHeight)
	if displayColumns <= 0 || displayColumns >= opts.terminalSize.Columns {
		return 0
	}

	return (opts.terminalSize.Columns - displayColumns) / 2
}

func placementDisplayColumns(placement kitty.Placement, size TerminalSize, imageWidth int, imageHeight int) int {
	if placement.Columns > 0 {
		return placement.Columns
	}
	if placement.Rows > 0 && imageWidth > 0 && imageHeight > 0 {
		return columnsForRows(placement.Rows, size, imageWidth, imageHeight)
	}
	return 0
}

func columnsForRows(rows int, size TerminalSize, imageWidth int, imageHeight int) int {
	cellWidth, cellHeight := cellPixelSize(size)
	columns := (float64(rows) * cellHeight * float64(imageWidth)) / (cellWidth * float64(imageHeight))
	if columns < 1 {
		return 1
	}
	return int(math.Ceil(columns))
}

// cellPixelSize returns the pixel size of one terminal cell. Terminals that do
// not report pixels get a 1:2 cell, close to common fonts. Assuming square cells
// would let images fitted by height run past the terminal width.
func cellPixelSize(size TerminalSize) (float64, float64) {
	if size.Columns > 0 && size.Rows > 0 && size.PixelWidth > 0 && size.PixelHeight > 0 {
		return float64(size.PixelWidth) / float64(size.Columns), float64(size.PixelHeight) / float64(size.Rows)
	}
	return 1, 2
}

func decodeOptionsFromEnv() (imgdecode.Options, error) {
	var opts imgdecode.Options

	maxBytes, err := envPositiveInt64(envMaxBytes)
	if err != nil {
		return imgdecode.Options{}, err
	}
	if maxBytes > 0 {
		opts.MaxBytes = maxBytes
	}

	maxPixels, err := envPositiveInt64(envMaxPixels)
	if err != nil {
		return imgdecode.Options{}, err
	}
	if maxPixels > 0 {
		opts.MaxPixels = maxPixels
	}

	return opts, nil
}

func envBool(name string) (bool, error) {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return false, nil
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean value", name)
	}
	return parsed, nil
}

func envPositiveInt64(name string) (int64, error) {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return 0, nil
	}

	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return parsed, nil
}

func normalizeBoolFlagArgs(args []string, names ...string) []string {
	if len(args) < 2 {
		return args
	}

	boolFlags := make(map[string]struct{}, len(names)*2)
	for _, name := range names {
		boolFlags["-"+name] = struct{}{}
		boolFlags["--"+name] = struct{}{}
	}

	normalized := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			normalized = append(normalized, args[i:]...)
			break
		}
		if _, ok := boolFlags[arg]; ok && i+1 < len(args) {
			if _, err := strconv.ParseBool(args[i+1]); err == nil {
				normalized = append(normalized, arg+"="+args[i+1])
				i++
				continue
			}
		}
		normalized = append(normalized, arg)
	}

	return normalized
}
