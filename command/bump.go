package command

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/detector"
	"github.com/fd00/xezat-go/internal/cygpath"
	"github.com/fd00/xezat-go/internal/fsutil"
	"gopkg.in/yaml.v3"
)

// Bump rewrites the README of a cygport (xezat bump).
type Bump struct {
	Options Options
	Cygport string

	// Hooks, replaceable in tests.
	Find       func(root string) ([]string, error)
	Run        Runner
	Objdump    func(file string) string
	CygportDep func(vars xezat.Variables, cygport string) (string, error)
	Detect     func(vars xezat.Variables) ([]string, error)
}

// NewBump creates the bump command.
func NewBump(options Options, cygport string) *Bump {
	b := &Bump{Options: options, Cygport: cygport, Find: fsutil.FindAll, Run: DefaultRunner}
	b.Objdump = b.invokeObjdumpDwarf
	b.CygportDep = b.InvokeCygportDep
	b.Detect = func(v xezat.Variables) ([]string, error) { return detector.NewManager().Detect(v) }
	return b
}

// BumpInfo is everything README.tmpl needs besides the variables.
type BumpInfo struct {
	SrcURI       []string
	Runtimes     []string
	Files        map[string][]string
	Developments []string
	Changelog    *xezat.Cygchangelog
}

// Execute runs `xezat bump`.
func (b *Bump) Execute() error {
	xezat.Log.Debug("Start bumping")
	pkgs, err := xezat.GetPackages("")
	if err != nil {
		return err
	}
	vars, err := xezat.GetVariables(b.Cygport)
	if err != nil {
		return err
	}
	readme := fsutil.ExpandPath(filepath.Join(vars.Str("C"), "README"))

	info := &BumpInfo{}
	if info.SrcURI, err = b.GetSrcURI(vars, nil); err != nil {
		return err
	}
	if info.Runtimes, err = b.GetRuntimePackages(vars, pkgs, b.Cygport); err != nil {
		return err
	}
	if info.Files, err = b.GetFiles(vars); err != nil {
		return err
	}
	if info.Developments, err = b.GetDevelopmentPackages(vars, pkgs, info.Runtimes, info.Files); err != nil {
		return err
	}
	if info.Changelog, err = b.GetChangelog(vars, b.Options, readme); err != nil {
		return err
	}

	xezat.Log.Debug("  Write ChangeLog atomically")
	contents, err := b.GetEmbeddedContents(vars, info)
	if err != nil {
		return err
	}
	if err := fsutil.AtomicWrite(readme, []byte(contents)); err != nil {
		return err
	}
	xezat.Log.Debug("End bumping")
	return nil
}

// GetEmbeddedContents renders the README.
func (b *Bump) GetEmbeddedContents(vars xezat.Variables, info *BumpInfo) (string, error) {
	out, err := xezat.RenderTemplate("README.tmpl", vars, map[string]any{"Info": info})
	if err != nil {
		return "", err
	}
	return xezat.Chop(out), nil // remove redundant new line
}

// GetChangelog appends the current version to the README's changelog.
func (b *Bump) GetChangelog(vars xezat.Variables, options Options, readmeFile string) (*xezat.Cygchangelog, error) {
	xezat.Log.Debug("  Try to append latest log to changelog...")
	current := vars.Str("PVR")
	if fsutil.Exists(readmeFile) {
		if !fsutil.Readable(readmeFile) {
			return nil, fmt.Errorf("%w: Cannot read %s", xezat.ErrFilePermission, readmeFile)
		}
		if !fsutil.Writable(readmeFile) {
			return nil, fmt.Errorf("%w: Cannot write %s", xezat.ErrFilePermission, readmeFile)
		}
		data, err := fsutil.ReadFile(readmeFile)
		if err != nil {
			return nil, err
		}
		changelog, err := xezat.NewCygchangelog(string(data))
		if err != nil {
			return nil, err
		}
		message, ok := options.String("message")
		if !ok {
			message = "Version bump."
		}
		if changelog.Len() > 1 || !changelog.Has(current) {
			changelog.Set(current, message) // overwrite unless initial package
			xezat.Log.Debug(fmt.Sprintf("    '%s' appended", message))
		} else {
			xezat.Log.Warn("    Initial release protected")
		}
		return changelog, nil
	}
	changelog, _ := xezat.NewCygchangelog("")
	changelog.Set(current, "Initial release by fd0 <https://github.com/fd00/>")
	xezat.Log.Debug("    Initial release by you")
	return changelog, nil
}

