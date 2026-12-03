package generator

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

// spec/command/generate/cmake_spec.rb
func TestGenerateCMakeLists(t *testing.T) {
	dir := t.TempDir()
	vars := xezat.Variables{"S": dir, "PN": "3c9d0e1f2a3b4c5d", "PV": "1.2.3", "SUMMARY": "summary", "HOMEPAGE": "https://example.com/"}
	require.NoError(t, NewCMake(nil, "").GenerateCMakeLists(vars, Options{}))
	assert.FileExists(t, filepath.Join(dir, "CMakeLists.txt"))

	err := NewCMake(nil, "").GenerateCMakeLists(vars, Options{})
	assert.ErrorIs(t, err, xezat.ErrUnregeneratableConfiguration)
	assert.NoError(t, NewCMake(nil, "").GenerateCMakeLists(vars, Options{"overwrite": true}))
}

func TestGenerateCMakeListsSrcdir(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755))
	vars := xezat.Variables{"S": dir, "CYGCMAKE_SOURCE": "/nonexistent", "PN": "foo", "PV": []string{"1.0"}}
	require.NoError(t, NewCMake(nil, "").GenerateCMakeLists(vars, Options{"srcdir": "sub"}))
	assert.FileExists(t, filepath.Join(dir, "sub", "CMakeLists.txt"))
}

func TestGeneratePkgconfigAutotools(t *testing.T) {
	dir := t.TempDir()
	tu.Write(t, filepath.Join(dir, "configure.ac"), "AC_INIT([foo], [1.0])\nAC_OUTPUT\n")
	tu.Write(t, filepath.Join(dir, "Makefile.am"), "SUBDIRS = src\n")
	vars := xezat.Variables{"S": dir, "PN": "libfoo", "SUMMARY": "Foo"}
	g := NewPkgconfig(nil, "")
	require.NoError(t, g.GeneratePkgConfig(vars, Options{}))
	require.NoError(t, g.AppendCommandsToAutotools(vars, Options{}))

	pc, _ := os.ReadFile(filepath.Join(dir, "libfoo.pc.in"))
	assert.Contains(t, string(pc), "Libs: -L${libdir} -lfoo\n")
	ac, _ := os.ReadFile(filepath.Join(dir, "configure.ac"))
	assert.Equal(t, "AC_INIT([foo], [1.0])\nAC_CONFIG_FILES([libfoo.pc])\nAC_OUTPUT\n", string(ac))
	am, _ := os.ReadFile(filepath.Join(dir, "Makefile.am"))
	assert.Equal(t, "SUBDIRS = src\n\npkgconfigdir = $(libdir)/pkgconfig\npkgconfig_DATA = $(PACKAGE).pc\n", string(am))

	// running again changes nothing
	require.NoError(t, g.AppendCommandsToAutotools(vars, Options{}))
	ac2, _ := os.ReadFile(filepath.Join(dir, "configure.ac"))
	assert.Equal(t, string(ac), string(ac2))
	assert.ErrorIs(t, g.GeneratePkgConfig(vars, Options{}), xezat.ErrUnregeneratableConfiguration)
}

func TestGeneratePkgconfigNoAutotools(t *testing.T) {
	err := NewPkgconfig(nil, "").AppendCommandsToAutotools(xezat.Variables{"S": t.TempDir(), "PN": "foo"}, Options{})
	assert.ErrorIs(t, err, xezat.ErrAutotoolsFileNotFound)
}

func TestGeneratePkgconfigCMake(t *testing.T) {
	dir := t.TempDir()
	tu.Write(t, filepath.Join(dir, "CMakeLists.txt"), "project(foo)\n")
	vars := xezat.Variables{"S": dir, "PN": "foo", "_cmake_CYGCLASS_": "1"}
	g := NewPkgconfig(nil, "")
	require.NoError(t, g.AppendCommandsToCMakeLists(vars, Options{}))
	require.NoError(t, g.AppendCommandsToCMakeLists(vars, Options{}))
	got, _ := os.ReadFile(filepath.Join(dir, "CMakeLists.txt"))
	expected, err := g.GetCMakeLists(vars)
	require.NoError(t, err)
	assert.Equal(t, "project(foo)\n"+expected, string(got))
}
