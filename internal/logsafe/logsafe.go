// Package logsafe keeps a value from the request on one line.
//
// Every refusal and every failed request writes one log line, and fail2ban
// reads those lines. A newline in a path, a method or a header would start a
// line of its own, and the reader would act on whatever address the attacker
// wrote there.
package logsafe

import "strings"

// maxLength caps one value, so a long path cannot fill the ring buffer.
const maxLength = 200

// Line flattens a request value onto one line and caps its length.
func Line(value string) string {
	flattened := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}

		return r
	}, value)

	if len(flattened) > maxLength {
		return flattened[:maxLength] + "…"
	}

	return flattened
}
