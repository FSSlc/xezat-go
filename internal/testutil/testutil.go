// Package testutil provides helpers shared by the tests (the port of
// spec_helper.rb and RSpec's spy logger).
package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/fd00/xezat-go"
)

// RepoRoot returns the root of this module.
func RepoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// CygclassDir is the cygport cygclass directory used by the specs.
func CygclassDir() string {
	return filepath.Join(RepoRoot(), "testdata", "cygport", "cygclass")
}

// Setup points xezat at the repository's share/xezat and silences the log,
// like spec_helper.rb. Call it from TestMain.
func Setup() {
	xezat.DataDirOverride = filepath.Join(RepoRoot(), "share", "xezat")
	xezat.Log = xezat.NullLogger{}
}

// Run is a TestMain body.
func Run(m *testing.M) {
	Setup()
	os.Exit(m.Run())
}

// Call is one logged message.
type Call struct {
	Level string
	Msg   string
}

// Spy is a logger recording every call (RSpec `spy`).
type Spy struct {
	mu    sync.Mutex
	Calls []Call
}

func (s *Spy) add(level, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Calls = append(s.Calls, Call{level, msg})
}

func (s *Spy) Debug(m string) { s.add("debug", m) }
func (s *Spy) Info(m string)  { s.add("info", m) }
func (s *Spy) Warn(m string)  { s.add("warn", m) }
func (s *Spy) Error(m string) { s.add("error", m) }

// Count returns how many times level was logged.
func (s *Spy) Count(level string) int {
	n := 0
	for _, c := range s.Calls {
		if c.Level == level {
			n++
		}
	}
	return n
}

// CountMsg returns how many times level was logged with msg.
func (s *Spy) CountMsg(level, msg string) int {
	n := 0
	for _, c := range s.Calls {
		if c.Level == level && c.Msg == msg {
			n++
		}
	}
	return n
}

// UseSpy installs a spy logger for the duration of the test.
func UseSpy(t *testing.T) *Spy {
	t.Helper()
	spy := &Spy{}
	prev := xezat.Log
	xezat.Log = spy
	t.Cleanup(func() { xezat.Log = prev })
	return spy
}

// Touch creates an empty file (and its parent directories).
func Touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

// Write writes content to path (and creates parent directories).
func Write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Puts writes s followed by a newline, like IO#puts.
func Puts(t *testing.T, path, s string) {
	t.Helper()
	Write(t, path, s+"\n")
}
