package cli

import (
	"os"

	"golang.org/x/term"
)

func terminalCellSize(file *os.File) (TerminalSize, bool) {
	columns, rows, err := term.GetSize(int(file.Fd()))
	if err != nil {
		return TerminalSize{}, false
	}
	return TerminalSize{Columns: columns, Rows: rows}, true
}
