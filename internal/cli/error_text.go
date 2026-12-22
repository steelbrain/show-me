package cli

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrorText returns the message of err with control characters escaped. Messages
// can contain file names, which could otherwise send commands to the terminal.
func ErrorText(err error) string {
	message := err.Error()
	var out strings.Builder
	for len(message) > 0 {
		r, size := utf8.DecodeRuneInString(message)
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&out, `\x%02x`, message[0])
		case strconv.IsPrint(r):
			out.WriteRune(r)
		default:
			quoted := strconv.QuoteRune(r)
			out.WriteString(quoted[1 : len(quoted)-1])
		}
		message = message[size:]
	}
	return out.String()
}
