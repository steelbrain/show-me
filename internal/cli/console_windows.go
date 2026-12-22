package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

// EnableEscapeSequences makes a Windows console interpret escape sequences
// instead of printing them, and returns a function that restores its old mode.
// It does nothing when file is not a console.
func EnableEscapeSequences(file *os.File) (restore func()) {
	handle := windows.Handle(file.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return func() {}
	}
	wanted := mode | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if wanted == mode || windows.SetConsoleMode(handle, wanted) != nil {
		return func() {}
	}
	return func() { _ = windows.SetConsoleMode(handle, mode) }
}
