package xezat

import (
	"path/filepath"
	"runtime"
	"testing"
)

// CygportSpecCygclassDir points to the cygport checkout used by the specs
// (testdata/cygport, a copy of the cygport git submodule of the Ruby project).
func CygportSpecCygclassDir(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "testdata", "cygport", "cygclass")
	return dir
}
