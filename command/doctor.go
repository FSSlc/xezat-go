package command

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/fd00/xezat-go/internal/fsutil"
)

// Doctor checks the system for potential problems (xezat doctor).
type Doctor struct {
	Out io.Writer
}

// NewDoctor creates the doctor command.
func NewDoctor() *Doctor { return &Doctor{Out: os.Stdout} }

// ContentOwners maps an installed file to the packages that own it, in discovery order.
type ContentOwners struct {
	Paths  []string
	Owners map[string][]string
}

// Execute runs `xezat doctor`.
func (d *Doctor) Execute() error {
	owners, err := d.GetContentsUniqueness("")
	if err != nil {
		return err
	}
	for _, path := range owners.Paths {
		pkgs := owners.Owners[path]
		if len(pkgs) > 1 {
			fmt.Fprintf(d.Out, "%s is not unique: %s\n", path, rubySymbolArray(pkgs))
		}
	}
	return nil
}

// GetContentsUniqueness reads every <path>/*.lst.gz ("" means /etc/setup).
func (d *Doctor) GetContentsUniqueness(path string) (*ContentOwners, error) {
	if path == "" {
		path = "/etc/setup"
	}
	result := &ContentOwners{Owners: map[string][]string{}}
	lsts, err := fsutil.Glob(filepath.Join(path, "*.lst.gz"))
	if err != nil {
		return nil, err
	}
	sort.Strings(lsts)
	for _, lst := range lsts {
		pkg := strings.TrimSuffix(filepath.Base(lst), ".lst.gz")
		if err := readLst(lst, func(line string) {
			line = strings.TrimSpace(line)
			if strings.HasSuffix(line, "/") {
				return
			}
			if _, ok := result.Owners[line]; !ok {
				result.Paths = append(result.Paths, line)
			}
			result.Owners[line] = append(result.Owners[line], pkg)
		}); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func readLst(path string, fn func(string)) error {
	f, err := fsutil.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		fn(sc.Text())
	}
	return sc.Err()
}

var plainSymbol = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*[?!]?$`)

// rubySymbolArray formats names as Ruby's Array#inspect of symbols ([:foo, :"foo-bar"]).
func rubySymbolArray(names []string) string {
	parts := make([]string, len(names))
	for i, n := range names {
		if plainSymbol.MatchString(n) {
			parts[i] = ":" + n
		} else {
			parts[i] = ":" + fmt.Sprintf("%q", n)
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
