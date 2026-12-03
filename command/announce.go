package command

import (
	"fmt"
	"io"
	"os"

	"github.com/fd00/xezat-go"
)

// Announce prints the ITP / update announcement (xezat announce).
type Announce struct {
	Options Options
	Cygport string
	Out     io.Writer
}

// NewAnnounce creates the announce command.
func NewAnnounce(options Options, cygport string) *Announce {
	return &Announce{Options: options, Cygport: cygport, Out: os.Stdout}
}

// Execute runs `xezat announce`.
func (a *Announce) Execute() error {
	vars, err := xezat.GetVariables(a.Cygport)
	if err != nil {
		return err
	}
	out, err := a.GetAnnounce(vars)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(a.Out, out)
	return err
}

// GetAnnounce renders the announcement.
func (a *Announce) GetAnnounce(vars xezat.Variables) (string, error) {
	out, err := xezat.RenderTemplate("announce.tmpl", vars, nil)
	if err != nil {
		return "", err
	}
	return xezat.Chop(out), nil // remove redundant new line
}
