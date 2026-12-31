package cli

import (
	"bytes"
	"encoding/base64"
	"errors"
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/steelbrain/show-me/internal/kitty"
)

func TestMain(m *testing.M) {
	os.Unsetenv(envForce)
	os.Unsetenv(envMaxBytes)
	os.Unsetenv(envMaxPixels)
	os.Exit(m.Run())
}

func TestRunHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--help"}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.Contains(stdout.String(), "show-me [flags]") {
		t.Fatalf("help output missing usage: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "-w, --width int") {
		t.Fatalf("help output missing aligned width flag: %q", stdout.String())
	}
	for _, want := range []string{envForce, envMaxBytes, envMaxPixels} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("help output missing %s: %q", want, stdout.String())
		}
	}
	for _, want := range []string{"--center", "--no-center"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("help output missing %s: %q", want, stdout.String())
		}
	}
	for _, removed := range []string{"--protocol", "--max-bytes", "--max-pixels"} {
		if strings.Contains(stdout.String(), removed) {
			t.Fatalf("help output still contains removed flag %s: %q", removed, stdout.String())
		}
	}
}

func TestRunListFormats(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--list-formats"}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.Contains(stdout.String(), "webp") || !strings.Contains(stdout.String(), "\nmd\n") {
		t.Fatalf("format list missing expected formats: %q", stdout.String())
	}
}

func TestRunRejectsMissingPath(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run(nil, strings.NewReader(""), &stdout, &stderr, fakeTerminal{terminal: true})

	if err == nil {
		t.Fatal("expected missing path error")
	}
	if !strings.Contains(err.Error(), "image or Markdown path") {
		t.Fatalf("expected image path error, got %v", err)
	}
}

func TestRunRejectsNonTerminalWithoutForce(t *testing.T) {
	t.Setenv(envForce, "false")

	var stdout, stderr bytes.Buffer

	err := Run([]string{"-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err == nil {
		t.Fatal("expected non-terminal error")
	}
	if !strings.Contains(err.Error(), "stdout is not a terminal") {
		t.Fatalf("expected non-terminal error, got %v", err)
	}
	if !strings.Contains(err.Error(), "--force") || !strings.Contains(err.Error(), envForce) {
		t.Fatalf("expected force guidance, got %v", err)
	}
}

func TestRunRejectsUnsupportedTerminalWithoutForce(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{
		terminal:          true,
		kittySupportKnown: true,
		kittySupported:    false,
	})

	if err == nil {
		t.Fatal("expected Kitty support error")
	}
	if !strings.Contains(err.Error(), "Kitty graphics support") {
		t.Fatalf("expected Kitty support error, got %v", err)
	}
	if !strings.Contains(err.Error(), "--force") || !strings.Contains(err.Error(), envForce) {
		t.Fatalf("expected force guidance, got %v", err)
	}
}

func TestRunRejectsTerminalProbeErrorWithoutForce(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{
		terminal:        true,
		kittySupportErr: errFakeProbe,
	})

	if err == nil {
		t.Fatal("expected Kitty support probe error")
	}
	if !strings.Contains(err.Error(), "could not detect Kitty graphics support") {
		t.Fatalf("expected Kitty support detection error, got %v", err)
	}
	if !strings.Contains(err.Error(), "--force") || !strings.Contains(err.Error(), envForce) {
		t.Fatalf("expected force guidance, got %v", err)
	}
}

func TestRunUsesForceEnv(t *testing.T) {
	t.Setenv(envForce, "true")

	var stdout, stderr bytes.Buffer

	err := Run([]string{"--fit=false", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d;") {
		t.Fatalf("output missing Kitty prefix: %q", stdout.String())
	}
}

func TestRunRendersStdinWithForce(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--fit=false", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	got := stdout.String()
	if !strings.HasPrefix(got, "\x1b_Ga=T,f=100,t=d;") {
		t.Fatalf("output missing Kitty prefix: %q", got)
	}
	if !strings.HasSuffix(got, "\x1b\\\n") {
		t.Fatalf("output missing escape terminator and newline: %q", got)
	}
}

func TestRunSupportsNoFitAlias(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--no-fit", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d;") {
		t.Fatalf("output should not include automatic fit placement: %q", stdout.String())
	}
}

func TestRunSupportsSeparatedBoolFitValue(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--fit", "false", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d;") {
		t.Fatalf("output should not include automatic fit placement: %q", stdout.String())
	}
}

func TestRunSupportsSeparatedBoolFitNumericValue(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--fit", "0", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d;") {
		t.Fatalf("output should not include automatic fit placement: %q", stdout.String())
	}
}

