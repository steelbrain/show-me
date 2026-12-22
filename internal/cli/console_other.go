//go:build !windows

package cli

import "os"

// EnableEscapeSequences does nothing: only Windows consoles need it.
func EnableEscapeSequences(*os.File) (restore func()) {
	return func() {}
}
