package logbook

import "strings"

// What a device may send, so that a broken or hostile one cannot fill the disk.
// The programs of MagiRack send less than this.
const (
	longestText   = 2000
	longestSource = 80
	mostAtOnce    = 3000
	// cleanAfter is how many new lines do not wait for the next cleaning.
	cleanAfter = 20_000
)

// newest leaves out the first lines when there are too many.
func newest[T any](lines []T) []T {
	return lines[max(0, len(lines)-mostAtOnce):]
}

// cut shortens a text without leaving half a character at its end.
func cut(text string, longest int) string {
	if len(text) <= longest {
		return text
	}
	return strings.ToValidUTF8(text[:longest], "")
}