func TestRunCentersExplicitWidthByDefault(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--width=10", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{
		columns: 20,
		rows:    10,
	})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "     \x1b_Ga=T,f=100,t=d,c=10;") {
		t.Fatalf("output missing centered width placement: %q", stdout.String())
	}
}

func TestRunSupportsNoCenterAlias(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--no-center", "--width=10", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{
		columns: 20,
		rows:    10,
	})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d,c=10;") {
		t.Fatalf("output should not include center padding: %q", stdout.String())
	}
}

func TestRunSupportsSeparatedBoolCenterValue(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--center", "false", "--width=10", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{
		columns: 20,
		rows:    10,
	})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d,c=10;") {
		t.Fatalf("output should not include center padding: %q", stdout.String())
	}
}

func TestRunSupportsSeparatedBoolCenterUppercaseValue(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--center", "False", "--width=10", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{
		columns: 20,
		rows:    10,
	})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d,c=10;") {
		t.Fatalf("output should not include center padding: %q", stdout.String())
	}
}

func TestRunAppliesBackground(t *testing.T) {
	var input bytes.Buffer
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	if err := png.Encode(&input, src); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := Run([]string{"--force", "--fit=false", "--background=white", "-"}, &input, &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	got := decodeKittyPixel(t, stdout.String())
	if got.A != 255 {
		t.Fatalf("alpha = %d, want 255", got.A)
	}
	if got.R != 255 || got.G < 126 || got.G > 127 || got.B < 126 || got.B > 127 {
		t.Fatalf("pixel = %#v, want red composited over white", got)
	}
}

func TestRunRejectsInvalidBackground(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--background=not-a-color", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err == nil {
		t.Fatal("expected background error")
	}
	if !strings.Contains(err.Error(), "invalid background") {
		t.Fatalf("expected invalid background error, got %v", err)
	}
}

func TestRunFitsToTerminalWidth(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{
		terminal:    true,
		columns:     42,
		rows:        24,
		pixelWidth:  420,
		pixelHeight: 480,
	})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d,c=42;") {
		t.Fatalf("output missing terminal width placement: %q", stdout.String())
	}
}

func TestRunFitsTallImageToTerminalHeight(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"-"}, strings.NewReader(ppm1x4), &stdout, &stderr, fakeTerminal{
		terminal: true,
		columns:  80,
		rows:     20,
	})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), strings.Repeat(" ", 35)+"\x1b_Ga=T,f=100,t=d,r=19;") {
		t.Fatalf("output missing terminal height placement: %q", stdout.String())
	}
}

func TestRunFitsWithinExplicitBounds(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "--width=80", "--height=20", "-"}, strings.NewReader(ppm1x4), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d,r=20;") {
		t.Fatalf("output missing bounded height placement: %q", stdout.String())
	}
}

func TestRunKeepsWideImageInsideTerminalWithoutPixelSize(t *testing.T) {
	var stdout, stderr bytes.Buffer

	// With 1:2 cells, a 7:2 image needs 12 rows at the full width of 80 columns.
	// Fitting it to the height of 20 rows instead would need 140 columns.
	err := Run([]string{"-"}, strings.NewReader("P1\n7 2\n0000000 0000000\n"), &stdout, &stderr, fakeTerminal{
		terminal: true,
		columns:  80,
		rows:     20,
	})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d,c=80;") {
		t.Fatalf("output missing terminal width placement: %q", stdout.String())
	}
}

func TestRunUsesFullTerminalHeightWithoutNewline(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--no-newline", "--no-center", "-"}, strings.NewReader(ppm1x4), &stdout, &stderr, fakeTerminal{
		terminal: true,
		columns:  80,
		rows:     20,
	})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "\x1b_Ga=T,f=100,t=d,r=20;") {
		t.Fatalf("output missing terminal height placement: %q", stdout.String())
	}
}

func TestRunRendersFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "image.ppm")
	if err := os.WriteFile(path, []byte(ppm1x1), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", path, path}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if got := strings.Count(stdout.String(), "\x1b_Ga=T"); got != 2 {
		t.Fatalf("rendered %d images, want 2", got)
	}
}

func TestRunNamesFileOnceInErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.png")
	for _, path := range []string{missing, t.TempDir()} {
		var stdout, stderr bytes.Buffer

		err := Run([]string{"--force", path}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})

		if err == nil {
			t.Fatalf("expected error for %s", path)
		}
		if got := strings.Count(err.Error(), path); got != 1 {
			t.Fatalf("error names the file %d times: %v", got, err)
		}
	}
}

func TestErrorTextEscapesControlCharacters(t *testing.T) {
	got := errorText(errors.New("caf\u00e9 \x1b]0;x\a\n\x9b.png"))
	want := "caf\u00e9 " + `\x1b]0;x\a\n\x9b.png`
	if got != want {
		t.Fatalf("errorText = %q, want %q", got, want)
	}
}