// GetSrcURI returns the SRC_URI, or the VCS URI of an inherited VCS cygclass.
// A nil manager reads /usr/share/cygport/cygclass.
func (b *Bump) GetSrcURI(vars xezat.Variables, cygclasses *xezat.CygclassManager) ([]string, error) {
	xezat.Log.Debug("  Collect SRC_URI")
	if cygclasses == nil {
		var err error
		if cygclasses, err = xezat.NewCygclassManager(""); err != nil {
			return nil, err
		}
	}
	for _, vcs := range cygclasses.VCS() {
		if !vars.Has("_" + vcs + "_CYGCLASS_") {
			continue
		}
		key := strings.ToUpper(vcs) + "_URI"
		if vars.Has(key) {
			return strings.Fields(vars.Str(key)), nil
		}
	}
	return strings.Fields(vars.Str("SRC_URI")), nil
}

// GetFiles reads the file lists cygport wrote to $T/.<pkg>.lst.
func (b *Bump) GetFiles(vars xezat.Variables) (map[string][]string, error) {
	xezat.Log.Debug("  Collect files")
	pkg2files := map[string][]string{}
	for _, pkgName := range vars.List("pkg_name") {
		xezat.Log.Debug(fmt.Sprintf("    Collect %s", pkgName))
		lst := fsutil.ExpandPath(filepath.Join(vars.Str("T"), "."+pkgName+".lst"))
		if !fsutil.Readable(lst) {
			return nil, fmt.Errorf("%w: No such file: %s", xezat.ErrIllegalState, lst)
		}
		data, err := fsutil.ReadFile(lst)
		if err != nil {
			return nil, err
		}
		var lines []string
		for _, l := range strings.SplitAfter(string(data), "\n") {
			if l == "" {
				continue
			}
			p := strings.TrimSpace(l)
			if strings.HasSuffix(p, "/") { // ignore directory
				continue
			}
			lines = append(lines, "/"+p)
		}
		if vars.Str("PN") == pkgName {
			readme := "/" + strings.Join([]string{"usr", "share", "doc", "Cygwin", pkgName + ".README"}, "/")
			if !containsStr(lines, readme) {
				lines = append(lines, readme)
			}
		}
		sort.Strings(lines)
		pkg2files[pkgName] = lines
	}
	return pkg2files, nil
}

var (
	starLine   = regexp.MustCompile(`(?m)^.*\*\*\*.*$`)
	python3Re  = regexp.MustCompile(`^python3\s*`)
	perlRe     = regexp.MustCompile(`^perl5_0\d{2}$`)
	rubyRe     = regexp.MustCompile(`^ruby_\d{2}$`)
	libgfortRe = regexp.MustCompile(`^libgfortran`)
)

// InvokeCygportDep runs `cygport <cygport> dep` with the built binaries' directories on PATH.
func (b *Bump) InvokeCygportDep(vars xezat.Variables, cygport string) (string, error) {
	d := vars.Str("D")
	files, err := b.Find(d)
	if err != nil {
		return "", err
	}
	dirSet := map[string]bool{}
	var dirs []string
	for _, f := range files {
		if strings.HasSuffix(f, ".exe") || strings.HasSuffix(f, ".dll") || strings.HasSuffix(f, ".so") {
			dir := path.Dir(f)
			if !dirSet[dir] {
				dirSet[dir] = true
				dirs = append(dirs, dir)
			}
		}
	}
	sort.Strings(dirs)
	additional := strings.Join(dirs, ":")
	shown := additional
	if d != "" {
		shown = strings.ReplaceAll(additional, d, "")
	}
	xezat.Log.Debug(fmt.Sprintf("    Additional PATH = %s", shown))
	// On Cygwin xezat is a Windows program: hand bash a Windows-style PATH,
	// which Cygwin converts when the process starts.
	pathDirs := dirs
	if cygpath.Active() != nil {
		pathDirs = make([]string, len(dirs))
		for i, dir := range dirs {
			pathDirs[i] = cygpath.Native(dir)
		}
	}
	sep := cygpath.PathListSeparator()
	res, err := b.Run(map[string]string{"PATH": strings.Join(pathDirs, sep) + sep + os.Getenv("PATH")}, "bash", cygportScript(), cygpath.Posix(cygport), "dep")
	if err != nil {
		return "", err
	}
	if res.Stderr != "" {
		xezat.Log.Warn(fmt.Sprintf("    Stderr = %s", res.Stderr))
	}
	if !res.Success {
		return "", &xezat.CygportProcessError{Msg: res.Stderr}
	}
	return res.Stdout, nil
}

