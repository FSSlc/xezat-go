package xezat

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/fd00/xezat-go/internal/fsutil"
)

// DefaultInstalledDB is the Cygwin setup database.
const DefaultInstalledDB = "/etc/setup/installed.db"

var (
	whitespace = regexp.MustCompile(`\s+`)
	tarBz2     = regexp.MustCompile(`\.tar\.bz2$`)
)

// Packages maps an installed package name to its "name-version-release".
type Packages map[string]string

// GetPackages reads the installed packages from dbPath ("" means /etc/setup/installed.db).
func GetPackages(dbPath string) (Packages, error) {
	if dbPath == "" {
		dbPath = DefaultInstalledDB
	}
	Log.Debug(fmt.Sprintf("  Collect installed packages from %s", dbPath))
	data, err := fsutil.ReadFile(dbPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s not found", ErrArgument, dbPath)
		}
		return nil, err
	}
	pkgs := Packages{}
	for _, line := range strings.SplitAfter(string(data), "\n") {
		record := whitespace.Split(line, -1)
		if len(record) > 0 && record[len(record)-1] == "" {
			record = record[:len(record)-1] // String#split drops trailing empty fields
		}
		if len(record) != 3 { // /^hoge hoge-ver-rel.tar.bz2 0$/
			continue
		}
		pkgs[record[0]] = tarBz2.ReplaceAllString(record[1], "")
	}
	return pkgs, nil
}
