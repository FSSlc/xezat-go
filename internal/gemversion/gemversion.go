// Package gemversion implements RubyGems' Gem::Version parsing and ordering,
// which xezat relies on to sort Cygwin versions.
package gemversion

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

var (
	pattern  = regexp.MustCompile(`^\s*([0-9]+(?:\.[0-9a-zA-Z]+)*(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?)?\s*$`)
	segments = regexp.MustCompile(`(?i)[0-9]+|[a-z]+`)
	digits   = regexp.MustCompile(`^\d+$`)
)

// segment is either a number (num != nil) or a string.
type segment struct {
	num *big.Int
	str string
}

func (s segment) isNum() bool { return s.num != nil }

func (s segment) isZero() bool { return s.num != nil && s.num.Sign() == 0 }

// Version is a parsed Gem::Version.
type Version struct {
	version   string
	canonical []segment
}

// Correct reports whether s is a valid Gem::Version string.
func Correct(s string) bool { return pattern.MatchString(s) }

// New parses s like Gem::Version.new; it fails where Ruby raises ArgumentError.
func New(s string) (*Version, error) {
	if !Correct(s) {
		return nil, fmt.Errorf("Malformed version number string %s", s)
	}
	v := strings.TrimSpace(s)
	if v == "" {
		v = "0"
	}
	v = strings.ReplaceAll(v, "-", ".pre.")
	return &Version{version: v, canonical: canonicalize(v)}, nil
}

func split(v string) []segment {
	var segs []segment
	for _, m := range segments.FindAllString(v, -1) {
		if digits.MatchString(m) {
			n := new(big.Int)
			n.SetString(m, 10)
			segs = append(segs, segment{num: n})
		} else {
			segs = append(segs, segment{str: m})
		}
	}
	return segs
}

func dropTrailingZeros(segs []segment) []segment {
	end := len(segs)
	for end > 0 && segs[end-1].isZero() {
		end--
	}
	return segs[:end]
}

func canonicalize(v string) []segment {
	segs := split(v)
	stringStart := len(segs)
	for i, s := range segs {
		if !s.isNum() {
			stringStart = i
			break
		}
	}
	numeric := dropTrailingZeros(append([]segment{}, segs[:stringStart]...))
	str := dropTrailingZeros(append([]segment{}, segs[stringStart:]...))
	return append(numeric, str...)
}

func equal(a, b segment) bool {
	if a.isNum() != b.isNum() {
		return false
	}
	if a.isNum() {
		return a.num.Cmp(b.num) == 0
	}
	return a.str == b.str
}

var zero = segment{num: big.NewInt(0)}

// Compare returns -1, 0 or 1 like Gem::Version#<=>.
func (v *Version) Compare(o *Version) int {
	if v.version == o.version {
		return 0
	}
	l, r := v.canonical, o.canonical
	limit := len(l)
	if len(r) > limit {
		limit = len(r)
	}
	for i := 0; i < limit; i++ {
		lhs, rhs := zero, zero
		if i < len(l) {
			lhs = l[i]
		}
		if i < len(r) {
			rhs = r[i]
		}
		if equal(lhs, rhs) {
			continue
		}
		if !lhs.isNum() && rhs.isNum() {
			return -1
		}
		if lhs.isNum() && !rhs.isNum() {
			return 1
		}
		if lhs.isNum() {
			return lhs.num.Cmp(rhs.num)
		}
		return strings.Compare(lhs.str, rhs.str)
	}
	return 0
}

// String returns the original (normalized) version.
func (v *Version) String() string { return v.version }
