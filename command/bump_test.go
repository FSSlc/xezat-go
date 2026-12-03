package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fd00/xezat-go"
	tu "github.com/fd00/xezat-go/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// objdump --dwarf=info --dwarf-depth=1 of a DLL built from C and C++ sources
// and linked with the Cygwin startup code
const objdump = `Contents of the .debug_info section:

  Compilation Unit @ offset 0:
   Length:        0x1d2 (32-bit)
   Version:       5
   Unit Type:     DW_UT_compile (1)
   Abbrev Offset: 0
   Pointer Size:  8
 <0><c>: Abbrev Number: 30 (DW_TAG_compile_unit)
    <d>   DW_AT_producer    : (indirect string, offset: 0x2a6): GNU C++17 14.4.0 -mtune=generic -march=x86-64 -ggdb -O2
    <11>   DW_AT_language    : 33	(C++14)
    <12>   DW_AT_name        : (indirect line string, offset: 0x0): /usr/src/debug/foo-1.0-1/src/foo.cpp
    <16>   DW_AT_comp_dir    : (indirect line string, offset: 0x2b): /usr/src/debug/foo-1.0-1/build/src
  Compilation Unit @ offset 0x1d6:
 <0><1e2>: Abbrev Number: 12 (DW_TAG_compile_unit)
    <1e3>   DW_AT_producer    : (indirect string, offset: 0x4f1): GNU C11 14.4.0 -mtune=generic -march=x86-64 -ggdb -O2
    <1e7>   DW_AT_language    : 29	(C11)
    <1e8>   DW_AT_name        : (indirect line string, offset: 0x51): ../src/bar.c
    <1ec>   DW_AT_comp_dir    : (indirect line string, offset: 0x5e): /usr/src/debug/foo-1.0-1/build
  Compilation Unit @ offset 0x3a0:
 <0><3ac>: Abbrev Number: 12 (DW_TAG_compile_unit)
    <3ad>   DW_AT_producer    : (indirect string, offset: 0x6a3): GNU C17 14.4.0 -mtune=generic -march=x86-64 -g -O2
    <3b1>   DW_AT_language    : 29	(C11)
    <3b2>   DW_AT_name        : (indirect line string, offset: 0x8c): /usr/src/debug/cygwin-3.6.11-1/winsup/cygwin/lib/premain0.c
    <3b6>   DW_AT_comp_dir    : (indirect line string, offset: 0xc8): /usr/src/debug/cygwin-3.6.11-1/x86_64-pc-cygwin/winsup/cygwin
  Compilation Unit @ offset 0x412:
 <0><41e>: Abbrev Number: 12 (DW_TAG_compile_unit)
    <41f>   DW_AT_producer    : (indirect string, offset: 0x6a3): GNU C++17 14.4.0 -mtune=generic -march=x86-64 -g -O2
    <423>   DW_AT_language    : 33	(C++14)
    <424>   DW_AT_name        : (indirect line string, offset: 0xf4): /usr/src/debug/cygwin-3.6.11-1/winsup/cygwin/lib/dll_main.cc
    <428>   DW_AT_comp_dir    : (indirect line string, offset: 0xc8): /usr/src/debug/cygwin-3.6.11-1/x86_64-pc-cygwin/winsup/cygwin
`

func debuginfoVariables(t *testing.T, dbgs ...string) xezat.Variables {
	t.Helper()
	dir := t.TempDir()
	for _, dbg := range dbgs {
		tu.Touch(t, filepath.Join(dir, "usr", "lib", "debug", "usr", "bin", dbg))
	}
	return xezat.Variables{"D": dir, "PF": "foo-1.0-1"}
}

// spec/command/bump/compiler_spec.rb
func TestBumpCompilersC(t *testing.T) {
	got, err := NewBump(nil, "").GetCompilers([]string{"C"}, nil)
	require.NoError(t, err)
	assert.Subset(t, got, []string{"binutils", "gcc-core"})
}

func TestBumpCompilersCxxWithoutGccCore(t *testing.T) {
	got, err := NewBump(nil, "").GetCompilers([]string{"C++"}, nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"binutils", "gcc-g++"}, got)
}

func TestBumpCompilersFromCompiledFiles(t *testing.T) {
	got, err := NewBump(nil, "").GetCompilersFromFiles(debuginfoVariables(t), nil, map[string][]string{"foo": {"/usr/bin/foo.exe"}})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"binutils", "gcc-core"}, got)
}

