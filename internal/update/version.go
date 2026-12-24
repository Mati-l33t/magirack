// Package update finds new releases and installs them.
//
// The app itself runs without the right to replace its own program. It only
// leaves a request, and a separate service that runs as root installs the
// newest release after checking its signature.
package update

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// Version is a release number such as 1.4.0.
type Version [3]int

var versionPattern = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

// ParseVersion accepts "1.4.0" and "v1.4.0".
func ParseVersion(text string) (Version, error) {
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return Version{}, fmt.Errorf("%q is not a release number", text)
	}
	var version Version
	for index := range version {
		version[index], _ = strconv.Atoi(match[index+1])
	}
	return version, nil
}

func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}

func (v Version) NewerThan(other Version) bool {
	return slices.Compare(v[:], other[:]) > 0
}
