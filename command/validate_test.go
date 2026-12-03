package command

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/pkgconfig"
	tu "github.com/fd00/xezat-go/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "execution expired" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

var _ net.Error = timeoutErr{}

// spec/command/validate_spec.rb
func TestValidateCygportValidChar(t *testing.T) {
	cygport := filepath.Join(t.TempDir(), "foo.cygport")
	tu.Puts(t, cygport, "NAME=foo")
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidateCygport(cygport))
	assert.Equal(t, 0, spy.Count("error"))
}

func TestValidateCygportBOM(t *testing.T) {
	cygport := filepath.Join(t.TempDir(), "foo.cygport")
	tu.Puts(t, cygport, "\xEF\xBB\xBFNAME=foo")
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidateCygport(cygport))
	assert.Equal(t, 1, spy.Count("error"))
}

func TestValidateCategory(t *testing.T) {
	cases := []struct {
		category string
		errors   int
	}{
		{"Text", 0},
		{"Emulators", 1},
		{"Devel Text", 0},
		{"Devel\nText", 0},
	}
	for _, c := range cases {
		spy := tu.UseSpy(t)
		require.NoError(t, NewValidate(nil, "").ValidateCategory(c.category))
		assert.Equal(t, c.errors, spy.Count("error"), c.category)
	}
}

func TestValidateCategoryMixed(t *testing.T) {
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidateCategory("Devel Emulators"))
	assert.Equal(t, 1, spy.CountMsg("error", "    Category is invalid : Emulators"))
}

func TestValidateHomepageTimeout(t *testing.T) {
	v := NewValidate(nil, "")
	v.HTTPGet = func(string) (string, error) { return "", timeoutErr{} }
	spy := tu.UseSpy(t)
	require.NoError(t, v.ValidateHomepage("https://example.com/"))
	assert.Equal(t, 1, spy.Count("warn"))
	assert.Equal(t, 0, spy.Count("error"))
}

func TestValidateHomepageSSL(t *testing.T) {
	v := NewValidate(nil, "")
	v.HTTPGet = func(string) (string, error) { return "", &SSLError{Err: errors.New("bad cert")} }
	assert.Error(t, v.ValidateHomepage("https://example.com/"))
	v.Options = Options{"ignore": true}
	spy := tu.UseSpy(t)
	assert.NoError(t, v.ValidateHomepage("https://example.com/"))
	assert.Equal(t, 1, spy.CountMsg("warn", "      Ignore SSLError"))
}

// spec/command/validate/appstream_spec.rb
func TestValidateAppstreamNoDir(t *testing.T) {
	spy := tu.UseSpy(t)
	NewValidate(nil, "").ValidateAppstreamPath(xezat.Variables{"D": t.TempDir()})
	assert.Equal(t, 0, spy.Count("error"))
}

func TestValidateAppstreamEmptyDir(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "usr", "share", "appdata"), 0o755))
	spy := tu.UseSpy(t)
	NewValidate(nil, "").ValidateAppstreamPath(xezat.Variables{"D": dir})
	assert.Equal(t, 0, spy.Count("error"))
}

func TestValidateAppstreamLegacyFile(t *testing.T) {
	dir := t.TempDir()
	tu.Write(t, filepath.Join(dir, "usr", "share", "appdata", "foo.appdata.xml"), "<component/>")
	spy := tu.UseSpy(t)
	NewValidate(nil, "").ValidateAppstreamPath(xezat.Variables{"D": dir})
	assert.Equal(t, 1, spy.CountMsg("error", "    foo.appdata.xml is in the legacy AppStream path /usr/share/appdata, move it to /usr/share/metainfo"))
}

// spec/command/validate/license_spec.rb
func TestValidateNoLicense(t *testing.T) {
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidateLicense(xezat.Variables{}))
	assert.Equal(t, 2, spy.Count("warn"))
}

func TestValidateValidLicense(t *testing.T) {
	dir := t.TempDir()
	tu.Touch(t, filepath.Join(dir, "0123456789abcdef"))
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidateLicense(xezat.Variables{"LICENSE": "MIT", "S": dir, "LICENSE_URI": "0123456789abcdef"}))
	assert.Equal(t, 2, spy.Count("debug"))
}

func TestValidateValidLicenseHTTPS(t *testing.T) {
	v := NewValidate(nil, "")
	// https://google.com/ answers with a redirect, which Net::HTTP reports as is
	v.HTTPGet = func(string) (string, error) { return "301", nil }
	spy := tu.UseSpy(t)
	require.NoError(t, v.ValidateLicense(xezat.Variables{"LICENSE": "MIT", "S": t.TempDir(), "LICENSE_URI": "https://google.com/"}))
	assert.Equal(t, 2, spy.Count("debug"))
}

