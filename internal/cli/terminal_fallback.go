//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris && !illumos && !aix

package cli

import "os"

func terminalSize(file *os.File) (TerminalSize, bool) {
	return terminalCellSize(file)
}
