// Package fileutils mirrors the parts of Ruby's FileUtils used by xezat,
// including the noop (dry run) and verbose options.
package fileutils

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/fd00/xezat-go/internal/cygpath"
)

// Opts are FileUtils' noop/verbose options.
type Opts struct {
	Noop    bool
	Verbose bool
	Out     io.Writer // verbose output, stderr by default
}

func (o Opts) log(format string, args ...any) {
	if !o.Verbose {
		return
	}
	w := o.Out
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprintf(w, format+"\n", args...)
}

// MkdirP is FileUtils.mkdir_p.
func MkdirP(dir string, o Opts) error {
	o.log("mkdir -p %s", dir)
	if o.Noop {
		return nil
	}
	return os.MkdirAll(cygpath.Native(dir), 0o755)
}

func copyFile(src, dst string) error {
	in, err := os.Open(cygpath.Native(src))
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(cygpath.Native(dst), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, st.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func target(src, dst string) string {
	if st, err := os.Stat(cygpath.Native(dst)); err == nil && st.IsDir() {
		return filepath.Join(dst, filepath.Base(src))
	}
	return dst
}

// Cp is FileUtils.cp (dst may be a directory).
func Cp(src, dst string, o Opts) error {
	o.log("cp %s %s", src, dst)
	if o.Noop {
		return nil
	}
	return copyFile(src, target(src, dst))
}

// CpR is FileUtils.cp_r.
func CpR(src, dst string, o Opts) error {
	o.log("cp -r %s %s", src, dst)
	if o.Noop {
		return nil
	}
	dst = target(src, dst)
	st, err := os.Stat(cygpath.Native(src))
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return copyFile(src, dst)
	}
	src, dst = cygpath.Native(src), cygpath.Native(dst)
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(to, info.Mode().Perm()|0o700)
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, to)
		default:
			return copyFile(p, to)
		}
	})
}
