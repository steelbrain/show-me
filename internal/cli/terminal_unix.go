//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris || illumos || aix

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

func terminalSize(file *os.File) (TerminalSize, bool) {
	ws, err := unix.IoctlGetWinsize(int(file.Fd()), unix.TIOCGWINSZ)
	if err == nil && ws.Col > 0 && ws.Row > 0 {
		return TerminalSize{
			Columns:     int(ws.Col),
			Rows:        int(ws.Row),
			PixelWidth:  int(ws.Xpixel),
			PixelHeight: int(ws.Ypixel),
		}, true
	}

	return terminalCellSize(file)
}
