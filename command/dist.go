package command

import (
	"fmt"
	"path/filepath"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/fileutils"
	"github.com/fd00/xezat-go/internal/fsutil"
)

// Dist copies the dist directory to a release directory (xezat dist).
type Dist struct {
	Options Options
	Cygport string
}

// NewDist creates the dist command.
func NewDist(options Options, cygport string) *Dist { return &Dist{Options: options, Cygport: cygport} }

// Execute runs `xezat dist`.
func (c *Dist) Execute() error {
	xezat.Log.Debug("Start distributing")
	vars, err := xezat.GetVariables(c.Cygport)
	if err != nil {
		return err
	}
	distRoot, err := c.GetDistDirectory(c.Options)
	if err != nil {
		return err
	}
	releaseDir := fsutil.ExpandPath(filepath.Join(distRoot, vars.Str("ARCH"), "release"))
	pkgDir := fsutil.ExpandPath(filepath.Join(releaseDir, vars.Str("PN")))
	distDir := fsutil.ExpandPath(filepath.Join(vars.Str("distdir"), vars.Str("PN")))

	if fsutil.IsDir(pkgDir) {
		xezat.Log.Warn(fmt.Sprintf("  Package directory already exists : %s (skip)", pkgDir))
	} else {
		xezat.Log.Debug(fmt.Sprintf("  Copy package to release directory : %s", pkgDir))
		if err := fileutils.CpR(distDir, releaseDir, c.Options.fileOpts()); err != nil {
			return err
		}
	}
	xezat.Log.Debug("End distributing")
	return nil
}

// GetDistDirectory returns xezat.distdir from the config, or the --distdir option.
func (c *Dist) GetDistDirectory(options Options) (string, error) {
	conf, err := loadConfig(options)
	if err != nil {
		return "", err
	}
	dir, ok := conf.Get("xezat", "distdir")
	if !ok {
		dir, ok = options.String("distdir")
	}
	if !ok {
		return "", xezat.ErrNoDistDirectory
	}
	xezat.Log.Debug(fmt.Sprintf("  Dist directory: %s", dir))
	return dir, nil
}
