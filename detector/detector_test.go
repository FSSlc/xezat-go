package detector

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fd00/xezat-go"
	tu "github.com/fd00/xezat-go/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) { tu.Run(m) }

type V = xezat.Variables

func detect(t *testing.T, d func(xezat.Variables) (bool, error), v V) bool {
	t.Helper()
	ok, err := d(v)
	require.NoError(t, err)
	return ok
}

// spec/detector/asciidoc_spec.rb
func TestAsciidoc(t *testing.T) {
	t.Run("contains asciidoc", func(t *testing.T) {
		dir := t.TempDir()
		tu.Puts(t, filepath.Join(dir, "configure.ac"), "asciidoc")
		assert.True(t, detect(t, Asciidoc, V{"S": dir}))
	})
	t.Run("contains only asciidoctor", func(t *testing.T) {
		dir := t.TempDir()
		tu.Puts(t, filepath.Join(dir, "configure.ac"), "AC_PATH_PROG([ASCIIDOCTOR], [asciidoctor])")
		assert.False(t, detect(t, Asciidoc, V{"S": dir}))
	})
	t.Run("contains no asciidoc", func(t *testing.T) {
		dir := t.TempDir()
		tu.Touch(t, filepath.Join(dir, "configure.ac"))
		assert.False(t, detect(t, Asciidoc, V{"S": dir}))
	})
}

func srcTop(t *testing.T, srcFile, cygportContent string, touchOnly bool) V {
	t.Helper()
	src := t.TempDir()
	tu.Touch(t, filepath.Join(src, srcFile))
	top := t.TempDir()
	if touchOnly {
		tu.Touch(t, filepath.Join(top, "xezat.cygport"))
	} else {
		tu.Puts(t, filepath.Join(top, "xezat.cygport"), cygportContent)
	}
	return V{"top": top, "S": src, "cygportfile": "xezat.cygport"}
}

// spec/detector/autoconf_spec.rb
func TestAutoconf(t *testing.T) {
	assert.True(t, detect(t, Autoconf, srcTop(t, "configure.ac", "", true)), "contains configure.ac")
	assert.True(t, detect(t, Autoconf, srcTop(t, "configure.in", "", true)), "contains configure.in")
	assert.False(t, detect(t, Autoconf, srcTop(t, "configure.xxx", "", true)), "contains no configure.{ac,in}")
	assert.False(t, detect(t, Autoconf, srcTop(t, "configure.ac", "src_compile", false)), "contains unused configure.ac")
	// extra: cygautoreconf wins over src_compile, and cmake disables it
	assert.True(t, detect(t, Autoconf, srcTop(t, "configure.xxx", "cygautoreconf\nsrc_compile", false)))
	v := srcTop(t, "configure.ac", "", true)
	v["_cmake_CYGCLASS_"] = "1"
	assert.False(t, detect(t, Autoconf, v))
}

// spec/detector/automake_spec.rb
func TestAutomake(t *testing.T) {
	assert.True(t, detect(t, Automake, srcTop(t, "Makefile.am", "", true)))
	assert.False(t, detect(t, Automake, srcTop(t, "Makefile.xxx", "", true)))
}

func configure(t *testing.T, line string) V {
	t.Helper()
	dir := t.TempDir()
	tu.Puts(t, filepath.Join(dir, "configure.ac"), line)
	return V{"S": dir}
}

func emptyConfigure(t *testing.T) V {
	t.Helper()
	dir := t.TempDir()
	tu.Touch(t, filepath.Join(dir, "configure.ac"))
	return V{"S": dir}
}

// spec/detector/boost.m4_spec.rb
func TestBoostM4(t *testing.T) {
	assert.True(t, detect(t, BoostM4, configure(t, "BOOST_REQUIRED")))
	assert.False(t, detect(t, BoostM4, emptyConfigure(t)))
}

// spec/detector/cmake_spec.rb
func TestCmake(t *testing.T) {
	assert.True(t, detect(t, Cmake, V{"_cmake_CYGCLASS_": "1"}))
	assert.False(t, detect(t, Cmake, V{}))
}

// spec/detector/docbook2X_spec.rb
func TestDocbook2x(t *testing.T) {
	assert.True(t, detect(t, Docbook2x, configure(t, "docbook2x-man")))
	assert.False(t, detect(t, Docbook2x, emptyConfigure(t)))
}