func TestTransferSize(t *testing.T) {
	// Cells are 10x20 pixels.
	size := TerminalSize{Columns: 80, Rows: 24, PixelWidth: 800, PixelHeight: 480}
	tests := []struct {
		name       string
		size       TerminalSize
		placement  kitty.Placement
		width      int
		height     int
		wantWidth  int
		wantHeight int
	}{
		{name: "by columns", size: size, placement: kitty.Placement{Columns: 40}, width: 4000, height: 3000, wantWidth: 400, wantHeight: 300},
		{name: "by rows", size: size, placement: kitty.Placement{Rows: 10}, width: 3000, height: 4000, wantWidth: 150, wantHeight: 200},
		{name: "stretched", size: size, placement: kitty.Placement{Columns: 10, Rows: 10}, width: 4000, height: 150, wantWidth: 100, wantHeight: 150},
		{name: "small image", size: size, placement: kitty.Placement{Columns: 80}, width: 30, height: 20, wantWidth: 30, wantHeight: 20},
		{name: "no placement", size: size, width: 4000, height: 3000, wantWidth: 4000, wantHeight: 3000},
		{name: "unknown pixels", size: TerminalSize{Columns: 80, Rows: 24}, placement: kitty.Placement{Columns: 40}, width: 4000, height: 3000, wantWidth: 4000, wantHeight: 3000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := renderOptions{terminalSize: tt.size, hasTerminalSize: true}
			width, height := transferSize(tt.placement, opts, tt.width, tt.height)
			if width != tt.wantWidth || height != tt.wantHeight {
				t.Fatalf("size = %dx%d, want %dx%d", width, height, tt.wantWidth, tt.wantHeight)
			}
		})
	}
}

func TestRunShrinksImageToPlacement(t *testing.T) {
	var input bytes.Buffer
	if err := png.Encode(&input, image.NewGray(image.Rect(0, 0, 1000, 500))); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	for _, tt := range []struct {
		args  []string
		width int
	}{
		{args: []string{"--width=10", "--no-center", "-"}, width: 100},
		{args: []string{"--no-fit", "-"}, width: 1000},
	} {
		var stdout, stderr bytes.Buffer
		err := Run(tt.args, bytes.NewReader(input.Bytes()), &stdout, &stderr, fakeTerminal{
			terminal: true, columns: 80, rows: 24, pixelWidth: 800, pixelHeight: 480,
		})
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}
		if got := decodeKittyImage(t, stdout.String()).Bounds(); got != image.Rect(0, 0, tt.width, tt.width/2) {
			t.Fatalf("%v: sent %v, want width %d", tt.args, got, tt.width)
		}
	}
}

func TestRunContinuesAfterBadInput(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.ppm")
	bad := filepath.Join(dir, "bad.png")
	missing := filepath.Join(dir, "missing.png")
	for path, data := range map[string]string{good: ppm1x1, bad: "not an image"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", bad, good, missing, good}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})

	if err == nil {
		t.Fatal("expected an error for the bad inputs")
	}
	if got := strings.Count(stdout.String(), "\x1b_Ga=T"); got != 2 {
		t.Fatalf("rendered %d images, want 2", got)
	}
	var printed bytes.Buffer
	PrintError(&printed, err)
	lines := strings.Split(strings.TrimSpace(printed.String()), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "show-me: "+errorText(errors.New(bad))) || !strings.HasPrefix(lines[1], "show-me: "+errorText(errors.New(missing))) {
		t.Fatalf("unexpected error output: %q", printed.String())
	}
}

func TestRunStopsWhenOutputFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "image.ppm")
	if err := os.WriteFile(path, []byte(ppm1x1), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	var stderr bytes.Buffer
	var stdout failingWriter

	err := Run([]string{"--force", path, path}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})

	if !errors.Is(err, errFakeWrite) {
		t.Fatalf("error = %v, want %v", err, errFakeWrite)
	}
	if stdout.calls != 1 {
		t.Fatalf("wrote %d times after the first failure", stdout.calls-1)
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantPaths []string
		wantWidth int
	}{
		{name: "before", args: []string{"--width", "4", "a", "b"}, wantPaths: []string{"a", "b"}, wantWidth: 4},
		{name: "after", args: []string{"a", "b", "--width=4"}, wantPaths: []string{"a", "b"}, wantWidth: 4},
		{name: "between", args: []string{"a", "--width", "4", "b"}, wantPaths: []string{"a", "b"}, wantWidth: 4},
		{name: "stdin", args: []string{"-", "--width", "4"}, wantPaths: []string{"-"}, wantWidth: 4},
		{name: "terminator", args: []string{"a", "--", "--width", "-"}, wantPaths: []string{"a", "--width", "-"}},
		{name: "leading terminator", args: []string{"--", "--width"}, wantPaths: []string{"--width"}},
		{name: "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flags := flag.NewFlagSet("test", flag.ContinueOnError)
			width := flags.Int("width", 0, "")
			paths, err := parseArgs(flags, tt.args)
			if err != nil {
				t.Fatalf("parseArgs returned error: %v", err)
			}
			if !slices.Equal(paths, tt.wantPaths) || *width != tt.wantWidth {
				t.Fatalf("got %q with width %d, want %q with width %d", paths, *width, tt.wantPaths, tt.wantWidth)
			}
		})
	}
}

