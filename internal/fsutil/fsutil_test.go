package fsutil

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestJoin(t *testing.T) {
	assert.Equal(t, "a/b", Join("a", "b"))
	assert.Equal(t, "/x/usr/lib", Join("/x", "/usr/lib"))
	assert.Equal(t, "/x/usr/lib", Join("/x/", "/usr/lib"))
	assert.Equal(t, "/d/build/../src/a.c", Join("/d/build", "../src/a.c"))
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "a", "b", "c.txt"), nil, 0o644))
	all, err := FindAll(dir)
	assert.NoError(t, err)
	assert.Equal(t, []string{dir, filepath.Join(dir, "a"), filepath.Join(dir, "a", "b"), filepath.Join(dir, "a", "b", "c.txt")}, all)
	_, err = FindAll(filepath.Join(dir, "missing"))
	assert.Error(t, err)
}

func TestAtomic(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	assert.NoError(t, AtomicWrite(p, []byte("a\n")))
	assert.NoError(t, AtomicAppend(p, []byte("b\n")))
	b, _ := os.ReadFile(p)
	assert.Equal(t, "a\nb\n", string(b))
	var lines []string
	assert.NoError(t, EachLine(p, func(l string) bool { lines = append(lines, l); return true }))
	assert.Equal(t, []string{"a\n", "b\n"}, lines)
}
