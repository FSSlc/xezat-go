// Package detector holds the build tool detectors (lib/xezat/detector/*.rb).
// Each detector is named after the Cygwin package it detects.
package detector

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/fsutil"
)

// Detector decides whether a build needs a tool.
type Detector interface {
	Detect(v xezat.Variables) (bool, error)
}

// Func adapts a function to Detector.
type Func func(v xezat.Variables) (bool, error)

// Detect implements Detector.
func (f Func) Detect(v xezat.Variables) (bool, error) { return f(v) }

// All maps every detector to the package name it detects.
var All = map[string]Detector{
	"asciidoc":              Func(Asciidoc),
	"autoconf":              Func(Autoconf),
	"automake":              Func(Automake),
	"boost.m4":              Func(BoostM4),
	"cmake":                 Func(Cmake),
	"docbook2X":             Func(Docbook2x),
	"font-util":             Func(FontUtil),
	"gengetopt":             Func(Gengetopt),
	"gettext-devel":         Func(GettextDevel),
	"gnome-common":          Func(GnomeCommon),
	"gnulib":                Func(Gnulib),
	"gobject-introspection": Func(GobjectIntrospection),
	"halibut":               Func(Halibut),
	"libQt5Core-devel":      Func(Libqt5coreDevel),
	"libtool":               Func(Libtool),
	"make":                  Func(Make),
	"meson":                 Func(Meson),
	"nasm":                  Func(Nasm),
	"ninja":                 Func(Ninja),
	"python3-docutils":      Func(Python3Docutils),
	"python3":               Func(Python3),
	"roundup":               Func(Roundup),
	"waf":                   Func(Waf),
	"xorg-util-macros":      Func(XorgUtilMacros),
}

// Manager runs detectors (DetectorManager).
type Manager struct {
	names     []string
	detectors map[string]Detector
}

// NewManager creates a manager over every detector, in the order Ruby's
// Dir.glob loaded them (file name order).
func NewManager() *Manager {
	xezat.Log.Debug("  Load detectors")
	return NewManagerWith(All)
}

// NewManagerWith creates a manager over the given detectors.
func NewManagerWith(detectors map[string]Detector) *Manager {
	names := make([]string, 0, len(detectors))
	for n := range detectors {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return names[i]+".rb" < names[j]+".rb" })
	return &Manager{names: names, detectors: detectors}
}

