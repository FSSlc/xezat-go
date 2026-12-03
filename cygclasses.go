package xezat

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fd00/xezat-go/internal/fsutil"
)

// DefaultCygclassDir is where cygport installs its cygclasses.
const DefaultCygclassDir = "/usr/share/cygport/cygclass"

// CygclassManager knows the available cygclasses and which of them are VCS ones.
type CygclassManager struct {
	cygclasses    []string
	vcsCygclasses []string
}

// NewCygclassManager scans dir ("" means /usr/share/cygport/cygclass).
func NewCygclassManager(dir string) (*CygclassManager, error) {
	if dir == "" {
		dir = DefaultCygclassDir
	}
	if !fsutil.IsDir(dir) {
		return nil, fmt.Errorf("%w: %s not found", ErrArgument, dir)
	}
	files, err := fsutil.Glob(fsutil.Join(dir, "*.cygclass"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	m := &CygclassManager{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".cygclass")
		m.cygclasses = append(m.cygclasses, name)
		_ = fsutil.EachLine(f, func(line string) bool {
			if strings.TrimSpace(line) == "readonly -f "+name+"_fetch" {
				m.vcsCygclasses = append(m.vcsCygclasses, name)
			}
			return true
		})
	}
	return m, nil
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// Include reports whether cygclass exists.
func (m *CygclassManager) Include(cygclass string) bool { return contains(m.cygclasses, cygclass) }

// IsVCS reports whether cygclass is a VCS cygclass (defines <name>_fetch).
func (m *CygclassManager) IsVCS(cygclass string) bool { return contains(m.vcsCygclasses, cygclass) }

// VCS returns every VCS cygclass.
func (m *CygclassManager) VCS() []string { return m.vcsCygclasses }
