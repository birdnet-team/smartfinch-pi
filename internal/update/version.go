package update

import (
	"regexp"
	"strconv"
	"strings"
)

// Release versions are the tags of the release workflow (F-71): v1.2.3,
// pre-releases v1.2.3-rc1. Development builds report "dev" or the output of
// "git describe --always --dirty" (v0.1.0-3-g562bbaa, 562bbaa-dirty).

type semver struct {
	major, minor, patch int
	pre                 []string // dot-separated pre-release identifiers
}

var (
	semverRe = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z.-]+))?$`)
	// git describe appends "-<commits>-g<hash>" and "-dirty".
	describeRe = regexp.MustCompile(`(?:-[0-9]+-g[0-9a-f]+)?(?:-dirty)?$`)
)

func parseVersion(v string) (semver, bool) {
	m := semverRe.FindStringSubmatch(v)
	if m == nil {
		return semver{}, false
	}
	var s semver
	s.major, _ = strconv.Atoi(m[1])
	s.minor, _ = strconv.Atoi(m[2])
	s.patch, _ = strconv.Atoi(m[3])
	if m[4] != "" {
		s.pre = strings.Split(m[4], ".")
		for _, id := range s.pre {
			if id == "" {
				return semver{}, false
			}
		}
	}
	return s, true
}

// IsRelease reports whether v is a release tag, not a development build.
func IsRelease(v string) bool {
	if _, ok := parseVersion(v); !ok {
		return false
	}
	return describeRe.FindString(v) == ""
}

// isStable reports whether v is a release without pre-release part.
func isStable(v string) bool {
	s, ok := parseVersion(v)
	return ok && len(s.pre) == 0
}

// Newer reports whether candidate is a newer release than current. A
// development build is never "up to date": any release counts as newer, so
// the device can be brought back onto a release.
func Newer(candidate, current string) bool {
	c, ok := parseVersion(candidate)
	if !ok {
		return false
	}
	if !IsRelease(current) {
		return candidate != current
	}
	cur, _ := parseVersion(current)
	return compare(c, cur) > 0
}

// compare orders versions by semantic-versioning precedence.
func compare(a, b semver) int {
	for _, d := range []int{a.major - b.major, a.minor - b.minor, a.patch - b.patch} {
		if d != 0 {
			return sign(d)
		}
	}
	// A release outranks its pre-releases.
	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1
	case len(b.pre) == 0:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		if d := compareIdentifier(a.pre[i], b.pre[i]); d != 0 {
			return d
		}
	}
	return sign(len(a.pre) - len(b.pre))
}

// compareIdentifier: numeric identifiers compare numerically and rank below
// alphanumeric ones, which compare in ASCII order.
func compareIdentifier(a, b string) int {
	an, aErr := strconv.Atoi(a)
	bn, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return sign(an - bn)
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func sign(d int) int {
	switch {
	case d > 0:
		return 1
	case d < 0:
		return -1
	}
	return 0
}