// Detect returns the names of the tools the build needs.
func (m *Manager) Detect(v xezat.Variables) ([]string, error) {
	xezat.Log.Debug("    Detect tools")
	var tools []string
	pn := v.Str("PN")
	for _, name := range m.names {
		if pn == name {
			xezat.Log.Debug(fmt.Sprintf("      %s ... no (self)", name))
			continue
		}
		ok, err := m.detectors[name].Detect(v)
		if err != nil {
			return nil, fmt.Errorf("detector %s: %w", name, err)
		}
		if ok {
			tools = append(tools, name)
			xezat.Log.Debug(fmt.Sprintf("      %s ... yes", name))
		} else {
			xezat.Log.Debug(fmt.Sprintf("      %s ... no", name))
		}
	}
	if contains(tools, "libtool") && contains(tools, "cmake") {
		xezat.Log.Debug("    Remove libtool because of detecting cmake")
		tools = remove(tools, "libtool")
	}
	return tools, nil
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

func remove(list []string, s string) []string {
	out := list[:0]
	for _, e := range list {
		if e != s {
			out = append(out, e)
		}
	}
	return out
}

// sep is File::SEPARATOR, always "/" (fsutil.Find yields slash separated paths)
const sep = "/"

func hasAnySuffix(s string, suffixes ...string) bool {
	for _, suf := range suffixes {
		if strings.HasSuffix(s, suf) {
			return true
		}
	}
	return false
}

// findAny walks root and reports whether pred holds for a path.
func findAny(root string, pred func(path string) (bool, error)) (bool, error) {
	found := false
	var inner error
	err := fsutil.Find(root, func(p string) bool {
		ok, err := pred(p)
		if err != nil {
			inner = err
			return false
		}
		if ok {
			found = true
			return false
		}
		return true
	})
	if inner != nil {
		return false, inner
	}
	if err != nil {
		return false, err
	}
	return found, nil
}

// anyLine reports whether pred holds for a line of path.
func anyLine(path string, pred func(line string) bool) (bool, error) {
	found := false
	err := fsutil.EachLine(path, func(l string) bool {
		if pred(l) {
			found = true
			return false
		}
		return true
	})
	return found, err
}

// configureLine reports whether a line of any configure.ac / configure.in under S satisfies pred.
func configureLine(v xezat.Variables, pred func(line string) bool) (bool, error) {
	return findAny(v.Str("S"), func(p string) (bool, error) {
		if !hasAnySuffix(p, sep+"configure.ac", sep+"configure.in") {
			return false, nil
		}
		return anyLine(p, pred)
	})
}

func cygportLine(v xezat.Variables, pred func(line string) bool) (bool, error) {
	return anyLine(filepath.Join(v.Str("top"), v.Str("cygportfile")), pred)
}

func hasNonAutotoolsClass(v xezat.Variables) bool {
	return v.Has("_cmake_CYGCLASS_") || v.Has("_meson_CYGCLASS_") || v.Has("_ninja_CYGCLASS_")
}

var asciidocRe = regexp.MustCompile(`\basciidoc\b`)

// Asciidoc detects asciidoc in configure.{ac,in}.
func Asciidoc(v xezat.Variables) (bool, error) {
	return configureLine(v, func(l string) bool { return asciidocRe.MatchString(fsutil.Scrub(l)) })
}

// Autoconf detects autotools builds.
func Autoconf(v xezat.Variables) (bool, error) {
	if hasNonAutotoolsClass(v) {
		return false, nil
	}
	cygautoreconf, err := cygportLine(v, func(l string) bool { return strings.Contains(l, "cygautoreconf") })
	if err != nil {
		return false, err
	}
	if cygautoreconf {
		return true, nil
	}
	srcCompile, err := cygportLine(v, func(l string) bool { return strings.Contains(l, "src_compile") })
	if err != nil {
		return false, err
	}
	if srcCompile {
		return false, nil
	}
	return findAny(v.Str("S"), func(p string) (bool, error) {
		return hasAnySuffix(p, sep+"configure.ac", sep+"configure.in"), nil
	})
}

// Automake detects Makefile.am files.
func Automake(v xezat.Variables) (bool, error) {
	if hasNonAutotoolsClass(v) {
		return false, nil
	}
	return findAny(v.Str("S"), func(p string) (bool, error) { return strings.HasSuffix(p, ".am"), nil })
}

// BoostM4 detects BOOST_REQUIRE in configure.{ac,in}.
func BoostM4(v xezat.Variables) (bool, error) {
	return configureLine(v, func(l string) bool {
		return strings.HasPrefix(strings.TrimLeft(l, " \t\r\n\f\v\x00"), "BOOST_REQUIRE")
	})
}

// Cmake detects `inherit cmake`.
func Cmake(v xezat.Variables) (bool, error) { return v.Has("_cmake_CYGCLASS_"), nil }

// Docbook2x detects docbook2x-man in configure.{ac,in}.
func Docbook2x(v xezat.Variables) (bool, error) {
	return configureLine(v, func(l string) bool { return strings.Contains(l, "docbook2x-man") })
}

// FontUtil detects XORG_FONT_MACROS_VERSION.
func FontUtil(v xezat.Variables) (bool, error) {
	return configureLine(v, func(l string) bool { return strings.HasPrefix(l, "XORG_FONT_MACROS_VERSION") })
}

// Gengetopt detects *.ggo files.
func Gengetopt(v xezat.Variables) (bool, error) {
	return findAny(v.Str("S"), func(p string) (bool, error) { return hasAnySuffix(p, ".ggo", ".ggo.in"), nil })
}

var gettextRe = regexp.MustCompile(`AM_GNU_GETTEXT|AM_ICONV|AC_GGZ_INTL`)

// GettextDevel detects gettext macros.
func GettextDevel(v xezat.Variables) (bool, error) {
	return configureLine(v, func(l string) bool {
		return gettextRe.MatchString(strings.TrimLeft(fsutil.Scrub(l), " \t\r\n\f\v\x00"))
	})
}

// GnomeCommon detects `inherit gnome2`.
func GnomeCommon(v xezat.Variables) (bool, error) { return v.Has("_gnome2_CYGCLASS_"), nil }

// Gnulib detects gnulib-tools in the cygport.
func Gnulib(v xezat.Variables) (bool, error) {
	return cygportLine(v, func(l string) bool { return strings.Contains(l, "gnulib-tools") })
}

// GobjectIntrospection detects installed typelibs.
func GobjectIntrospection(v xezat.Variables) (bool, error) {
	return fsutil.IsDir(filepath.Join(v.Str("D"), "usr", "lib", "girepository-1.0")), nil
}

// Halibut detects *.but files.
func Halibut(v xezat.Variables) (bool, error) {
	return findAny(v.Str("S"), func(p string) (bool, error) { return strings.HasSuffix(p, ".but"), nil })
}

// Libqt5coreDevel detects `inherit qt5-qmake`.
func Libqt5coreDevel(v xezat.Variables) (bool, error) { return v.Has("_qt5_qmake_CYGCLASS_"), nil }

// Libtool detects ltmain.sh or libtool in Makefiles.
func Libtool(v xezat.Variables) (bool, error) {
	s := v.Str("S")
	found, err := findAny(s, func(p string) (bool, error) { return strings.HasSuffix(p, sep+"ltmain.sh"), nil })
	if err != nil || found {
		return found, err
	}
	return findAny(s, func(p string) (bool, error) {
		if !hasAnySuffix(p, sep+"Makefile", sep+"makefile") || fsutil.IsDir(p) {
			return false, nil
		}
		return anyLine(p, func(l string) bool {
			return strings.Contains(strings.TrimLeft(l, " \t\r\n\f\v\x00"), "libtool")
		})
	})
}

// Make detects Makefiles in B or cygmake in the cygport.
func Make(v xezat.Variables) (bool, error) {
	found, err := findAny(v.Str("B"), func(p string) (bool, error) {
		return hasAnySuffix(p, sep+"Makefile", sep+"makefile"), nil
	})
	if err != nil || found {
		return found, err
	}
	return cygportLine(v, func(l string) bool { return strings.Contains(l, "cygmake") })
}

// Meson detects `inherit meson`.
func Meson(v xezat.Variables) (bool, error) { return v.Has("_meson_CYGCLASS_"), nil }

// Nasm detects find_program('nasm') in meson.build.
func Nasm(v xezat.Variables) (bool, error) {
	if !v.Has("_meson_CYGCLASS_") {
		return false, nil
	}
	return anyLine(filepath.Join(v.Str("S"), "meson.build"), func(l string) bool {
		return strings.Contains(l, "find_program('nasm')")
	})
}

// Ninja detects meson or build.ninja in B.
func Ninja(v xezat.Variables) (bool, error) {
	if v.Has("_meson_CYGCLASS_") {
		return true, nil
	}
	return findAny(v.Str("B"), func(p string) (bool, error) { return strings.HasSuffix(p, sep+"build.ninja"), nil })
}

// Python3Docutils detects rst2man.
func Python3Docutils(v xezat.Variables) (bool, error) {
	found, err := configureLine(v, func(l string) bool {
		return strings.HasPrefix(strings.TrimSpace(fsutil.Scrub(l)), "AC_CHECK_PROG") && strings.Contains(l, "rst2man")
	})
	if err != nil || found {
		return found, err
	}
	if v.Has("_meson_CYGCLASS_") {
		return anyLine(filepath.Join(v.Str("S"), "meson.build"), func(l string) bool {
			return strings.Contains(strings.TrimSpace(l), "rst2man")
		})
	}
	return false, nil
}

var (
	envPython = regexp.MustCompile(`^#!\s*/usr/bin/env\s*python(3(\.\d+)?)?\s*$`)
	binPython = regexp.MustCompile(`^#!\s*/usr/bin/python(3(\.\d+)?)?\s*$`)
)

// Python3 detects Python 3 modules or scripts.
func Python3(v xezat.Variables) (bool, error) {
	d := v.Str("D")
	dirs, _ := fsutil.Glob(fsutil.Join(d, "usr", "lib", "python3.*"))
	for _, dir := range dirs {
		if fsutil.IsDir(dir) {
			return true, nil
		}
	}
	return findAny(d, func(p string) (bool, error) {
		if !strings.HasSuffix(p, ".py") {
			return false, nil
		}
		first := ""
		if err := fsutil.EachLine(p, func(l string) bool { first = l; return false }); err != nil {
			return false, err
		}
		return envPython.MatchString(first) || binPython.MatchString(first), nil
	})
}

// Roundup detects roundup in the cygport.
func Roundup(v xezat.Variables) (bool, error) {
	return cygportLine(v, func(l string) bool { return strings.Contains(l, "roundup") })
}

// Waf detects `inherit waf` without a bundled waf script.
func Waf(v xezat.Variables) (bool, error) {
	if !v.Has("_waf_CYGCLASS_") {
		return false, nil
	}
	bundled, err := findAny(v.Str("S"), func(p string) (bool, error) { return strings.HasSuffix(p, sep+"waf"), nil })
	if err != nil {
		return false, err
	}
	return !bundled, nil
}

// XorgUtilMacros detects XORG_MACROS_VERSION.
func XorgUtilMacros(v xezat.Variables) (bool, error) {
	return configureLine(v, func(l string) bool { return strings.HasPrefix(l, "XORG_MACROS_VERSION") })
}
