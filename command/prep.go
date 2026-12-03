package command

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/cygpath"
	"github.com/fd00/xezat-go/internal/fileutils"
	"github.com/fd00/xezat-go/internal/fsutil"
)

// Prep fetches and prepares sources (xezat prep).
type Prep struct {
	Options Options
	Cygport string
	Out     io.Writer
}

// NewPrep creates the prep command.
func NewPrep(options Options, cygport string) *Prep {
	return &Prep{Options: options, Cygport: cygport, Out: os.Stdout}
}

// Execute runs `xezat prep`.
func (p *Prep) Execute() error {
	xezat.Log.Debug("Start prep")
	if err := p.invokeCygportCommand("fetch"); err != nil {
		return err
	}
	if err := p.invokeCygportCommand("prep"); err != nil {
		return err
	}
	if err := p.copyReadmeIfExists(); err != nil {
		return err
	}
	xezat.Log.Debug("End prep")
	return nil
}

func (p *Prep) invokeCygportCommand(command string) error {
	xezat.Log.Debug(fmt.Sprintf("  Execute cygport %s", command))
	cmd := exec.Command("bash", cygportScript(), cygpath.Posix(p.Cygport), command)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		return err
	}
	var output bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		r := bufio.NewReader(pr)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				fmt.Fprint(p.Out, line)
				output.WriteString(line)
			}
			if err != nil {
				return
			}
		}
	}()
	waitErr := cmd.Wait()
	_ = pw.Close()
	<-done
	if waitErr != nil {
		return &xezat.CygportProcessError{Msg: output.String()}
	}
	return nil
}

func (p *Prep) copyReadmeIfExists() error {
	vars, err := xezat.GetVariables(p.Cygport)
	if err != nil {
		return err
	}
	cygportDir := filepath.Dir(fsutil.ExpandPath(p.Cygport))
	src := filepath.Join(cygportDir, "README")
	dst := fsutil.ExpandPath(filepath.Join(vars.Str("C"), "README"))
	if !fsutil.Exists(src) {
		return nil
	}
	xezat.Log.Debug(fmt.Sprintf("  Copy README from %s to %s", src, dst))
	return fileutils.Cp(src, dst, fileutils.Opts{})
}
