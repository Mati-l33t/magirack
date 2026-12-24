package registry

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// full matches tags that stand for one exact version, such as "v2.21.3-alpine".
// Shorter ones, such as "14" or "2.21", move on with every small update.
var full = regexp.MustCompile(`^(v?)(\d+(?:\.\d+){2,3})(-[a-z]+)?$`)

type version struct {
	prefix, ending string
	numbers        []int
}

func parseVersion(tag string) (version, bool) {
	match := full.FindStringSubmatch(tag)
	if match == nil {
		return version{}, false
	}
	result := version{prefix: match[1], ending: match[3]}
	for part := range strings.SplitSeq(match[2], ".") {
		number, err := strconv.Atoi(part)
		if err != nil {
			return version{}, false
		}
		result.numbers = append(result.numbers, number)
	}
	return result, true
}

// IsVersion tells whether a tag stands for one exact version.
func IsVersion(tag string) bool {
	return full.MatchString(tag)
}

// Newest returns the highest version that is written like the given tag, or an
// empty text when there is nothing higher.
func Newest(tag string, tags []string) string {
	highest, valid := parseVersion(tag)
	if !valid {
		return ""
	}
	newest := ""
	for _, other := range tags {
		candidate, valid := parseVersion(other)
		if valid && candidate.prefix == highest.prefix && candidate.ending == highest.ending &&
			len(candidate.numbers) == len(highest.numbers) && slices.Compare(candidate.numbers, highest.numbers) > 0 {
			newest, highest = other, candidate
		}
	}
	return newest
}

// Versions returns the tags that stand for a finished version, the highest first.
func Versions(tags []string) []string {
	var list []string
	for _, tag := range tags {
		if parsed, valid := parseVersion(tag); valid && parsed.ending == "" {
			list = append(list, tag)
		}
	}
	slices.SortFunc(list, func(a, b string) int {
		first, _ := parseVersion(a)
		second, _ := parseVersion(b)
		return cmp.Or(slices.Compare(second.numbers, first.numbers), strings.Compare(a, b))
	})
	return list
}

const (
	labelVersion = "org.opencontainers.image.version"
	labelBase    = "org.opencontainers.image.ref.name"
	labelSource  = "org.opencontainers.image.source"
	labelOld     = "org.label-schema.version"
)

var (
	digit = regexp.MustCompile(`\d`)
	// commit matches the ID of a change instead of a version.
	commit = regexp.MustCompile(`^(sha-)?[0-9a-f]{7,40}$`)
	// day matches versions that are a date, such as "20261224".
	day = regexp.MustCompile(`^20\d\d[01]\d[0-3]\d$`)
	// release matches the versions of Ubuntu.
	release = regexp.MustCompile(`^\d\d\.\d\d$`)
	// build is what LinuxServer.io adds to the version of an app: the version of
	// a library or of Ubuntu, and a number that goes up every week.
	build = regexp.MustCompile(`(_v[\d.]+)?(ubu\d+)?-ls\d+$`)
)

// VersionOf reads the version out of the labels of an image. It is empty when
// they do not tell it.
func VersionOf(labels map[string]string) string {
	text := strings.TrimSpace(cmp.Or(labels[labelVersion], labels[labelOld]))
	switch {
	case !digit.MatchString(text), len(text) > 60, commit.MatchString(text) && !day.MatchString(text):
		// Many projects only write the name of the tag here, such as "latest".
		return ""
	case labels[labelBase] == "ubuntu" && release.MatchString(text):
		// It comes from the image that this one is built upon.
		return ""
	}
	return Clean(build.ReplaceAllString(text, ""))
}

// Clean turns a tag such as "v1.2.3" into the plain version.
func Clean(tag string) string {
	if len(tag) > 1 && tag[0] == 'v' && tag[1] >= '0' && tag[1] <= '9' {
		return tag[1:]
	}
	return tag
}

var github = regexp.MustCompile(`^https://github\.com/([\w.-]+/[\w.-]+?)(?:\.git)?/?$`)

// NotesOf returns the page with the changes of each version, or an empty text.
func NotesOf(labels map[string]string) string {
	if match := github.FindStringSubmatch(labels[labelSource]); match != nil {
		return "https://github.com/" + match[1] + "/releases"
	}
	return ""
}
