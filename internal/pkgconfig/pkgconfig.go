// Package pkgconfig is a pure Go reader for pkg-config .pc files, porting the
// subset of the Ruby "pkg-config" gem (PKGConfig) that xezat uses:
// modversion, variable, cflags and libs, with Requires resolution.
package pkgconfig

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/fd00/xezat-go/internal/cygpath"
	shellwords "github.com/mattn/go-shellwords"
)

// NotFoundError is returned when a .pc file cannot be found.
type NotFoundError struct{ Name string }

func (e *NotFoundError) Error() string { return fmt.Sprintf(".pc doesn't exist: <%s>", e.Name) }

var (
	mu         sync.Mutex
	extraPaths []string

	defaultOnce  sync.Once
	defaultPaths []string
)

// AddPath appends a search path (PKGConfig.add_path).
func AddPath(path string) {
	mu.Lock()
	defer mu.Unlock()
	extraPaths = append(extraPaths, path)
}

// ResetPaths removes every path added with AddPath (useful in tests).
func ResetPaths() {
	mu.Lock()
	defer mu.Unlock()
	extraPaths = nil
}

// DefaultPaths returns PKG_CONFIG_PATH plus the native pkg-config's pc_path,
// or a list of well-known directories when pkg-config is not installed.
func DefaultPaths() []string {
	defaultOnce.Do(func() { defaultPaths = computeDefaultPaths() })
	return defaultPaths
}

func computeDefaultPaths() []string {
	var paths []string
	if p := os.Getenv("PKG_CONFIG_PATH"); p != "" {
		paths = append(paths, filepath.SplitList(p)...)
	}
	if libdir := os.Getenv("PKG_CONFIG_LIBDIR"); libdir != "" {
		paths = append(paths, libdir)
	}
	native := os.Getenv("PKG_CONFIG")
	if native == "" {
		native = "pkg-config"
	}
	if out, err := exec.Command(native, "--variable=pc_path", "pkg-config").Output(); err == nil {
		if p := strings.TrimSpace(string(out)); p != "" {
			return append(paths, cygpath.SplitPosixList(p)...)
		}
	}
	archDepended, _ := filepath.Glob("/usr/lib/*/pkgconfig")
	paths = append(paths,
		"/usr/local/lib64/pkgconfig", "/usr/local/libx32/pkgconfig", "/usr/local/lib/pkgconfig",
		"/usr/local/libdata/pkgconfig", "/usr/local/share/pkgconfig", "/opt/local/lib/pkgconfig")
	paths = append(paths, archDepended...)
	paths = append(paths,
		"/usr/lib64/pkgconfig", "/usr/libx32/pkgconfig", "/usr/lib/pkgconfig", "/usr/libdata/pkgconfig",
		"/usr/X11R6/lib/pkgconfig", "/usr/X11R6/share/pkgconfig", "/usr/X11/lib/pkgconfig",
		"/opt/X11/lib/pkgconfig", "/usr/share/pkgconfig")
	return paths
}

func searchPaths() []string {
	mu.Lock()
	all := append(append([]string{}, extraPaths...), DefaultPaths()...)
	mu.Unlock()
	var out []string
	for _, p := range all {
		if p == "" {
			continue
		}
		if _, err := os.Stat(cygpath.Native(p)); err != nil {
			continue
		}
		out = append(out, p)
	}
	return out
}

// Package is one .pc file.
type Package struct {
	Name         string
	path         string
	paths        []string
	variables    map[string]string
	declarations map[string]string
}

// New looks up a package by name (or absolute .pc path).
func New(name string) *Package {
	p := &Package{Name: name, paths: searchPaths()}
	if filepath.IsAbs(name) || strings.HasPrefix(name, "/") {
		p.path = name
		p.Name = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
		if _, err := os.Stat(cygpath.Native(name)); err != nil {
			p.path = ""
		}
		return p
	}
	for _, dir := range p.paths {
		candidate := filepath.Join(cygpath.Native(dir), name+".pc")
		if _, err := os.Stat(candidate); err == nil {
			p.path = candidate
			break
		}
	}
	return p
}

// Exist reports whether the .pc file was found.
func (p *Package) Exist() bool { return p.path != "" }

var (
	identifier  = `[a-zA-Z\d_\.]+`
	varLine     = regexp.MustCompile(`^(` + identifier + `)\s*=\s*`)
	declLine    = regexp.MustCompile(`^(` + identifier + `)\s*:\s*`)
	comment     = regexp.MustCompile(`#.*`)
	varRef      = regexp.MustCompile(`\$\{(` + identifier + `)\}`)
	versionSpec = regexp.MustCompile(`(?:<|>|<=|>=|=)\s*[\d.a-zA-Z_-]+\s*`)
	reqSplit    = regexp.MustCompile(`[,\s]+`)
	libFlagSp   = regexp.MustCompile(`-([Ll]) `)
	libFlag     = regexp.MustCompile(`-[lL]`)
	usrLib      = regexp.MustCompile(`^-L/usr/lib(?:64|x32)?$`)
)

func (p *Package) parse() error {
	if p.variables != nil {
		return nil
	}
	if !p.Exist() {
		return &NotFoundError{Name: p.Name}
	}
	f, err := os.Open(cygpath.Native(p.path))
	if err != nil {
		return err
	}
	defer f.Close()
	p.variables = map[string]string{}
	p.declarations = map[string]string{}
	sc := bufio.NewScanner(f)
	current := ""
	for sc.Scan() {
		line := strings.TrimSpace(comment.ReplaceAllString(sc.Text(), ""))
		if strings.HasSuffix(line, "\\") {
			current += line[:len(line)-1]
			continue
		}
		current += line
		if m := varLine.FindStringSubmatchIndex(current); m != nil {
			p.variables[current[m[2]:m[3]]] = strings.TrimSpace(current[m[1]:])
		} else if m := declLine.FindStringSubmatchIndex(current); m != nil {
			p.declarations[current[m[2]:m[3]]] = strings.TrimSpace(current[m[1]:])
		}
		current = ""
	}
	return sc.Err()
}

