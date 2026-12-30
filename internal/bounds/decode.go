package bounds

import (
	"encoding/json"
	"errors"
)

// mostParts is many times more than the largest answer of a real device. A
// device that was broken into could write "{}" millions of times in a few
// megabytes, and every one of them takes a hundred times as much memory.
const mostParts = 300_000

// ErrParts is returned for an answer that is not from a device that works.
var ErrParts = errors.New("the answer has too many parts")

// Decode reads the JSON that a device has sent.
func Decode(data []byte, target any) error {
	if !fewParts(data) {
		return ErrParts
	}
	return json.Unmarshal(data, target)
}

func fewParts(data []byte) bool {
	parts, quoted := 0, false
	for index := 0; index < len(data); index++ {
		switch data[index] {
		case '\\':
			index++
		case '"':
			quoted = !quoted
		case '{', '[', ',':
			if !quoted {
				parts++
			}
		}
	}
	return parts <= mostParts
}
