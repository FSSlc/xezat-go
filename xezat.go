// Package xezat is a Go port of xezat (https://github.com/fd00/xezat),
// a helper tool for daily packaging tasks with Cygport.
package xezat

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fatih/color"
)

// Version is the version of xezat this port follows.
const Version = "0.6.0"

//go:embed all:share
var assets embed.FS

var (
	dataDirOnce sync.Once
	dataDir     string
	// DataDirOverride, when set, takes precedence over every other lookup.
	DataDirOverride string
)

// DataDir returns the directory holding share/xezat (scripts, YAML files and templates).
//
// Lookup order:
//  1. DataDirOverride
//  2. $XEZAT_DATA_DIR
//  3. <dir of executable>/../share/xezat
//  4. the embedded copy, extracted once into the user cache directory
func DataDir() string {
	if DataDirOverride != "" {
		return DataDirOverride
	}
	dataDirOnce.Do(func() {
		dataDir = resolveDataDir()
	})
	return dataDir
}

func resolveDataDir() string {
	if d := os.Getenv("XEZAT_DATA_DIR"); d != "" {
		return absPath(d)
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		candidate := filepath.Join(filepath.Dir(exe), "..", "share", "xezat")
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return absPath(candidate)
		}
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	target := filepath.Join(base, "xezat", Version)
	if err := extractAssets(target); err != nil {
		fmt.Fprintf(os.Stderr, "xezat: cannot extract data files: %v\n", err)
	}
	return filepath.Join(target, "share", "xezat")
}

func extractAssets(target string) error {
	return fs.WalkDir(assets, "share", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := filepath.Join(target, filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := assets.ReadFile(path)
		if err != nil {
			return err
		}
		if cur, err := os.ReadFile(dst); err == nil && string(cur) == string(data) {
			return nil
		}
		return os.WriteFile(dst, data, 0o644)
	})
}

// RepositoryDir is DATA_DIR/repository.
func RepositoryDir() string { return filepath.Join(DataDir(), "repository") }

// TemplateDir is DATA_DIR/template.
func TemplateDir() string { return filepath.Join(DataDir(), "template") }

// ConfigFile is ~/.xezat/config.yml.
func ConfigFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "~"
	}
	return filepath.Join(home, ".xezat", "config.yml")
}

// Logger is the logging interface used throughout xezat.
type Logger interface {
	Debug(msg string)
	Info(msg string)
	Warn(msg string)
	Error(msg string)
}

// StdLogger mimics Ruby's Logger with the xezat formatter:
// "#{datetime}: [#{severity}] #{message}", ERROR in red and WARN in yellow.
type StdLogger struct {
	mu  sync.Mutex
	out io.Writer
}

// NewStdLogger creates a logger writing to w.
func NewStdLogger(w io.Writer) *StdLogger { return &StdLogger{out: w} }

func (l *StdLogger) write(severity, msg string, c *color.Color) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := fmt.Sprintf("%s: [%s] %s\n", time.Now().Format("2006-01-02 15:04:05 -0700"), severity, msg)
	if c != nil {
		line = c.Sprint(line)
	}
	_, _ = io.WriteString(l.out, line)
}

func (l *StdLogger) Debug(msg string) { l.write("DEBUG", msg, nil) }
func (l *StdLogger) Info(msg string)  { l.write("INFO", msg, nil) }
func (l *StdLogger) Warn(msg string)  { l.write("WARN", msg, color.New(color.FgYellow)) }
func (l *StdLogger) Error(msg string) { l.write("ERROR", msg, color.New(color.FgRed)) }

// NullLogger discards everything.
type NullLogger struct{}

func (NullLogger) Debug(string) {}
func (NullLogger) Info(string)  {}
func (NullLogger) Warn(string)  {}
func (NullLogger) Error(string) {}

// Log is the global logger (Xezat.logger).
var Log Logger = NewStdLogger(os.Stdout)

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}
