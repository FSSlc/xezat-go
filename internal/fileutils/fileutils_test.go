package fileutils

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopy(t *testing.T) {
	src := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(src, "pkg", "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(src, "pkg", "sub", "a"), []byte("a"), 0o644))
	dst := t.TempDir()

	var buf bytes.Buffer
	require.NoError(t, CpR(filepath.Join(src, "pkg"), dst, Opts{Noop: true, Verbose: true, Out: &buf}))
	assert.Equal(t, "cp -r "+filepath.Join(src, "pkg")+" "+dst+"\n", buf.String())
	assert.NoFileExists(t, filepath.Join(dst, "pkg", "sub", "a"))

	require.NoError(t, CpR(filepath.Join(src, "pkg"), dst, Opts{}))
	assert.FileExists(t, filepath.Join(dst, "pkg", "sub", "a"))

	require.NoError(t, MkdirP(filepath.Join(dst, "x", "y"), Opts{}))
	require.NoError(t, Cp(filepath.Join(src, "pkg", "sub", "a"), filepath.Join(dst, "x", "y"), Opts{}))
	assert.FileExists(t, filepath.Join(dst, "x", "y", "a"))
}