func TestBumpCompilersFortranFromRuntimes(t *testing.T) {
	got, err := NewBump(nil, "").GetCompilersFromFiles(debuginfoVariables(t), []string{"libgfortran5"}, map[string][]string{"foo": {"/usr/share/foo/foo.txt"}})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"binutils", "gcc-core", "gcc-fortran"}, got)
}

func TestBumpCompilersNothingFromScripts(t *testing.T) {
	got, err := NewBump(nil, "").GetCompilersFromFiles(debuginfoVariables(t), nil, map[string][]string{"foo": {"/usr/bin/foo", "/usr/share/foo/foo.py"}})
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestBumpLanguagesFromDebuginfoIgnoringStartupCode(t *testing.T) {
	b := NewBump(nil, "")
	b.Objdump = func(string) string { return objdump }
	got, err := b.GetLanguagesFromDebuginfo(debuginfoVariables(t, "cygfoo-1.dll.dbg"))
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"C", "C++"}, got)
}

func TestBumpOnlyCxxWhenOnlyStartupCodeIsC(t *testing.T) {
	b := NewBump(nil, "")
	cppOnly := strings.Replace(objdump, "../src/bar.c", "/usr/src/debug/cygwin-3.6.11-1/winsup/cygwin/lib/premain1.c", 1)
	b.Objdump = func(string) string { return cppOnly }
	got, err := b.GetCompilersFromFiles(debuginfoVariables(t, "cygfoo-1.dll.dbg"), nil, map[string][]string{"foo": {"/usr/bin/cygfoo-1.dll"}})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"binutils", "gcc-g++"}, got)
}

func TestBumpFortranFromDebuginfo(t *testing.T) {
	b := NewBump(nil, "")
	fortran := strings.Replace(strings.Replace(objdump, "GNU C++17 14.4.0", "GNU Fortran2008 14.4.0", 1), "33\t(C++14)", "35\t(Fortran 08)", 1)
	b.Objdump = func(string) string { return fortran }
	got, err := b.GetLanguagesFromDebuginfo(debuginfoVariables(t, "cygfoo-1.dll.dbg"))
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"C", "Fortran"}, got)
}

// spec/command/bump/cygport_dep_spec.rb
type recordedRun struct {
	env  map[string]string
	name string
	args []string
}

func depBump(t *testing.T, files []string, result RunResult) (*Bump, *recordedRun) {
	t.Helper()
	b := NewBump(nil, "")
	rec := &recordedRun{}
	b.Find = func(root string) ([]string, error) {
		assert.Equal(t, "/tmp/test_install", root)
		return files, nil
	}
	b.Run = func(env map[string]string, name string, args ...string) (RunResult, error) {
		rec.env, rec.name, rec.args = env, name, args
		return result, nil
	}
	return b, rec
}

const cygportFile = "/path/to/package.cygport"

var depVars = xezat.Variables{"D": "/tmp/test_install"}

func TestCygportDepBuildsPath(t *testing.T) {
	b, rec := depBump(t, []string{
		"/tmp/test_install/usr/bin/foo.exe",
		"/tmp/test_install/usr/lib/bar.dll",
		"/tmp/test_install/usr/share/doc/readme.txt",
	}, RunResult{Stdout: "dependency output", Success: true})
	out, err := b.InvokeCygportDep(depVars, cygportFile)
	require.NoError(t, err)
	assert.Equal(t, "dependency output", out)
	assert.Equal(t, map[string]string{"PATH": "/tmp/test_install/usr/bin:/tmp/test_install/usr/lib:" + os.Getenv("PATH")}, rec.env)
	assert.Equal(t, "bash", rec.name)
	assert.Equal(t, []string{filepath.Join(xezat.DataDir(), "cygport.sh"), cygportFile, "dep"}, rec.args)
}

func TestCygportDepIncludesSo(t *testing.T) {
	b, rec := depBump(t, []string{"/tmp/test_install/usr/lib/plugin.so"}, RunResult{Stdout: "result", Success: true})
	out, err := b.InvokeCygportDep(depVars, cygportFile)
	require.NoError(t, err)
	assert.Equal(t, "result", out)
	assert.Equal(t, "/tmp/test_install/usr/lib:"+os.Getenv("PATH"), rec.env["PATH"])
}

