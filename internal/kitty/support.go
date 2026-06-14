package kitty

import (
	"bytes"
	"fmt"
)

const supportQueryPayload = "AAAA"

// SupportQuery returns the Kitty graphics support probe recommended by the
// protocol: a graphics query followed by a primary device attributes query.
func SupportQuery(id uint32) string {
	if id == 0 {
		id = 1
	}
	return fmt.Sprintf("%si=%d,s=1,v=1,a=q,t=d,f=24;%s%s\x1b[c", escapeStart, id, supportQueryPayload, escapeEnd)
}

// SupportResponseSeen reports whether data contains a Kitty graphics query
// response for id. Any graphics response means the terminal understood the
// graphics protocol; the query action does not store or display the image.
func SupportResponseSeen(data []byte, id uint32) bool {
	if id == 0 {
		return false
	}
	prefix := []byte(fmt.Sprintf("%si=%d;", escapeStart, id))
	offset := 0
	for {
		index := bytes.Index(data[offset:], prefix)
		if index < 0 {
			return false
		}
		index += offset
		responseStart := index + len(prefix)
		if bytes.Contains(data[responseStart:], []byte(escapeEnd)) {
			return true
		}
		offset = index + 1
	}
}

// PrimaryDeviceAttributesSeen reports whether data contains a DA1 terminal
// response. The Kitty protocol uses this as the sentinel after the graphics
// query: seeing DA1 without a graphics response means graphics are unsupported.
func PrimaryDeviceAttributesSeen(data []byte) bool {
	offset := 0
	for {
		index := bytes.Index(data[offset:], []byte("\x1b["))
		if index < 0 {
			return false
		}
		index += offset
		if csiFinalIsDeviceAttributes(data[index+2:]) {
			return true
		}
		offset = index + 1
	}
}

func csiFinalIsDeviceAttributes(data []byte) bool {
	for index, b := range data {
		if index >= 64 {
			return false
		}
		switch {
		case b >= 0x20 && b <= 0x3f:
			continue
		case b == 'c':
			return true
		case b >= 0x40 && b <= 0x7e:
			return false
		default:
			return false
		}
	}
	return false
}
