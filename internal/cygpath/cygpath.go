// Package cygpath translates between Cygwin (POSIX) paths and native Windows
// paths, the job of Cygwin's cygpath(1).
//
// Go cannot build Cygwin programs, so on Cygwin xezat runs as a native
// Windows executable while cygport, bash, the setup database and every
// cygport variable speak POSIX paths (/usr/src/..., /etc/setup/...). This
// package bridges the two: it reads the Cygwin mount table once and maps
// paths by longest mount-point prefix, both ways.
//
// Translation is active only on Windows (it can be switched off with
// XEZAT_NO_CYGPATH=1). Elsewhere every function is the identity, so the
// tool behaves exactly like the Ruby original on POSIX systems. Tests can
// install a converter with a made-up mount table through SetConverter.
package cygpath

import (
	"bufio"
	"os"
	"os/exec"
	"path"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Mount is one entry of the Cygwin mount table.
type Mount struct {
	Native string // C:/cygwin64/bin (forward slashes, no trailing slash)
	Posix  string // /usr/bin
}

// Converter maps paths according to a mount table.
type Converter struct {
	mounts         []Mount // sorted by descending Posix length
	cygdrivePrefix string  // /cygdrive
}

// NewConverter creates a converter. cygdrive is the cygdrive prefix ("" means /cygdrive).
func NewConverter(mounts []Mount, cygdrive string) *Converter {
	if cygdrive == "" {
		cygdrive = "/cygdrive"
	}
	ms := make([]Mount, 0, len(mounts))
	for _, m := range mounts {
		m.Native = strings.TrimRight(strings.ReplaceAll(m.Native, `\`, "/"), "/")
		if m.Posix != "/" {
			m.Posix = strings.TrimRight(m.Posix, "/")
		}
		ms = append(ms, m)
	}
	sort.SliceStable(ms, func(i, j int) bool { return len(ms[i].Posix) > len(ms[j].Posix) })
	return &Converter{mounts: ms, cygdrivePrefix: strings.TrimRight(cygdrive, "/")}
}

var (
	driveRe    = regexp.MustCompile(`^[A-Za-z]:`)
	mountLine  = regexp.MustCompile(`^(.+) on (.+) type (\S+) \(([^)]*)\)\s*$`)
	cygdriveRe = regexp.MustCompile(`^(.+)/[a-z]$`)
)

// IsNative reports whether p already is a Windows path (C:\..., C:/..., \\server\...).
func IsNative(p string) bool {
	return driveRe.MatchString(p) || strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")
}

func under(p, prefix string) (string, bool) {
	if prefix == "/" {
		return strings.TrimPrefix(p, "/"), true
	}
	if p == prefix {
		return "", true
	}
	if strings.HasPrefix(p, prefix+"/") {
		return p[len(prefix)+1:], true
	}
	return "", false
}

func joinRest(base, rest string) string {
	if rest == "" {
		return base
	}
	if strings.HasSuffix(base, "/") {
		return base + rest
	}
	return base + "/" + rest
}

// ToWindows converts a POSIX path to a Windows path with forward slashes
// (cygpath -m). Relative and already native paths are returned unchanged.
func (c *Converter) ToWindows(p string) string {
	if p == "" || IsNative(p) {
		return p
	}
	p = strings.ReplaceAll(p, `\`, "/")
	if !strings.HasPrefix(p, "/") {
		return p
	}
	p = path.Clean(p)
	if rest, ok := under(p, c.cygdrivePrefix); ok && rest != "" {
		drive, tail, _ := strings.Cut(rest, "/")
		if len(drive) == 1 {
			return joinRest(strings.ToUpper(drive)+":/", tail)
		}
	}
	for _, m := range c.mounts {
		if rest, ok := under(p, m.Posix); ok {
			return joinRest(m.Native, rest)
		}
	}
	return p
}

// ToPosix converts a Windows path to a POSIX path (cygpath -u).
// Paths that are not native are returned with slashes normalized only.
func (c *Converter) ToPosix(p string) string {
	if !IsNative(p) {
		return p
	}
	p = strings.ReplaceAll(p, `\`, "/")
	best, bestRest := Mount{}, ""
	found := false
	for _, m := range c.mounts {
		if len(m.Native) < len(best.Native) && found {
			continue
		}
		if strings.EqualFold(p, m.Native) {
			best, bestRest, found = m, "", true
			continue
		}
		if len(p) > len(m.Native) && strings.EqualFold(p[:len(m.Native)], m.Native) && p[len(m.Native)] == '/' {
			if !found || len(m.Native) > len(best.Native) {
				best, bestRest, found = m, p[len(m.Native)+1:], true
			}
		}
	}
	if found {
		return joinRest(best.Posix, bestRest)
	}
	if driveRe.MatchString(p) {
		rest := strings.TrimPrefix(p[2:], "/")
		return joinRest(c.cygdrivePrefix+"/"+strings.ToLower(p[:1]), rest)
	}
	return p
}

// ParseMountTable parses the output of Cygwin's mount(1) command, e.g.
//
//	C:/cygwin64/bin on /usr/bin type ntfs (binary,auto)
//	C: on /cygdrive/c type ntfs (binary,posix=0,user,noumount,auto)
func ParseMountTable(out string) (mounts []Mount, cygdrive string) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		m := mountLine.FindStringSubmatch(strings.TrimRight(sc.Text(), "\r"))
		if m == nil {
			continue
		}
		native, posix := m[1], m[2]
		if len(native) == 2 && driveRe.MatchString(native) {
			// a cygdrive entry; remember its prefix instead of the mount
			if cm := cygdriveRe.FindStringSubmatch(posix); cm != nil {
				cygdrive = cm[1]
			}
			continue
		}
		mounts = append(mounts, Mount{Native: native, Posix: posix})
	}
	return mounts, cygdrive
}

var (
	mu        sync.Mutex
	loaded    bool
	converter *Converter
)

// SetConverter installs c (nil disables translation). Intended for tests.
func SetConverter(c *Converter) {
	mu.Lock()
	defer mu.Unlock()
	converter, loaded = c, true
}

// Active returns the converter in use, or nil when no translation is needed.
func Active() *Converter {
	mu.Lock()
	defer mu.Unlock()
	if !loaded {
		loaded = true
		converter = load()
	}
	return converter
}

func load() *Converter {
	if runtime.GOOS != "windows" || os.Getenv("XEZAT_NO_CYGPATH") != "" {
		return nil
	}
	if out, err := exec.Command("mount").Output(); err == nil {
		if mounts, cygdrive := ParseMountTable(string(out)); len(mounts) > 0 {
			return NewConverter(mounts, cygdrive)
		}
	}
	// Without mount(1), ask cygpath for the root and assume the default layout.
	if out, err := exec.Command("cygpath", "-m", "/").Output(); err == nil {
		if root := strings.TrimSpace(string(out)); root != "" {
			return NewConverter([]Mount{
				{Native: root, Posix: "/"},
				{Native: root + "/bin", Posix: "/usr/bin"},
				{Native: root + "/lib", Posix: "/usr/lib"},
			}, "")
		}
	}
	if root := os.Getenv("XEZAT_CYGWIN_ROOT"); root != "" {
		return NewConverter([]Mount{{Native: root, Posix: "/"}}, "")
	}
	return nil
}

// Native returns the path to hand to the operating system.
func Native(p string) string {
	if c := Active(); c != nil {
		return c.ToWindows(p)
	}
	return p
}

// Posix returns the path to hand to Cygwin programs (bash, cygport, objdump).
func Posix(p string) string {
	if c := Active(); c != nil {
		return c.ToPosix(p)
	}
	return p
}

// MapBack rewrites a native path found under nativeRoot so that it starts
// with root instead, keeping the caller's path style (POSIX in, POSIX out).
func MapBack(root, nativeRoot, found string) string {
	if root == nativeRoot {
		return found
	}
	rest := strings.ReplaceAll(strings.TrimPrefix(found, nativeRoot), `\`, "/")
	rest = strings.TrimPrefix(rest, "/")
	return joinRest(strings.TrimRight(strings.ReplaceAll(root, `\`, "/"), "/")+func() string {
		if strings.TrimRight(root, "/") == "" {
			return "/"
		}
		return ""
	}(), rest)
}

// PathListSeparator is the separator of the PATH handed to a Cygwin process
// started from xezat: Cygwin converts a Windows-style PATH at startup.
func PathListSeparator() string {
	if Active() != nil {
		return ";"
	}
	return ":"
}

// SplitPosixList splits a colon separated list printed by a Cygwin program
// (pkg-config --variable=pc_path) and converts its entries to native paths.
func SplitPosixList(s string) []string {
	if Active() == nil {
		return splitNonEmpty(s, string(os.PathListSeparator))
	}
	var out []string
	for _, p := range splitNonEmpty(s, ":") {
		out = append(out, Native(p))
	}
	return out
}

func splitNonEmpty(s, sep string) []string {
	var out []string
	for _, p := range strings.Split(s, sep) {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ScriptCommand returns how to run an installed program such as foo-config.
// Natively it is executed directly; on Windows a Cygwin shell runs it, since
// it is usually a shell script that only Cygwin can execute.
func ScriptCommand(p string, args ...string) (string, []string) {
	if Active() == nil {
		return p, args
	}
	return "sh", append([]string{"-c", `exec "$0" "$@"`, Posix(p)}, args...)
}
