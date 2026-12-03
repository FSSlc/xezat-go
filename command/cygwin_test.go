package command

// Exercises the Cygwin path layer on any OS: a fake mount table maps the
// POSIX prefix /cyg onto a real temporary directory, so every cygport
// variable below is a POSIX path that only resolves through the layer,
// just like /usr/src/... does for the Windows build on Cygwin.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/detector"
	"github.com/fd00/xezat-go/generator"
	"github.com/fd00/xezat-go/internal/cygpath"
	"github.com/fd00/xezat-go/internal/fileutils"
	"github.com/fd00/xezat-go/internal/fsutil"
	tu "github.com/fd00/xezat-go/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withMount(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	cygpath.SetConverter(cygpath.NewConverter([]cygpath.Mount{{Native: root, Posix: "/cyg"}}, ""))
	t.Cleanup(func() { cygpath.SetConverter(nil) })
	return root
}

func TestCygwinLayerFsutil(t *testing.T) {
	root := withMount(t)
	tu.Write(t, filepath.Join(root, "src", "a", "configure.ac"), "AC_OUTPUT\n")
	assert.True(t, fsutil.Exists("/cyg/src/a/configure.ac"))
	assert.True(t, fsutil.IsDir("/cyg/src"))
	all, err := fsutil.FindAll("/cyg/src")
	require.NoError(t, err)
	assert.Equal(t, []string{"/cyg/src", "/cyg/src/a", "/cyg/src/a/configure.ac"}, all)
	m, err := fsutil.Glob("/cyg/src/a/*.ac")
	require.NoError(t, err)
	assert.Equal(t, []string{"/cyg/src/a/configure.ac"}, m)
	require.NoError(t, fsutil.AtomicWrite("/cyg/out.txt", []byte("x")))
	assert.FileExists(t, filepath.Join(root, "out.txt"))
	assert.Equal(t, "/cyg/x", fsutil.ExpandPath("/cyg/src/../x"))
}

func TestCygwinLayerDetectors(t *testing.T) {
	root := withMount(t)
	tu.Write(t, filepath.Join(root, "S", "configure.ac"), "AM_GNU_GETTEXT\nXORG_MACROS_VERSION\n")
	tu.Touch(t, filepath.Join(root, "S", "Makefile.am"))
	tu.Touch(t, filepath.Join(root, "S", "doc", "x.but"))
	tu.Touch(t, filepath.Join(root, "B", "Makefile"))
	tu.Puts(t, filepath.Join(root, "top", "foo.cygport"), "inherit roundup")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "D", "usr", "lib", "python3.12"), 0o755))
	vars := xezat.Variables{"PN": "foo", "S": "/cyg/S", "B": "/cyg/B", "D": "/cyg/D", "top": "/cyg/top", "cygportfile": "foo.cygport"}
	tools, err := detector.NewManager().Detect(vars)
	require.NoError(t, err)
	assert.Equal(t, []string{"autoconf", "automake", "gettext-devel", "halibut", "make", "python3", "roundup", "xorg-util-macros"}, tools)
}

func TestCygwinLayerBump(t *testing.T) {
	root := withMount(t)
	tu.Write(t, filepath.Join(root, "T", ".foo.lst"), "usr/bin/foo.exe\nusr/lib/\n")
	tu.Touch(t, filepath.Join(root, "S", "main.c"))
	tu.Touch(t, filepath.Join(root, "D", "usr", "lib", "debug", "usr", "bin", "foo.exe.dbg"))
	tu.Touch(t, filepath.Join(root, "D", "usr", "bin", "foo.exe"))
	b := NewBump(nil, "")

	files, err := b.GetFiles(xezat.Variables{"PN": "foo", "pkg_name": []string{"foo"}, "T": "/cyg/T"})
	require.NoError(t, err)
	assert.Equal(t, []string{"/usr/bin/foo.exe", "/usr/share/doc/Cygwin/foo.README"}, files["foo"])

	langs, err := b.GetLanguages("/cyg/S")
	require.NoError(t, err)
	assert.Equal(t, []string{"C"}, langs)

	var objdumped string
	b.Objdump = func(f string) string { objdumped = f; return objdump }
	langs, err = b.GetLanguagesFromDebuginfo(xezat.Variables{"D": "/cyg/D", "PF": "foo-1.0-1"})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"C", "C++"}, langs)
	assert.Equal(t, "/cyg/D/usr/lib/debug/usr/bin/foo.exe.dbg", objdumped) // objdump gets the POSIX path

	var env map[string]string
	b.Run = func(e map[string]string, name string, args ...string) (RunResult, error) {
		env = e
		return RunResult{Success: true}, nil
	}
	_, err = b.InvokeCygportDep(xezat.Variables{"D": "/cyg/D"}, "foo.cygport")
	require.NoError(t, err)
	assert.Equal(t, root+"/D/usr/bin;"+os.Getenv("PATH"), env["PATH"]) // Windows-style PATH for Cygwin to convert

	readme := "/cyg/C/README"
	require.NoError(t, fsutil.MkdirAll("/cyg/C", 0o755))
	c, err := b.GetChangelog(xezat.Variables{"PVR": "1.0-1"}, nil, readme)
	require.NoError(t, err)
	assert.Equal(t, 1, c.Len())
}

