package command

import (
	"fmt"
	"path/filepath"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/fileutils"
	"github.com/fd00/xezat-go/internal/fsutil"
)

// Port copies the cygport, README and src patch to a git repository (xezat port).
type Port struct {
	Options Options
	Cygport string
}

// NewPort creates the port command.
func NewPort(options Options, cygport string) *Port { return &Port{Options: options, Cygport: cygport} }

func (o Options) fileOpts() fileutils.Opts {
	return fileutils.Opts{Noop: o.Bool("noop"), Verbose: o.Bool("noop") || o.Bool("verbose")}
}

// Execute runs `xezat port`.
func (p *Port) Execute() error {
	xezat.Log.Debug("Start porting")
	vars, err := xezat.GetVariables(p.Cygport)
	if err != nil {
		return err
	}
	portDir, err := p.GetPortDirectory(p.Options)
	if err != nil {
		return err
	}
	d := fsutil.ExpandPath(filepath.Join(portDir, vars.Str("PN")))
	cygport := fsutil.ExpandPath(fsutil.Join(vars.Str("top"), p.Cygport))
	readme := fsutil.ExpandPath(filepath.Join(vars.Str("C"), "README"))
	srcPatch := fsutil.ExpandPath(filepath.Join(vars.Str("patchdir"), vars.Str("PF")+".src.patch"))

	opts := p.Options.fileOpts()
	if err := fileutils.MkdirP(d, opts); err != nil {
		return err
	}
	if err := fileutils.Cp(cygport, d, opts); err != nil {
		return err
	}
	if err := fileutils.Cp(readme, d, opts); err != nil {
		return err
	}
	if !fsutil.Empty(srcPatch) {
		if err := fileutils.Cp(srcPatch, d, opts); err != nil {
			return err
		}
	}
	xezat.Log.Debug("End porting")
	return nil
}

// GetPortDirectory returns xezat.portdir from the config, or the --portdir option.
func (p *Port) GetPortDirectory(options Options) (string, error) {
	conf, err := loadConfig(options)
	if err != nil {
		return "", err
	}
	dir, ok := conf.Get("xezat", "portdir")
	if !ok {
		dir, ok = options.String("portdir")
	}
	if !ok {
		return "", xezat.ErrNoPortDirectory
	}
	xezat.Log.Debug(fmt.Sprintf("  Port directory: %s", dir))
	return dir, nil
}