func TestCygportDepRemovesDuplicates(t *testing.T) {
	b, rec := depBump(t, []string{
		"/tmp/test_install/usr/bin/foo.exe",
		"/tmp/test_install/usr/bin/bar.exe",
		"/tmp/test_install/usr/lib/baz.dll",
	}, RunResult{Stdout: "output", Success: true})
	_, err := b.InvokeCygportDep(depVars, cygportFile)
	require.NoError(t, err)
	assert.Equal(t, "/tmp/test_install/usr/bin:/tmp/test_install/usr/lib:"+os.Getenv("PATH"), rec.env["PATH"])
}

func TestCygportDepWarnsOnStderr(t *testing.T) {
	b, _ := depBump(t, nil, RunResult{Stdout: "output", Stderr: "warning message", Success: true})
	spy := tu.UseSpy(t)
	_, err := b.InvokeCygportDep(depVars, cygportFile)
	require.NoError(t, err)
	assert.Equal(t, 1, spy.CountMsg("warn", "    Stderr = warning message"))
}

func TestCygportDepFails(t *testing.T) {
	b, _ := depBump(t, nil, RunResult{Stderr: "error message", Success: false})
	_, err := b.InvokeCygportDep(depVars, cygportFile)
	var perr *xezat.CygportProcessError
	require.ErrorAs(t, err, &perr)
	assert.Equal(t, "error message", perr.Error())
}

// spec/command/bump/file_spec.rb
func TestBumpGetFiles(t *testing.T) {
	dir := t.TempDir()
	tu.Write(t, filepath.Join(dir, ".foo.lst"), "usr/bin/foo.exe\nusr/lib/\n")
	tu.Write(t, filepath.Join(dir, ".libfoo0.lst"), "usr/bin/cygfoo-0.dll\n")
	got, err := NewBump(nil, "").GetFiles(xezat.Variables{"PN": "foo", "pkg_name": []string{"foo", "libfoo0"}, "T": dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"/usr/bin/foo.exe", "/usr/share/doc/Cygwin/foo.README"}, got["foo"])
	assert.Equal(t, []string{"/usr/bin/cygfoo-0.dll"}, got["libfoo0"])

	_, err = NewBump(nil, "").GetFiles(xezat.Variables{"PN": "foo", "pkg_name": []string{"bar"}, "T": dir})
	assert.ErrorIs(t, err, xezat.ErrIllegalState)
}

// spec/command/bump/language_spec.rb
func TestBumpLanguages(t *testing.T) {
	cases := []struct {
		file, content string
		want          []string
	}{
		{"test.cpp", "", []string{"C++"}},
		{"test.f77", "PROGRAM HELLO\nPRINT *, 'HELLO, WORLD!'\nEND PROGRAM HELLO\n", []string{"Fortran"}},
		{"test.f90", "        program hello\n          print *, 'Hello World!'\n        end program hello\n", []string{"Fortran Free Form"}},
		{"test.l", "", []string{"Lex"}},
		{"test.proto", "", nil},
		{"test.inc", "", nil},
	}
	for _, c := range cases {
		dir := t.TempDir()
		tu.Write(t, filepath.Join(dir, c.file), c.content)
		got, err := NewBump(nil, "").GetLanguages(dir)
		require.NoError(t, err)
		if c.want == nil {
			assert.Empty(t, got, c.file)
		} else {
			assert.ElementsMatch(t, c.want, got, c.file)
		}
	}
}

// spec/command/bump/runtime_packages_spec.rb
func runtimeBump(out string) *Bump {
	b := NewBump(nil, "")
	b.CygportDep = func(xezat.Variables, string) (string, error) { return out, nil }
	return b
}

func TestBumpRuntimePackages(t *testing.T) {
	got, err := runtimeBump("  cygwin-3-1\n  foo-4-1\n").GetRuntimePackages(xezat.Variables{}, nil, "")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"cygwin-3-1", "foo-4-1"}, got)
}

func TestBumpRuntimePackagesLibssl10(t *testing.T) {
	got, err := runtimeBump("  cygwin-3-1\n  libssl-devel-1.1.1f-1\n").GetRuntimePackages(
		xezat.Variables{"BUILD_REQUIRES": "libssl1.0-devel"},
		xezat.Packages{"libssl1.0-devel": "libssl1.0-devel-1.0.2t-1", "libssl-devel": "libssl-devel-1.1.1f-1"}, "")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"cygwin-3-1"}, got)
}