func TestRunRejectsRepeatedStdinBeforeWriting(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "-", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err == nil || !strings.Contains(err.Error(), "only be used once") {
		t.Fatalf("expected repeated stdin error, got %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("unexpected output before the error: %q", stdout.String())
	}
}

func TestRunLeavesFlagErrorToCaller(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := Run([]string{"--nope"}, strings.NewReader(""), &stdout, &stderr, fakeTerminal{})

	if err == nil || !strings.Contains(err.Error(), "-nope") {
		t.Fatalf("expected unknown flag error, got %v", err)
	}
	if stderr.String() != usage {
		t.Fatalf("stderr should hold only the usage text: %q", stderr.String())
	}
}

func TestRunRejectsPixelLimitFromEnv(t *testing.T) {
	t.Setenv(envMaxPixels, "3")

	var stdout, stderr bytes.Buffer

	err := Run(
		[]string{"--force", "-"},
		strings.NewReader("P3\n2 2\n255\n0 0 0 0 0 0 0 0 0 0 0 0\n"),
		&stdout,
		&stderr,
		fakeTerminal{},
	)

	if err == nil {
		t.Fatal("expected pixel limit error")
	}
	if !strings.Contains(err.Error(), "over limit") {
		t.Fatalf("expected pixel limit error, got %v", err)
	}
}

func TestRunRejectsInvalidEnv(t *testing.T) {
	t.Setenv(envMaxBytes, "nope")

	var stdout, stderr bytes.Buffer

	err := Run([]string{"--force", "-"}, strings.NewReader(ppm1x1), &stdout, &stderr, fakeTerminal{})

	if err == nil {
		t.Fatal("expected env error")
	}
	if !strings.Contains(err.Error(), envMaxBytes) {
		t.Fatalf("expected %s error, got %v", envMaxBytes, err)
	}
}

type fakeTerminal struct {
	terminal          bool
	columns           int
	rows              int
	pixelWidth        int
	pixelHeight       int
	kittySupportKnown bool
	kittySupported    bool
	kittySupportErr   error
	hyperlinks        bool
}

func (t fakeTerminal) SupportsHyperlinks() bool { return t.hyperlinks }

func (t fakeTerminal) IsTerminal() bool {
	return t.terminal
}

func (t fakeTerminal) Size() (TerminalSize, bool) {
	if t.columns == 0 || t.rows == 0 {
		return TerminalSize{}, false
	}
	return TerminalSize{
		Columns:     t.columns,
		Rows:        t.rows,
		PixelWidth:  t.pixelWidth,
		PixelHeight: t.pixelHeight,
	}, true
}

func (t fakeTerminal) SupportsKittyGraphics() (bool, error) {
	if t.kittySupportErr != nil {
		return false, t.kittySupportErr
	}
	if t.kittySupportKnown {
		return t.kittySupported, nil
	}
	return t.terminal, nil
}

const ppm1x1 = "P3\n1 1\n255\n255 0 0\n"

const ppm1x4 = "P3\n1 4\n255\n255 0 0\n0 255 0\n0 0 255\n255 255 255\n"

var errFakeWrite = errors.New("write failed")

type failingWriter struct{ calls int }

func (w *failingWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, errFakeWrite
}

var errFakeProbe = errors.New("probe failed")

func decodeKittyPixel(t *testing.T, output string) color.NRGBA {
	t.Helper()

	return color.NRGBAModel.Convert(decodeKittyImage(t, output).At(0, 0)).(color.NRGBA)
}

func decodeKittyImage(t *testing.T, output string) image.Image {
	t.Helper()

	payloadStart := strings.Index(output, ";")
	payloadEnd := strings.Index(output, "\x1b\\")
	if payloadStart < 0 || payloadEnd < 0 || payloadEnd <= payloadStart {
		t.Fatalf("invalid Kitty output: %q", output)
	}

	pngBytes, err := base64.StdEncoding.DecodeString(output[payloadStart+1 : payloadEnd])
	if err != nil {
		t.Fatalf("decode Kitty payload: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("decode PNG payload: %v", err)
	}
	return img
}