// spec/detector/font-util_spec.rb
func TestFontUtil(t *testing.T) {
	assert.True(t, detect(t, FontUtil, configure(t, "XORG_FONT_MACROS_VERSION")))
	assert.False(t, detect(t, FontUtil, emptyConfigure(t)))
}

func withFile(t *testing.T, name string) V {
	t.Helper()
	dir := t.TempDir()
	tu.Touch(t, filepath.Join(dir, name))
	return V{"S": dir}
}

// spec/detector/gengetopt_spec.rb
func TestGengetopt(t *testing.T) {
	assert.True(t, detect(t, Gengetopt, withFile(t, "foo.ggo")))
	assert.True(t, detect(t, Gengetopt, withFile(t, "foo.ggo.in")))
	assert.False(t, detect(t, Gengetopt, withFile(t, "foo.xxx")))
}

// spec/detector/gettext-devel_spec.rb
func TestGettextDevel(t *testing.T) {
	assert.True(t, detect(t, GettextDevel, configure(t, "AM_GNU_GETTEXT")))
	assert.False(t, detect(t, GettextDevel, emptyConfigure(t)))
}

// spec/detector/gnome-common_spec.rb
func TestGnomeCommon(t *testing.T) {
	assert.True(t, detect(t, GnomeCommon, V{"_gnome2_CYGCLASS_": true}))
	assert.False(t, detect(t, GnomeCommon, V{"foo": "bar"}))
}

// spec/detector/gnulib_spec.rb
func TestGnulib(t *testing.T) {
	dir := t.TempDir()
	tu.Puts(t, filepath.Join(dir, "xezat.cygport"), "gnulib-tools")
	assert.True(t, detect(t, Gnulib, V{"top": dir, "cygportfile": "xezat.cygport"}))
	dir = t.TempDir()
	tu.Touch(t, filepath.Join(dir, "xezat.cygport"))
	assert.False(t, detect(t, Gnulib, V{"top": dir, "cygportfile": "xezat.cygport"}))
}

// spec/detector/gobject-introspection_spec.rb
func TestGobjectIntrospection(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "usr", "lib", "girepository-1.0"), 0o755))
	assert.True(t, detect(t, GobjectIntrospection, V{"D": dir}))
	assert.False(t, detect(t, GobjectIntrospection, V{"D": t.TempDir()}))
}

// spec/detector/halibut_spec.rb
func TestHalibut(t *testing.T) {
	assert.True(t, detect(t, Halibut, withFile(t, "foo.but")))
	assert.False(t, detect(t, Halibut, withFile(t, "foo.xxx")))
}

// spec/detector/libQt5Core-devel_spec.rb
func TestLibqt5coreDevel(t *testing.T) {
	assert.True(t, detect(t, Libqt5coreDevel, V{"_qt5_qmake_CYGCLASS_": "1"}))
	assert.False(t, detect(t, Libqt5coreDevel, V{}))
}

// spec/detector/libtool_spec.rb
func TestLibtool(t *testing.T) {
	assert.True(t, detect(t, Libtool, withFile(t, "ltmain.sh")))
	assert.False(t, detect(t, Libtool, withFile(t, "ltmain.xxx")))
	dir := t.TempDir()
	tu.Puts(t, filepath.Join(dir, "Makefile"), "libtool")
	assert.True(t, detect(t, Libtool, V{"S": dir}))
}

// spec/detector/make_spec.rb
func TestMake(t *testing.T) {
	dir := t.TempDir()
	tu.Touch(t, filepath.Join(dir, "Makefile"))
	assert.True(t, detect(t, Make, V{"B": dir}), "contains Makefile")

	dir = t.TempDir()
	tu.Touch(t, filepath.Join(dir, "makefile"))
	assert.True(t, detect(t, Make, V{"B": dir}), "contains makefile")

	dir = t.TempDir()
	tu.Puts(t, filepath.Join(dir, "xezat.cygport"), "cygmake")
	assert.True(t, detect(t, Make, V{"B": dir, "top": dir, "cygportfile": "xezat.cygport"}), "contains cygmake")

	dir = t.TempDir()
	tu.Touch(t, filepath.Join(dir, "xezat.cygport"))
	assert.False(t, detect(t, Make, V{"B": dir, "top": dir, "cygportfile": "xezat.cygport"}), "contains no makefile")
}

// spec/detector/meson_spec.rb
func TestMeson(t *testing.T) {
	assert.True(t, detect(t, Meson, V{"_meson_CYGCLASS_": "1"}))
	assert.False(t, detect(t, Meson, V{}))
}