func TestCygwinLayerValidateAndGenerate(t *testing.T) {
	root := withMount(t)
	tu.Write(t, filepath.Join(root, "D", "usr", "lib", "pkgconfig", "foo.pc"), "prefix=/usr\nlibdir=${prefix}/lib\nName: foo\nVersion: 1.0\nLibs: -L${libdir} -lfoo\nCflags: -I${prefix}/include\n")
	tu.Touch(t, filepath.Join(root, "D", "usr", "lib", "libfoo.dll.a"))
	tu.Touch(t, filepath.Join(root, "D", "usr", "share", "appdata", "foo.appdata.xml"))
	spy := tu.UseSpy(t)
	v := NewValidate(nil, "")
	vars := xezat.Variables{"D": "/cyg/D", "PV": []string{"1.0", "1"}, "S": "/cyg/S", "LICENSE": "MIT", "LICENSE_URI": "COPYING"}
	require.NoError(t, v.ValidatePkgconfig(vars, "14"))
	assert.Equal(t, 1, spy.CountMsg("debug", "        foo -> $D/usr/lib/libfoo.dll.a"))
	v.ValidateAppstreamPath(vars)
	assert.Equal(t, 1, spy.CountMsg("error", "    foo.appdata.xml is in the legacy AppStream path /usr/share/appdata, move it to /usr/share/metainfo"))
	tu.Touch(t, filepath.Join(root, "S", "COPYING"))
	require.NoError(t, v.ValidateLicense(vars))
	assert.Equal(t, 1, spy.CountMsg("debug", "    LICENSE_URI = COPYING"))

	tu.Write(t, filepath.Join(root, "S", "configure.ac"), "AC_OUTPUT\n")
	tu.Touch(t, filepath.Join(root, "S", "Makefile.am"))
	g := generator.NewPkgconfig(nil, "")
	gv := xezat.Variables{"S": "/cyg/S", "PN": "foo"}
	require.NoError(t, g.GeneratePkgConfig(gv, generator.Options{}))
	require.NoError(t, g.AppendCommandsToAutotools(gv, generator.Options{}))
	assert.FileExists(t, filepath.Join(root, "S", "foo.pc.in"))
	ac, _ := os.ReadFile(filepath.Join(root, "S", "configure.ac"))
	assert.Equal(t, "AC_CONFIG_FILES([foo.pc])\nAC_OUTPUT\n", string(ac))
}

func TestCygwinLayerCopy(t *testing.T) {
	root := withMount(t)
	tu.Write(t, filepath.Join(root, "dist", "foo", "foo-1.0-1.tar.xz"), "x")
	require.NoError(t, fileutils.MkdirP("/cyg/release", fileutils.Opts{}))
	require.NoError(t, fileutils.CpR("/cyg/dist/foo", "/cyg/release", fileutils.Opts{}))
	assert.FileExists(t, filepath.Join(root, "release", "foo", "foo-1.0-1.tar.xz"))
	require.NoError(t, fileutils.Cp("/cyg/dist/foo/foo-1.0-1.tar.xz", "/cyg/release", fileutils.Opts{}))
	assert.FileExists(t, filepath.Join(root, "release", "foo-1.0-1.tar.xz"))
}

func TestCygwinLayerPackagesAndCygclasses(t *testing.T) {
	root := withMount(t)
	tu.Write(t, filepath.Join(root, "etc", "setup", "installed.db"), "INSTALLED.DB 3\nfoo foo-1.0-1.tar.bz2 0\n")
	pkgs, err := xezat.GetPackages("/cyg/etc/setup/installed.db")
	require.NoError(t, err)
	assert.Equal(t, "foo-1.0-1", pkgs["foo"])
	tu.Write(t, filepath.Join(root, "cygclass", "git.cygclass"), "readonly -f git_fetch\n")
	m, err := xezat.NewCygclassManager("/cyg/cygclass")
	require.NoError(t, err)
	assert.True(t, m.IsVCS("git"))
}
