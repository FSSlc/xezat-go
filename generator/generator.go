// Package generator generates development files (xezat generate).
package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/fsutil"
)

// Options are the generate subcommand options (overwrite, srcdir).
type Options map[string]any

func (o Options) overwrite() bool {
	b, _ := o["overwrite"].(bool)
	return b
}

func (o Options) srcdir() (string, bool) {
	s, ok := o["srcdir"].(string)
	return s, ok && s != ""
}

func firstSet(vars xezat.Variables, keys ...string) string {
	for _, k := range keys {
		if v, ok := vars.Lookup(k); ok {
			return v
		}
	}
	return ""
}

func sourceDir(vars xezat.Variables, options Options, keys ...string) string {
	srcdir := firstSet(vars, keys...)
	if s, ok := options.srcdir(); ok {
		srcdir = fsutil.ExpandPath(filepath.Join(vars.Str("S"), s))
	}
	return srcdir
}

// CMake generates CMakeLists.txt.
type CMake struct {
	Options Options
	Cygport string
}

// NewCMake creates the cmake generator.
func NewCMake(options Options, cygport string) *CMake {
	return &CMake{Options: options, Cygport: cygport}
}

// Generate runs `xezat generate cmake`.
func (g *CMake) Generate() error {
	xezat.Log.Debug("Start CMakeLists.txt generation")
	vars, err := xezat.GetVariables(g.Cygport)
	if err != nil {
		return err
	}
	if err := g.GenerateCMakeLists(vars, g.Options); err != nil {
		return err
	}
	xezat.Log.Debug("End CMakeLists.txt generation")
	return nil
}

// GenerateCMakeLists writes CMakeLists.txt into the source directory.
func (g *CMake) GenerateCMakeLists(vars xezat.Variables, options Options) error {
	srcdir := sourceDir(vars, options, "CYGCONF_SOURCE", "CYGCMAKE_SOURCE", "S")
	xezat.Log.Debug(fmt.Sprintf("  srcdir = %s", srcdir))
	cmakelists := fsutil.ExpandPath(filepath.Join(srcdir, "CMakeLists.txt"))
	if fsutil.Exists(cmakelists) && !options.overwrite() {
		return fmt.Errorf("%w: CMakeLists.txt already exists", xezat.ErrUnregeneratableConfiguration)
	}
	xezat.Log.Debug("  Generate CMakeLists.txt")
	out, err := g.GetCMakeLists(vars)
	if err != nil {
		return err
	}
	return fsutil.AtomicWrite(cmakelists, []byte(out))
}

// GetCMakeLists renders CMakeLists.txt.
func (g *CMake) GetCMakeLists(vars xezat.Variables) (string, error) {
	return xezat.RenderTemplate("cmake/cmake.tmpl", vars, nil)
}

// Pkgconfig generates <PN>.pc.in and hooks it into the build.
type Pkgconfig struct {
	Options Options
	Cygport string
}

// NewPkgconfig creates the pkgconfig generator.
func NewPkgconfig(options Options, cygport string) *Pkgconfig {
	return &Pkgconfig{Options: options, Cygport: cygport}
}

// Generate runs `xezat generate pkgconfig`.
func (g *Pkgconfig) Generate() error {
	xezat.Log.Debug("Start package config generation")
	vars, err := xezat.GetVariables(g.Cygport)
	if err != nil {
		return err
	}
	if err := g.GeneratePkgConfig(vars, g.Options); err != nil {
		return err
	}
	if vars.Has("_cmake_CYGCLASS_") && vars["_cmake_CYGCLASS_"] != nil {
		err = g.AppendCommandsToCMakeLists(vars, g.Options)
	} else {
		err = g.AppendCommandsToAutotools(vars, g.Options)
	}
	if err != nil {
		return err
	}
	xezat.Log.Debug("End package config generation")
	return nil
}