// spec/detector/nasm_spec.rb
func TestNasm(t *testing.T) {
	dir := t.TempDir()
	tu.Puts(t, filepath.Join(dir, "meson.build"), "find_program('nasm')")
	assert.True(t, detect(t, Nasm, V{"_meson_CYGCLASS_": "1", "S": dir}))
	assert.False(t, detect(t, Nasm, V{"S": dir}))
}

// spec/detector/ninja_spec.rb
func TestNinja(t *testing.T) {
	assert.True(t, detect(t, Ninja, V{"_meson_CYGCLASS_": "1"}))
	dir := t.TempDir()
	tu.Touch(t, filepath.Join(dir, "build.ninja"))
	assert.True(t, detect(t, Ninja, V{"B": dir}))
	assert.False(t, detect(t, Ninja, V{"B": t.TempDir()}))
}

// spec/detector/python3-docutils_spec.rb
func TestPython3Docutils(t *testing.T) {
	assert.True(t, detect(t, Python3Docutils, configure(t, "AC_CHECK_PROG([RST2MAN], [rst2man])")))
	assert.False(t, detect(t, Python3Docutils, emptyConfigure(t)))

	dir := t.TempDir()
	tu.Puts(t, filepath.Join(dir, "meson.build"), "find_program('rst2man', required: with_man_pages == 'true')")
	assert.True(t, detect(t, Python3Docutils, V{"S": dir, "_meson_CYGCLASS_": true}))

	dir = t.TempDir()
	tu.Touch(t, filepath.Join(dir, "meson.build"))
	assert.False(t, detect(t, Python3Docutils, V{"S": dir, "_meson_CYGCLASS_": true}))
}

// spec/detector/python3_spec.rb
func TestPython3(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "usr", "lib", "python3.12"), 0o755))
	assert.True(t, detect(t, Python3, V{"D": dir}), "has lib")

	dir = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "usr", "lib", "python2.7"), 0o755))
	assert.False(t, detect(t, Python3, V{"D": dir}), "has no lib")

	cases := map[string]bool{
		"#!/usr/bin/env python3.12": true,
		"#!/usr/bin/python3.12":     true,
		"#!/usr/bin/env python3":    true,
		"#!/usr/bin/python3":        true,
		"#!/usr/bin/env python":     true,
		"#!/usr/bin/python":         true,
		"#!/usr/bin/env python2":    false,
		"#!/usr/bin/python2":        false,
	}
	for shebang, want := range cases {
		dir := t.TempDir()
		tu.Puts(t, filepath.Join(dir, "xezat.py"), shebang)
		assert.Equal(t, want, detect(t, Python3, V{"D": dir}), shebang)
	}
}

// spec/detector/waf_spec.rb
func TestWaf(t *testing.T) {
	dir := t.TempDir()
	tu.Touch(t, filepath.Join(dir, "waf"))
	assert.False(t, detect(t, Waf, V{"S": dir, "_waf_CYGCLASS_": "1"}), "contains waf")
	assert.True(t, detect(t, Waf, V{"S": t.TempDir(), "_waf_CYGCLASS_": "1"}), "inherits waf")
	assert.False(t, detect(t, Waf, V{"S": t.TempDir()}), "does not inherit waf")
}

// spec/detector/xorg-util-macros_spec.rb
func TestXorgUtilMacros(t *testing.T) {
	assert.True(t, detect(t, XorgUtilMacros, configure(t, "XORG_MACROS_VERSION")))
	assert.False(t, detect(t, XorgUtilMacros, emptyConfigure(t)))
}

func TestRoundup(t *testing.T) {
	dir := t.TempDir()
	tu.Puts(t, filepath.Join(dir, "x.cygport"), "inherit roundup")
	assert.True(t, detect(t, Roundup, V{"top": dir, "cygportfile": "x.cygport"}))
}

func TestManager(t *testing.T) {
	m := NewManagerWith(map[string]Detector{
		"cmake":   Func(Cmake),
		"libtool": Func(func(xezat.Variables) (bool, error) { return true, nil }),
		"meson":   Func(Meson),
	})
	tools, err := m.Detect(V{"PN": "meson", "_cmake_CYGCLASS_": "1", "_meson_CYGCLASS_": "1"})
	require.NoError(t, err)
	assert.Equal(t, []string{"cmake"}, tools) // libtool removed because of cmake, meson is self
}