func (p *Package) expand(value string, depth int) string {
	if depth > 64 {
		return value
	}
	return varRef.ReplaceAllStringFunc(value, func(ref string) string {
		name := varRef.FindStringSubmatch(ref)[1]
		v, ok := p.variables[name]
		if !ok {
			return ""
		}
		return p.expand(v, depth+1)
	})
}

// Variable returns an expanded variable ("" and false when undefined).
func (p *Package) Variable(name string) (string, bool, error) {
	if err := p.parse(); err != nil {
		return "", false, err
	}
	v, ok := p.variables[name]
	if !ok {
		return "", false, nil
	}
	return p.expand(v, 0), true, nil
}

// Declaration returns an expanded declaration such as "Version" or "Libs".
func (p *Package) Declaration(name string) (string, bool, error) {
	if err := p.parse(); err != nil {
		return "", false, err
	}
	v, ok := p.declarations[name]
	if !ok {
		return "", false, nil
	}
	return p.expand(v, 0), true, nil
}

func parseRequires(s string, ok bool) []string {
	if !ok {
		return nil
	}
	var out []string
	for _, r := range reqSplit.Split(versionSpec.ReplaceAllString(s, ""), -1) {
		if r != "" {
			out = append(out, r)
		}
	}
	return out
}

func (p *Package) requires(private bool) ([]string, error) {
	pub, ok, err := p.Declaration("Requires")
	if err != nil {
		return nil, err
	}
	reqs := parseRequires(pub, ok)
	if private {
		priv, ok, err := p.Declaration("Requires.private")
		if err != nil {
			return nil, err
		}
		reqs = append(parseRequires(priv, ok), reqs...)
	}
	return reqs, nil
}

// collectRequires resolves the transitive requirements breadth-first.
func (p *Package) collectRequires(private bool) ([]*Package, error) {
	seen := map[string]bool{}
	var deps []*Package
	names, err := p.requires(private)
	if err != nil {
		return nil, err
	}
	pending := append([]string{}, names...)
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		pkg := New(name)
		deps = append(deps, pkg)
		more, err := pkg.requires(private)
		if err != nil {
			return nil, err
		}
		pending = append(pending, more...)
	}
	return deps, nil
}

// Modversion returns the Version declaration.
func (p *Package) Modversion() (string, error) {
	v, _, err := p.Declaration("Version")
	return v, err
}

func uniq(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func mergeable(flag string) bool {
	if !strings.HasPrefix(flag, "-") {
		return false
	}
	if strings.HasPrefix(flag, "-D") {
		return true
	}
	if strings.HasPrefix(flag, "-W") {
		return !(strings.HasPrefix(flag, "-Wa,") || strings.HasPrefix(flag, "-Wl,") || strings.HasPrefix(flag, "-Wp,"))
	}
	return false
}

// Cflags returns the compiler flags, including those of every requirement.
func (p *Package) Cflags() (string, error) {
	deps, err := p.collectRequires(true)
	if err != nil {
		return "", err
	}
	var set []string
	for _, pkg := range append([]*Package{p}, deps...) {
		c, _, err := pkg.Declaration("Cflags")
		if err != nil {
			return "", err
		}
		set = append(set, c)
	}
	words, err := shellwords.Parse(strings.Join(set, " "))
	if err != nil {
		return "", err
	}
	var flags []string
	for i := 0; i < len(words); i++ {
		f := words[i]
		if f == "-I" && i+1 < len(words) {
			i++
			f += words[i]
		}
		flags = append(flags, f)
	}
	var pathFlags, other []string
	for _, f := range flags {
		if strings.HasPrefix(f, "-I") {
			if f != "-I/usr/include" {
				pathFlags = append(pathFlags, f)
			}
		} else {
			other = append(other, f)
		}
	}
	pathFlags = uniq(pathFlags)
	var merged []string
	for _, f := range other {
		if mergeable(f) {
			kept := merged[:0]
			for _, m := range merged {
				if m != f {
					kept = append(kept, m)
				}
			}
			merged = kept
		}
		merged = append(merged, f)
	}
	return strings.Join(append(pathFlags, merged...), " "), nil
}

// Libs returns the linker flags, including those of every (public) requirement.
func (p *Package) Libs() (string, error) {
	deps, err := p.collectRequires(false)
	if err != nil {
		return "", err
	}
	var set []string
	for _, pkg := range append(deps, p) {
		l, _, err := pkg.Declaration("Libs")
		if err != nil {
			return "", err
		}
		set = append(set, l)
	}
	line := libFlagSp.ReplaceAllString(strings.Join(set, " "), "$1")
	all := map[string]bool{}
	var flags []string
	inOption := false
	for _, arg := range strings.Fields(line) {
		if inOption {
			flags = append(flags, arg)
			inOption = false
			continue
		}
		if libFlag.MatchString(arg) {
			if all[arg] {
				continue
			}
			all[arg] = true
			flags = append(flags, arg)
			inOption = true
			continue
		}
		flags = append(flags, arg)
	}
	var out []string
	for _, f := range flags {
		if !usrLib.MatchString(f) {
			out = append(out, f)
		}
	}
	return strings.Join(uniq(out), " "), nil
}
