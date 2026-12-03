package xezat

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/fd00/xezat-go/internal/gemversion"
)

var (
	cygversionRe = regexp.MustCompile(`^(.+)-(.+)`)
	digitsRe     = regexp.MustCompile(`\d+`)
	tokenRe      = regexp.MustCompile(`\d+|\D+`)
	allDigitsRe  = regexp.MustCompile(`^\d+$`)
)

// Cygversion is a Cygwin "version-release" string.
type Cygversion struct {
	Version  string
	Revision int
	Release  string
}

// NewCygversion parses "1.2.3+git20191001-4".
func NewCygversion(s string) (*Cygversion, error) {
	m := cygversionRe.FindStringSubmatch(s)
	if m == nil {
		return nil, fmt.Errorf("%w: invalid version %q", ErrArgument, s)
	}
	split := strings.Split(m[1], "+")
	c := &Cygversion{Version: strings.ReplaceAll(split[0], "_", "."), Revision: -1, Release: m[2]}
	// A snapshot (1.11+svn58, 1.0+git20251223) comes after its base version
	if len(split) >= 2 {
		d := digitsRe.FindString(split[1])
		if d == "" {
			return nil, fmt.Errorf("%w: invalid revision in %q", ErrArgument, s)
		}
		c.Revision, _ = strconv.Atoi(d)
	}
	return c, nil
}

// MustCygversion is NewCygversion that panics on error.
func MustCygversion(s string) *Cygversion {
	c, err := NewCygversion(s)
	if err != nil {
		panic(err)
	}
	return c
}

// ToA returns [version, revision, release].
func (c *Cygversion) ToA() (string, int, string) { return c.Version, c.Revision, c.Release }

type releaseToken struct {
	numeric bool
	n       int
	s       string
}

// releaseKey compares releases naturally so that 1bl10 comes after 1bl9.
func (c *Cygversion) releaseKey() []releaseToken {
	var key []releaseToken
	for _, t := range tokenRe.FindAllString(c.Release, -1) {
		if allDigitsRe.MatchString(t) {
			n, _ := strconv.Atoi(t)
			key = append(key, releaseToken{numeric: true, n: n})
		} else {
			key = append(key, releaseToken{s: t})
		}
	}
	return key
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func compareReleaseKeys(a, b []releaseToken) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		x, y := a[i], b[i]
		if x.numeric != y.numeric { // [0, n] sorts before [1, s]
			if x.numeric {
				return -1
			}
			return 1
		}
		var r int
		if x.numeric {
			r = compareInt(x.n, y.n)
		} else {
			r = strings.Compare(x.s, y.s)
		}
		if r != 0 {
			return r
		}
	}
	return compareInt(len(a), len(b))
}

// Compare returns -1, 0 or 1 (Cygversion#<=>).
func (c *Cygversion) Compare(o *Cygversion) int {
	gv1, err1 := gemversion.New(c.Version)
	gv2, err2 := gemversion.New(o.Version)
	if err1 == nil && err2 == nil {
		if r := gv1.Compare(gv2); r != 0 {
			return r
		}
		if r := compareInt(c.Revision, o.Revision); r != 0 {
			return r
		}
		return compareReleaseKeys(c.releaseKey(), o.releaseKey())
	}
	// Version strings Gem::Version rejects are compared as plain strings.
	if r := strings.Compare(c.Version, o.Version); r != 0 {
		return r
	}
	if r := compareInt(c.Revision, o.Revision); r != 0 {
		return r
	}
	if err1 != nil && err2 != nil {
		return compareReleaseKeys(c.releaseKey(), o.releaseKey())
	}
	return strings.Compare(c.Release, o.Release) // to_a fallback
}
