package kitty

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

const (
	escapeStart     = "\x1b_G"
	escapeEnd       = "\x1b\\"
	maxEncodedChunk = 4096
)

// Placement describes how the terminal should place the image.
type Placement struct {
	Columns      int
	Rows         int
	NoCursorMove bool
}

// WritePNG writes a Kitty graphics protocol command that transmits and displays
// PNG data at the current cursor position.
func WritePNG(w io.Writer, pngData []byte, placement Placement) error {
	if len(pngData) == 0 {
		return errors.New("png payload is empty")
	}

	encoded := base64.StdEncoding.EncodeToString(pngData)
	if len(encoded) <= maxEncodedChunk {
		_, err := writeChunk(w, firstControl(placement, false), encoded)
		return err
	}

	for offset := 0; offset < len(encoded); offset += maxEncodedChunk {
		end := min(offset+maxEncodedChunk, len(encoded))
		more := end < len(encoded)
		control := fmt.Sprintf("m=%d", boolInt(more))
		if offset == 0 {
			control = firstControl(placement, true)
		}
		if _, err := writeChunk(w, control, encoded[offset:end]); err != nil {
			return err
		}
	}

	return nil
}

func firstControl(placement Placement, chunked bool) string {
	control := "a=T,f=100,t=d"
	if placement.Columns > 0 {
		control += fmt.Sprintf(",c=%d", placement.Columns)
	}
	if placement.Rows > 0 {
		control += fmt.Sprintf(",r=%d", placement.Rows)
	}
	if placement.NoCursorMove {
		control += ",C=1"
	}
	if chunked {
		control += ",m=1"
	}
	return control
}

func writeChunk(w io.Writer, control string, payload string) (int, error) {
	return fmt.Fprintf(w, "%s%s;%s%s", escapeStart, control, payload, escapeEnd)
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