func TestBumpRuntimePackagesPseudo(t *testing.T) {
	cases := []struct {
		pseudo string
		pkgs   xezat.Packages
		want   string
	}{
		{"python3", xezat.Packages{"python3": "python3-3.12.12-1"}, "python3-3.12.12-1"},
		{"perl5_040", xezat.Packages{"perl_base": "perl-5.40.1-1"}, "perl-5.40.1-1"},
		{"ruby_34", xezat.Packages{"ruby": "ruby-3.4.7-2"}, "ruby-3.4.7-2"},
	}
	for _, c := range cases {
		got, err := runtimeBump("  cygwin-3-1\n  "+c.pseudo+"\n").GetRuntimePackages(xezat.Variables{}, c.pkgs, "")
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"cygwin-3-1", c.want}, got, c.pseudo)
	}
}

func TestBumpRuntimePackagesSkipsNoticeAndAddsRequires(t *testing.T) {
	got, err := runtimeBump("*** Info: foo\n  cygwin-3-1\n").GetRuntimePackages(
		xezat.Variables{"REQUIRES": "bash"}, xezat.Packages{"bash": "bash-5.2-1"}, "")
	require.NoError(t, err)
	assert.Equal(t, []string{"", "bash-5.2-1", "cygwin-3-1"}, got) // like Ruby, the removed line leaves an empty entry
}

// spec/command/bump/src_uri_spec.rb
func TestBumpSrcURITarball(t *testing.T) {
	m, err := xezat.NewCygclassManager(tu.CygclassDir())
	require.NoError(t, err)
	got, err := NewBump(nil, "").GetSrcURI(xezat.Variables{"SRC_URI": "https://example.com/ https://example.net/"}, m)
	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestBumpSrcURIGit(t *testing.T) {
	m, err := xezat.NewCygclassManager(tu.CygclassDir())
	require.NoError(t, err)
	got, err := NewBump(nil, "").GetSrcURI(xezat.Variables{"GIT_URI": "https://github.com/fd00/xezat.git", "_git_CYGCLASS_": 1}, m)
	require.NoError(t, err)
	assert.Len(t, got, 1)
}

// changelog handling (lib/xezat/command/bump/changelog.rb)
func TestBumpChangelog(t *testing.T) {
	b := NewBump(nil, "")
	readme := filepath.Join(t.TempDir(), "README")

	c, err := b.GetChangelog(xezat.Variables{"PVR": "1.0-1"}, nil, readme)
	require.NoError(t, err)
	log, _ := c.Get("1.0-1")
	assert.Equal(t, "Initial release by fd0 <https://github.com/fd00/>", log)

	tu.Write(t, readme, "Port Notes:\n\n----- version 1.0-1 -----\nInitial release.\n")
	c, err = b.GetChangelog(xezat.Variables{"PVR": "1.0-1"}, nil, readme)
	require.NoError(t, err)
	log, _ = c.Get("1.0-1")
	assert.Equal(t, "Initial release.", log, "initial release protected")

	c, err = b.GetChangelog(xezat.Variables{"PVR": "1.1-1"}, Options{"message": "New upstream."}, readme)
	require.NoError(t, err)
	log, _ = c.Get("1.1-1")
	assert.Equal(t, "New upstream.", log)
}

func TestBumpDevelopmentPackages(t *testing.T) {
	src := t.TempDir()
	tu.Touch(t, filepath.Join(src, "main.c"))
	tu.Touch(t, filepath.Join(src, "extra.cpp"))
	b := NewBump(nil, "")
	b.Detect = func(xezat.Variables) ([]string, error) { return []string{"autoconf", "libtool"}, nil }
	pkgs := xezat.Packages{
		"autoconf": "autoconf-15-1", "binutils": "binutils-2.45-1", "cygport": "cygport-0.37-1",
		"gcc-core": "gcc-core-14.4.0-1", "libtool": "libtool-2.5-1", "zlib-devel": "zlib-devel-1.3-1",
	}
	got, err := b.GetDevelopmentPackages(xezat.Variables{"S": src, "BUILD_REQUIRES": "zlib-devel"}, pkgs, nil, map[string][]string{})
	require.NoError(t, err)
	assert.Equal(t, []string{"autoconf-15-1", "binutils-2.45-1", "cygport-0.37-1", "gcc-core-14.4.0-1", "libtool-2.5-1", "zlib-devel-1.3-1"}, got)

	_, err = b.GetDevelopmentPackages(xezat.Variables{"S": src, "BUILD_REQUIRES": "nosuchpkg"}, pkgs, nil, map[string][]string{})
	assert.Error(t, err)
}
