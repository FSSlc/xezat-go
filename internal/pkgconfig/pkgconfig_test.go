package pkgconfig

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, path, s string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(s), 0o644))
}

func TestPackage(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "foo.pc"), `prefix=/opt/foo
exec_prefix=${prefix}
libdir=${exec_prefix}/lib # comment
includedir=${prefix}/include

Name: foo
Description: Foo
Version: 1.2.3
Requires: bar >= 1.0
Requires.private: baz
Libs: -L${libdir} -lfoo \
  -lm
Cflags: -I${includedir} -DFOO -DFOO
`)
	write(t, filepath.Join(dir, "bar.pc"), "Name: bar\nVersion: 1.0\nLibs: -L/usr/lib -lbar\nCflags: -I/usr/include -I/opt/bar/include\n")
	write(t, filepath.Join(dir, "baz.pc"), "Name: baz\nVersion: 2\nLibs: -lbaz\nCflags: -DBAZ\n")
	ResetPaths()
	AddPath(dir)
	defer ResetPaths()

	p := New("foo")
	require.True(t, p.Exist())
	v, err := p.Modversion()
	require.NoError(t, err)
	assert.Equal(t, "1.2.3", v)
	prefix, ok, err := p.Variable("prefix")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "/opt/foo", prefix)
	libdir, _, _ := p.Variable("libdir")
	assert.Equal(t, "/opt/foo/lib", libdir)

	libs, err := p.Libs()
	require.NoError(t, err)
	assert.Equal(t, "-lbar -L/opt/foo/lib -lfoo -lm", libs)

	cflags, err := p.Cflags()
	require.NoError(t, err)
	assert.Equal(t, "-I/opt/foo/include -I/opt/bar/include -DFOO -DBAZ", cflags)

	_, err = New("nosuchpackage-xyz").Modversion()
	var nf *NotFoundError
	assert.ErrorAs(t, err, &nf)
}
