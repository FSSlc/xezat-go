package xezat

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var versionHeader = regexp.MustCompile(`^----- version (.+) -----$`)

// ChangelogEntry is one version of the README's "Port Notes".
type ChangelogEntry struct {
	Version string
	Log     string
}

// Cygchangelog holds the "Port Notes:" section of a Cygwin README.
type Cygchangelog struct {
	logs map[string]string
}

// NewCygchangelog parses README contents ("" for an empty changelog).
func NewCygchangelog(str string) (*Cygchangelog, error) {
	c := &Cygchangelog{}
	var version *string
	started := false
	logs := map[string]string{}
	for _, line := range strings.SplitAfter(str, "\n") {
		if line == "" {
			continue
		}
		line = strings.TrimRight(line, " \t\r\n\f\v\x00")
		if line == "Port Notes:" {
			started = true
			logs = map[string]string{}
			continue
		}
		if !started {
			continue
		}
		if m := versionHeader.FindStringSubmatch(line); m != nil {
			v := m[1]
			version = &v
			continue
		}
		if line == "" {
			continue
		}
		if version == nil {
			return nil, fmt.Errorf("%w: Version missing", ErrReadmeSyntax)
		}
		if cur, ok := logs[*version]; ok {
			logs[*version] = cur + "\n" + line
		} else {
			logs[*version] = line
		}
	}
	c.logs = logs
	return c, nil
}

// Get returns the log of version.
func (c *Cygchangelog) Get(version string) (string, bool) {
	v, ok := c.logs[version]
	return v, ok
}

// Set sets the log of version.
func (c *Cygchangelog) Set(version, log string) { c.logs[version] = log }

// Has reports whether version has a log.
func (c *Cygchangelog) Has(version string) bool {
	_, ok := c.logs[version]
	return ok
}

// Len returns the number of versions.
func (c *Cygchangelog) Len() int { return len(c.logs) }

// Entries returns the logs, newest version first.
func (c *Cygchangelog) Entries() []ChangelogEntry {
	entries := make([]ChangelogEntry, 0, len(c.logs))
	for v, l := range c.logs {
		entries = append(entries, ChangelogEntry{Version: v, Log: l})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, errA := NewCygversion(entries[i].Version)
		b, errB := NewCygversion(entries[j].Version)
		if errA != nil || errB != nil {
			return entries[i].Version > entries[j].Version
		}
		return a.Compare(b) > 0
	})
	return entries
}
