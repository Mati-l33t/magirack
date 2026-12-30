package bounds

import (
	"errors"
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	type entry struct{ Name string }
	many := strings.Repeat("{},", mostParts)
	for name, test := range map[string]struct {
		data string
		want error
	}{
		"few":       {`[{"name":"a"},{}]`, nil},
		"many":      {"[" + many + "{}]", ErrParts},
		"many null": {"[" + strings.Repeat("null,", mostParts) + "null]", ErrParts},
		"in a text": {`[{"name":"\"` + many + `"}]`, nil},
	} {
		var entries []entry
		if err := Decode([]byte(test.data), &entries); !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
}