// GetRuntimePackages returns the runtime dependencies reported by cygport dep.
func (b *Bump) GetRuntimePackages(vars xezat.Variables, pkgs xezat.Packages, cygport string) ([]string, error) {
	xezat.Log.Debug("  Collect runtime packages from cygport dep")
	result, err := b.CygportDep(vars, cygport)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(starLine.ReplaceAllString(result, ""), "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" { // String#split drops trailing empty strings
		lines = lines[:len(lines)-1]
	}
	runtimes := make([]string, 0, len(lines))
	for _, l := range lines {
		runtimes = append(runtimes, strings.TrimLeft(l, " \t\r\n\f\v\x00"))
	}
	buildRequires := strings.Fields(vars.Str("BUILD_REQUIRES"))
	if containsStr(buildRequires, "libssl1.0-devel") {
		if ssl, ok := pkgs["libssl-devel"]; ok {
			runtimes = removeStr(runtimes, ssl)
		}
	}
	for i, pkg := range runtimes {
		runtimes[i] = resolvePseudo(pkg, pkgs)
	}
	for _, req := range strings.Fields(vars.Str("REQUIRES")) {
		pkg, ok := pkgs[req]
		if !ok {
			return nil, fmt.Errorf("Package %s is not installed in your system", req)
		}
		runtimes = append(runtimes, pkg)
	}
	sort.Strings(runtimes)
	return uniqStr(runtimes), nil
}

func resolvePseudo(pkg string, pkgs xezat.Packages) string {
	switch {
	case python3Re.MatchString(pkg):
		return pkgs["python3"]
	case perlRe.MatchString(pkg):
		return pkgs["perl_base"]
	case rubyRe.MatchString(pkg):
		return pkgs["ruby"]
	default:
		return pkg
	}
}

// GetDevelopmentPackages returns the build requirements, as installed package versions.
func (b *Bump) GetDevelopmentPackages(vars xezat.Variables, pkgs xezat.Packages, runtimes []string, pkg2files map[string][]string) ([]string, error) {
	xezat.Log.Debug("  Collect development packages")
	var compilers []string
	var err error
	if b.compilerDetection() {
		// C++ sources are left out: detection by extension also counts ones the
		// build never compiles (e.g. md4c's test/embedded/smoke.cpp)
		languages, err := b.GetLanguages(vars.Str("S"))
		if err != nil {
			return nil, err
		}
		if compilers, err = b.GetCompilers(removeStr(languages, "C++"), vars); err != nil {
			return nil, err
		}
	} else if compilers, err = b.GetCompilersFromFiles(vars, runtimes, pkg2files); err != nil {
		return nil, err
	}
	tools, err := b.GetTools(vars)
	if err != nil {
		return nil, err
	}
	devs := append(append(append([]string{}, compilers...), tools...), strings.Fields(vars.Str("BUILD_REQUIRES"))...)
	devs = uniqStr(append(devs, "cygport"))

	devs = resolveDevelopmentPackage(devs)

	// Check gcc-gfortran
	if len(grep(runtimes, libgfortRe)) == 0 {
		deleteFortran := true
		for _, files := range pkg2files {
			for _, f := range files {
				if strings.HasSuffix(f, ".mod") {
					deleteFortran = false
				}
			}
		}
		if deleteFortran {
			devs = removeStr(devs, "gcc-fortran")
		}
	}
	sort.Strings(devs)
	out := make([]string, 0, len(devs))
	for _, d := range devs {
		pkg, ok := pkgs[d]
		if !ok {
			return nil, fmt.Errorf("Package %s is not installed in your system", d)
		}
		out = append(out, pkg)
	}
	return out, nil
}

func (b *Bump) compilerDetection() bool {
	if b.Options == nil {
		return true
	}
	v, ok := b.Options["compiler_detection"].(bool)
	return !ok || v
}

func resolveDevelopmentPackage(devs []string) []string {
	// Check libssl duplication
	if containsStr(devs, "libssl1.0-devel") {
		devs = removeStr(devs, "libssl-devel")
	}
	// Check lua duplication
	if containsStr(devs, "lua5.1-devel") || containsStr(devs, "luajit-devel") {
		devs = removeStr(devs, "lua")
	}
	return devs
}

// GetTools runs the detectors.
func (b *Bump) GetTools(vars xezat.Variables) ([]string, error) { return b.Detect(vars) }

func loadYAML(name string, out any) error {
	data, err := os.ReadFile(filepath.Join(xezat.DataDir(), name))
	if err != nil {
		return err
	}
	return yaml.Unmarshal(data, out)
}

// GetLanguages maps the source files' extensions to languages (languages.yaml).
func (b *Bump) GetLanguages(topSrcDir string) ([]string, error) {
	xezat.Log.Debug("  Collect languages")
	candidates := map[string]string{}
	if err := loadYAML("languages.yaml", &candidates); err != nil {
		return nil, err
	}
	var languages []string
	err := fsutil.Find(topSrcDir, func(p string) bool {
		if fsutil.IsDir(p) {
			return true
		}
		ext := rubyExtname(p)
		if ext == ".inc" { // ambiguous
			return true
		}
		if name, ok := candidates[ext]; ok {
			languages = append(languages, name)
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	return uniqStr(languages), nil
}

// rubyExtname is File.extname: dotfiles such as ".c" have no extension.
func rubyExtname(p string) string {
	base := filepath.Base(p)
	trimmed := strings.TrimLeft(base, ".")
	i := strings.LastIndex(trimmed, ".")
	if i <= 0 || i == len(trimmed)-1 {
		return ""
	}
	return trimmed[i:]
}

type compilerCandidate struct {
	Package      string   `yaml:"package"`
	Dependencies []string `yaml:"dependencies"`
}

// GetCompilers maps languages to compiler packages (compilers.yaml).
func (b *Bump) GetCompilers(languages []string, _ xezat.Variables) ([]string, error) {
	xezat.Log.Debug("  Collect compilers")
	candidates := map[string]compilerCandidate{}
	if err := loadYAML("compilers.yaml", &candidates); err != nil {
		return nil, err
	}
	var compilers []string
	for _, lang := range uniqStr(languages) {
		c, ok := candidates[lang]
		if !ok {
			continue
		}
		compilers = append(compilers, c.Package)
		compilers = append(compilers, c.Dependencies...)
	}
	return uniqStr(compilers), nil
}

// GetCompilersFromFiles infers compilers from the built packages instead of
// source file extensions: from the languages recorded in their debuginfo, or,
// without debuginfo, from the kinds of files they ship.
func (b *Bump) GetCompilersFromFiles(vars xezat.Variables, runtimes []string, pkg2files map[string][]string) ([]string, error) {
	languages, err := b.GetLanguagesFromDebuginfo(vars)
	if err != nil {
		return nil, err
	}
	if len(languages) == 0 {
		var files []string
		keys := make([]string, 0, len(pkg2files))
		for k := range pkg2files {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			files = append(files, pkg2files[k]...)
		}
		for _, f := range files {
			if strings.HasSuffix(f, ".exe") || strings.HasSuffix(f, ".dll") || strings.HasSuffix(f, ".a") || strings.HasSuffix(f, ".so") {
				languages = append(languages, "C")
				break
			}
		}
		hasMod := false
		for _, f := range files {
			if strings.HasSuffix(f, ".mod") {
				hasMod = true
			}
		}
		if len(grep(runtimes, libgfortRe)) > 0 || hasMod {
			languages = append(languages, "Fortran")
		}
	}
	return b.GetCompilers(languages, nil)
}

// GetLanguagesFromDebuginfo returns the languages of the compile units built
// from the package's own source (/usr/src/debug/${PF}); the Cygwin startup
// code and libgcc linked into every executable come from elsewhere and are left out.
func (b *Bump) GetLanguagesFromDebuginfo(vars xezat.Variables) ([]string, error) {
	xezat.Log.Debug("  Collect languages from debuginfo")
	debugDir := filepath.Join(vars.Str("D"), "usr", "lib", "debug")
	if !fsutil.IsDir(debugDir) {
		return nil, nil
	}
	srcDir := "/usr/src/debug/" + vars.Str("PF") + "/"
	var languages []string
	err := fsutil.Find(debugDir, func(file string) bool {
		if !strings.HasSuffix(file, ".dbg") {
			return true
		}
		for _, unit := range ParseCompileUnits(b.Objdump(file)) {
			name, ok := unit["name"]
			if !ok {
				continue
			}
			path := name
			if !strings.HasPrefix(name, "/") {
				path = fsutil.Join(unit["comp_dir"], name)
			}
			if !strings.HasPrefix(path, srcDir) {
				continue
			}
			if lang := CompileUnitLanguage(unit); lang != "" {
				languages = append(languages, lang)
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	return uniqStr(languages), nil
}

func (b *Bump) invokeObjdumpDwarf(file string) string {
	res, err := b.Run(nil, "objdump", "--dwarf=info", "--dwarf-depth=1", cygpath.Posix(file))
	if err != nil {
		xezat.Log.Warn(fmt.Sprintf("    objdump failed for %s: %s", file, err))
		return ""
	}
	if !res.Success {
		xezat.Log.Warn(fmt.Sprintf("    objdump failed for %s: %s", file, res.Stderr))
		return ""
	}
	return res.Stdout
}

var (
	dwAttr       = regexp.MustCompile(`DW_AT_(producer|language|name|comp_dir)\s*:\s*(.*)$`)
	indirectForm = regexp.MustCompile(`^\([^)]*\):\s*`)
	parenRe      = regexp.MustCompile(`\((.*)\)`)
	fortranRe    = regexp.MustCompile(`(?i)fortran`)
	cLangRe      = regexp.MustCompile(`^(ANSI |non-ANSI )?C\d*$`)
	gnuCRe       = regexp.MustCompile(`^GNU C\d*\s`)
)

// ParseCompileUnits parses `objdump --dwarf=info --dwarf-depth=1` output.
func ParseCompileUnits(dump string) []map[string]string {
	var units []map[string]string
	for _, line := range strings.Split(dump, "\n") {
		if strings.Contains(line, "(DW_TAG_compile_unit)") {
			units = append(units, map[string]string{})
			continue
		}
		if len(units) == 0 {
			continue
		}
		m := dwAttr.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		unit := units[len(units)-1]
		if _, ok := unit[m[1]]; !ok {
			// Strip the form of an indirect string, e.g. "(indirect line string, offset: 0x0): "
			unit[m[1]] = strings.TrimSpace(indirectForm.ReplaceAllString(m[2], ""))
		}
	}
	return units
}

// CompileUnitLanguage returns "C", "C++", "Fortran" or "" for a compile unit.
func CompileUnitLanguage(unit map[string]string) string {
	language := ""
	if m := parenRe.FindStringSubmatch(unit["language"]); m != nil {
		language = m[1]
	}
	producer := unit["producer"]
	switch {
	case strings.Contains(language, "C++") || strings.HasPrefix(producer, "GNU C++"):
		return "C++"
	case fortranRe.MatchString(language) || strings.HasPrefix(producer, "GNU Fortran") || strings.HasPrefix(producer, "GNU F77"):
		return "Fortran"
	case cLangRe.MatchString(language) || gnuCRe.MatchString(producer):
		return "C"
	}
	return ""
}

func containsStr(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

func removeStr(list []string, s string) []string {
	out := make([]string, 0, len(list))
	for _, e := range list {
		if e != s {
			out = append(out, e)
		}
	}
	return out
}

func uniqStr(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, e := range list {
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out
}

func grep(list []string, re *regexp.Regexp) []string {
	var out []string
	for _, e := range list {
		if re.MatchString(e) {
			out = append(out, e)
		}
	}
	return out
}
