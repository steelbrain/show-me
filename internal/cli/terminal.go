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
	if !insideTerminalMultiplexer() && terminalEnvironmentSupportsKittyGraphics() {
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

// insideTerminalMultiplexer reports whether a multiplexer sits between show-me
// and the outer terminal. Multiplexers pass on the outer terminal's environment
// but can drop its graphics commands, so only a probe gives a reliable answer.
func insideTerminalMultiplexer() bool {
	for _, name := range []string{"TMUX", "STY", "ZELLIJ"} {
		if os.Getenv(name) != "" {
			return true
		}
	}
	return false
}

// terminalEnvironmentSupportsKittyGraphics reports whether the environment
// identifies a supported terminal. The variables naming the terminal itself come
// first, because a terminal started from another one inherits the rest.
func terminalEnvironmentSupportsKittyGraphics() bool {
	if isKittyGraphicsTerminal(os.Getenv("TERM")) {
		return true
	}
	if program := os.Getenv("TERM_PROGRAM"); program != "" {
		return isKittyGraphicsTerminal(program)
	}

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

	return false
}

func isKittyGraphicsTerminal(name string) bool {
	name = strings.ToLower(name)
	for _, supported := range []string{"kitty", "wezterm", "ghostty"} {
		if strings.Contains(name, supported) {
			return true
		}
	}
	return false
}