func TestValidateInvalidLicense(t *testing.T) {
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidateLicense(xezat.Variables{"LICENSE": "e3b0c44298fc1c14", "S": "9afbf4c8996fb924", "LICENSE_URI": "27ae41e4649b934c"}))
	assert.Equal(t, 2, spy.Count("error"))
}

func TestValidLicenseExpressions(t *testing.T) {
	assert.True(t, ValidLicense("MIT"))
	assert.True(t, ValidLicense("GPL-2.0-or-later"))
	assert.True(t, ValidLicense("MIT OR Apache-2.0"))
	assert.True(t, ValidLicense("GPL-2.0-or-later WITH Classpath-exception-2.0"))
	assert.False(t, ValidLicense("e3b0c44298fc1c14"))
}

// spec/command/validate/pkgconfig_spec.rb
func TestValidatePkgconfigNoPC(t *testing.T) {
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidatePkgconfig(xezat.Variables{"D": t.TempDir(), "PN": "2f1c6e0e7d3f4a5b", "PV": "1.6.37"}, "11"))
	assert.Equal(t, 0, spy.Count("debug"))
}

func pcContent(version string) string {
	return `        prefix=/usr/local/Cellar/libpng/1.6.37
        exec_prefix=${prefix}
        libdir=${exec_prefix}/lib
        includedir=${prefix}/include/libpng16

        Name: libpng
        Description: Loads and saves PNG files
        Version: ` + version + `
        Requires: zlib
        Libs: -L${libdir} -lpng16
        Libs.private: -lz
        Cflags: -I${includedir}
`
}

// The Ruby spec relies on the host's zlib.pc; provide one so the result does not depend on it.
func withZlib(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	tu.Write(t, filepath.Join(dir, "zlib.pc"), "prefix=/usr\nlibdir=${prefix}/lib/zlib-test\nincludedir=${prefix}/include\n\nName: zlib\nVersion: 1.3\nLibs: -L${libdir} -lz\nCflags: -I${includedir}\n")
	pkgconfig.ResetPaths()
	pkgconfig.AddPath(dir)
	t.Cleanup(pkgconfig.ResetPaths)
}

func TestValidatePkgconfigHasPC(t *testing.T) {
	withZlib(t)
	dir := t.TempDir()
	vars := xezat.Variables{"D": dir, "PN": "6d1f8a3b2c4e5f70", "PV": []string{"42"}}
	tu.Write(t, filepath.Join(dir, "usr", "lib", "pkgconfig", "6d1f8a3b2c4e5f70.pc"), pcContent("42"))
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidatePkgconfig(vars, "11"))
	assert.Equal(t, 4, spy.Count("debug"))
}

func TestValidatePkgconfigVersionDiffers(t *testing.T) {
	withZlib(t)
	dir := t.TempDir()
	vars := xezat.Variables{"D": dir, "PN": "7e2a9b4c3d5f6a81", "PV": []string{"42"}}
	tu.Write(t, filepath.Join(dir, "usr", "lib", "pkgconfig", "7e2a9b4c3d5f6a81.pc"), pcContent("9999"))
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidatePkgconfig(vars, "11"))
	assert.Equal(t, 4, spy.Count("debug"))
	assert.Equal(t, 3, spy.Count("error")) // modversion, -lpng16 and -lz
}

func TestValidateLibs(t *testing.T) {
	dir := t.TempDir()
	tu.Touch(t, filepath.Join(dir, "usr", "lib", "libfoo.dll.a"))
	spy := tu.UseSpy(t)
	NewValidate(nil, "").ValidateLibs(xezat.Variables{"D": dir}, "-L/usr/lib -lfoo -lnosuchlib12345", "11")
	assert.Equal(t, 1, spy.CountMsg("debug", "        foo -> $D/usr/lib/libfoo.dll.a"))
	assert.Equal(t, 1, spy.CountMsg("error", "        nosuchlib12345 not found"))
}

func TestValidateConfigScript(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "usr", "bin", "foo-config")
	tu.Write(t, script, "#!/bin/sh\ncase \"$1\" in\n--version) echo 1.2.3;;\n--cflags) echo -I/usr/include/foo;;\n--libs) echo -lfoo;;\n*) exit 1;;\nesac\n")
	require.NoError(t, os.Chmod(script, 0o755))
	tu.Touch(t, filepath.Join(dir, "usr", "lib", "libfoo.dll.a"))
	spy := tu.UseSpy(t)
	require.NoError(t, NewValidate(nil, "").ValidateConfig(xezat.Variables{"D": dir, "PV": []string{"1.2.3+git20200101", "1"}}, "11"))
	assert.Equal(t, 1, spy.CountMsg("debug", "      modversion = 1.2.3"))
	assert.Equal(t, 1, spy.CountMsg("warn", "       cxxflags not supported"))
	assert.Equal(t, 0, spy.Count("error"))
}
