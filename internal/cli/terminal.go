package cli

import (
	"os"
	"strings"

	"golang.org/x/term"
)

// TerminalSize describes the current terminal in cells and, when available,
// pixels.
type TerminalSize struct {
	Columns     int
	Rows        int
	PixelWidth  int
	PixelHeight int
}

// Terminal exposes the terminal properties the CLI needs.
type Terminal interface {
	IsTerminal() bool
	Size() (TerminalSize, bool)
	SupportsKittyGraphics() (bool, error)
}

type osTerminal struct {
	file *os.File
}

type noTerminal struct{}

// NewTerminal returns a Terminal backed by a file descriptor.
func NewTerminal(file *os.File) Terminal {
	return osTerminal{file: file}
}

func (t osTerminal) IsTerminal() bool {
	if t.file == nil {
		return false
	}
	return term.IsTerminal(int(t.file.Fd()))
}

func (t osTerminal) Size() (TerminalSize, bool) {
	if t.file == nil {
		return TerminalSize{}, false
	}
	return terminalSize(t.file)
}

func (t osTerminal) SupportsKittyGraphics() (bool, error) {
	if t.file == nil {
		return false, nil
	}
	if terminalEnvironmentSupportsKittyGraphics() {
		return true, nil
	}
	return queryKittySupport(t.file)
}

func (noTerminal) IsTerminal() bool {
	return false
}

func (noTerminal) Size() (TerminalSize, bool) {
	return TerminalSize{}, false
}

func (noTerminal) SupportsKittyGraphics() (bool, error) {
	return false, nil
}

func terminalEnvironmentSupportsKittyGraphics() bool {
	for _, name := range []string{
		"KITTY_WINDOW_ID",
		"WEZTERM_EXECUTABLE",
		"GHOSTTY_RESOURCES_DIR",
		"GHOSTTY_BIN_DIR",
	} {
		if os.Getenv(name) != "" {
			return true
		}
	}

	for _, value := range []string{os.Getenv("TERM_PROGRAM"), os.Getenv("TERM")} {
		switch normalizedTerminalName(value) {
		case "kitty", "wezterm", "ghostty":
			return true
		}
	}

	return false
}

func normalizedTerminalName(value string) string {
	value = strings.ToLower(value)
	switch {
	case strings.Contains(value, "kitty"):
		return "kitty"
	case strings.Contains(value, "wezterm"):
		return "wezterm"
	case strings.Contains(value, "ghostty"):
		return "ghostty"
	default:
		return value
	}
}