// GeneratePkgConfig writes <PN>.pc.in.
func (g *Pkgconfig) GeneratePkgConfig(vars xezat.Variables, options Options) error {
	srcdir := sourceDir(vars, options, "CYGCONF_SOURCE", "CYGCMAKE_SOURCE", "S")
	xezat.Log.Debug(fmt.Sprintf("  srcdir = %s", srcdir))
	pn := vars.Str("PN")
	pc := fsutil.ExpandPath(filepath.Join(srcdir, pn+".pc.in"))
	if fsutil.Exists(pc) && !options.overwrite() {
		return fmt.Errorf("%w: %s.pc.in already exists", xezat.ErrUnregeneratableConfiguration, pn)
	}
	xezat.Log.Debug("  Generate pc")
	out, err := g.GetPkgConfig(vars)
	if err != nil {
		return err
	}
	return fsutil.AtomicWrite(pc, []byte(out))
}

// GetPkgConfig renders <PN>.pc.in.
func (g *Pkgconfig) GetPkgConfig(vars xezat.Variables) (string, error) {
	return xezat.RenderTemplate("pkgconfig/pkgconfig.tmpl", vars, nil)
}

// GetCMakeLists renders the CMake commands installing the .pc file.
func (g *Pkgconfig) GetCMakeLists(vars xezat.Variables) (string, error) {
	return xezat.RenderTemplate("pkgconfig/cmake.tmpl", vars, nil)
}

var cmakeInstalled = regexp.MustCompile(`DESTINATION \$\{CMAKE_INSTALL_PREFIX\}/lib/pkgconfig`)

// AppendCommandsToCMakeLists appends the .pc install commands to CMakeLists.txt.
func (g *Pkgconfig) AppendCommandsToCMakeLists(vars xezat.Variables, options Options) error {
	srcdir := sourceDir(vars, options, "CYGCMAKE_SOURCE", "S")
	cmakelists := fsutil.ExpandPath(filepath.Join(srcdir, "CMakeLists.txt"))
	data, err := fsutil.ReadFile(cmakelists)
	if err != nil {
		return err
	}
	if cmakeInstalled.Match(data) {
		xezat.Log.Debug("  Not rewrite CMakeLists.txt")
		return nil
	}
	xezat.Log.Debug("  Rewrite CMakeLists.txt")
	out, err := g.GetCMakeLists(vars)
	if err != nil {
		return err
	}
	return fsutil.AtomicAppend(cmakelists, []byte(out))
}

var acOutput = regexp.MustCompile(`(?m)^AC_OUTPUT$`)

// AppendCommandsToAutotools adds <PN>.pc to AC_CONFIG_FILES and pkgconfig_DATA to Makefile.am.
func (g *Pkgconfig) AppendCommandsToAutotools(vars xezat.Variables, options Options) error {
	srcdir := sourceDir(vars, options, "CYGCONF_SOURCE", "S")
	pn := vars.Str("PN")
	configureAC := fsutil.ExpandPath(filepath.Join(srcdir, "configure.ac"))
	if !fsutil.Exists(configureAC) {
		configureAC = fsutil.ExpandPath(filepath.Join(srcdir, "configure.in"))
	}
	if !fsutil.Exists(configureAC) {
		return xezat.ErrAutotoolsFileNotFound
	}
	data, err := fsutil.ReadFile(configureAC)
	if err != nil {
		return err
	}
	original := fsutil.Scrub(string(data))

	mentioned := strings.Contains(original, pn+".pc")
	if re, err := regexp.Compile(pn + ".pc"); err == nil {
		mentioned = re.MatchString(original)
	}
	if mentioned {
		xezat.Log.Debug(fmt.Sprintf("  Not rewrite %s", configureAC))
		return nil
	}

	makefileAM := fsutil.ExpandPath(filepath.Join(srcdir, "Makefile.am"))
	if !fsutil.Exists(makefileAM) {
		return xezat.ErrAutotoolsFileNotFound
	}

	rewritten := acOutput.ReplaceAllLiteralString(original, "AC_CONFIG_FILES(["+pn+".pc])\nAC_OUTPUT")
	if err := fsutil.AtomicWrite(configureAC, []byte(rewritten)); err != nil {
		return err
	}

	am, err := fsutil.ReadFile(makefileAM)
	if err != nil {
		return err
	}
	if strings.Contains(string(am), "pkgconfig_DATA") {
		xezat.Log.Debug(fmt.Sprintf("  Not rewrite %s", makefileAM))
		return nil
	}
	commands, err := os.ReadFile(filepath.Join(xezat.TemplateDir(), "pkgconfig", "Makefile.am"))
	if err != nil {
		return err
	}
	return fsutil.AtomicAppend(makefileAM, commands)
}
