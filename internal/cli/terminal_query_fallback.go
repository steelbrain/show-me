//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris && !illumos && !aix

package cli

import (
	"os"
)

func queryKittySupport(output *os.File) (bool, error) {
	if output == nil {
		return false, nil
	}
	return false, nil
}
