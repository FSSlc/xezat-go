// Package fsutil holds small file helpers mirroring the Ruby APIs xezat used
// (Find.find, File.join, File.atomic_write, FileTest.*).
package fsutil

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/fd00/xezat-go/internal/cygpath"
	"github.com/natefinch/atomic"
)

// Find walks root like Ruby's Find.find: root first, then every entry
// below it in lexical order, without following symlinked directories.
// fn returns false to stop the walk early.
//
// On Cygwin the paths handed to fn keep the style of root: a POSIX root
// yields POSIX paths even though the walk happens on the Windows side.
func Find(root string, fn func(path string) bool) error {
	native := cygpath.Native(root)
	if _, err := os.Lstat(native); err != nil {
		return err
	}
	stop := fs.SkipAll
	err := filepath.WalkDir(native, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == native {
				return err
			}
			return nil // like Find.find, ignore unreadable entries
		}
		if !fn(filepath.ToSlash(cygpath.MapBack(root, native, path))) {
			return stop
		}
		return nil
	})
	return err
}

// FindAll returns every path Find visits.
func FindAll(root string) ([]string, error) {
	var paths []string
	err := Find(root, func(p string) bool {
		paths = append(paths, p)
		return true
	})
	return paths, err
}

// Join joins path elements the way Ruby's File.join does: one separator
// between elements, without cleaning "." or "..".
func Join(elems ...string) string {
	var b strings.Builder
	for i, e := range elems {
		if i == 0 {
			b.WriteString(e)
			continue
		}
		cur := b.String()
		switch {
		case strings.HasSuffix(cur, "/") && strings.HasPrefix(e, "/"):
			b.WriteString(strings.TrimLeft(e, "/"))
			if strings.TrimLeft(e, "/") == "" && !strings.HasSuffix(b.String(), "/") {
				b.WriteString("/")
			}
		case strings.HasSuffix(cur, "/") || strings.HasPrefix(e, "/"):
			b.WriteString(e)
		default:
			b.WriteString("/")
			b.WriteString(e)
		}
	}
	return b.String()
}

// ExpandPath is File.expand_path: an absolute, cleaned path. POSIX paths
// stay POSIX on Cygwin (filepath.Abs would turn /usr/src into C:\usr\src).
func ExpandPath(p string) string {
	if cygpath.Active() != nil && strings.HasPrefix(strings.ReplaceAll(p, `\`, "/"), "/") && !cygpath.IsNative(p) {
		return path.Clean(strings.ReplaceAll(p, `\`, "/"))
	}
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			p = home + p[1:]
		}
	}
	a, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return a
}

// AtomicWrite writes data to path atomically (File.atomic_write).
func AtomicWrite(path string, data []byte) error {
	return atomic.WriteFile(cygpath.Native(path), bytes.NewReader(data))
}

// ReadFile is os.ReadFile through the Cygwin path layer.
func ReadFile(path string) ([]byte, error) { return os.ReadFile(cygpath.Native(path)) }

// Open is os.Open through the Cygwin path layer.
func Open(path string) (*os.File, error) { return os.Open(cygpath.Native(path)) }

// Stat is os.Stat through the Cygwin path layer.
func Stat(path string) (os.FileInfo, error) { return os.Stat(cygpath.Native(path)) }

// ReadDir is os.ReadDir through the Cygwin path layer.
func ReadDir(path string) ([]os.DirEntry, error) { return os.ReadDir(cygpath.Native(path)) }

// MkdirAll is os.MkdirAll through the Cygwin path layer.
func MkdirAll(path string, perm os.FileMode) error {
	return os.MkdirAll(cygpath.Native(path), perm)
}

// Glob is filepath.Glob through the Cygwin path layer. Matches keep the
// style of the pattern's directory, and come back sorted.
func Glob(pattern string) ([]string, error) {
	dir, file := filepath.Split(pattern)
	dir = strings.TrimRight(dir, `/\`)
	if dir == "" && strings.HasPrefix(pattern, "/") {
		dir = "/"
	}
	native := cygpath.Native(dir)
	matches, err := filepath.Glob(filepath.Join(native, file))
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return matches, nil
	}
	out := make([]string, len(matches))
	for i, m := range matches {
		out[i] = cygpath.MapBack(dir, native, m)
	}
	return out, nil
}

// AtomicAppend appends data to path atomically (File.atomic_open(path, 'a')).
func AtomicAppend(path string, data []byte) error {
	cur, err := ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return AtomicWrite(path, append(cur, data...))
}

// Exists is File.exist?.
func Exists(path string) bool {
	_, err := Stat(path)
	return err == nil
}

// IsDir is File.directory?.
func IsDir(path string) bool {
	st, err := Stat(path)
	return err == nil && st.IsDir()
}

// Readable is FileTest.readable?.
func Readable(path string) bool {
	f, err := Open(path)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// Writable is FileTest.writable? (the file is opened for writing, never truncated).
func Writable(path string) bool {
	f, err := os.OpenFile(cygpath.Native(path), os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// Empty is FileTest.empty? (exists and has zero size).
func Empty(path string) bool {
	st, err := Stat(path)
	return err == nil && st.Size() == 0
}

// EachLine calls fn for every line of path, newline included (File.foreach).
// fn returns false to stop early.
func EachLine(path string, fn func(line string) bool) error {
	f, err := Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadString('\n')
		if line != "" {
			if !fn(line) {
				return nil
			}
		}
		if err != nil {
			return nil
		}
	}
}

// Scrub replaces invalid UTF-8 sequences like String#scrub.
func Scrub(s string) string {
	return strings.ToValidUTF8(s, "\uFFFD")
}
