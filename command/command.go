// Package command implements the xezat subcommands (lib/xezat/command).
package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/cygpath"
	"github.com/fd00/xezat-go/internal/fsutil"
)

// Options are the command line options of a subcommand (Thor's options hash).
type Options map[string]any

// Bool returns a boolean option.
func (o Options) Bool(key string) bool {
	if o == nil {
		return false
	}
	b, _ := o[key].(bool)
	return b
}

// String returns a string option and whether it is set.
func (o Options) String(key string) (string, bool) {
	if o == nil {
		return "", false
	}
	s, ok := o[key].(string)
	return s, ok && s != ""
}

// Has reports whether key is set.
func (o Options) Has(key string) bool {
	if o == nil {
		return false
	}
	_, ok := o[key]
	return ok
}

// RunResult is the result of an external command (Open3.capture3).
type RunResult struct {
	Stdout  string
	Stderr  string
	Success bool
}

// Runner runs an external command with extra environment variables.
type Runner func(env map[string]string, name string, args ...string) (RunResult, error)

// DefaultRunner runs the command with os/exec.
func DefaultRunner(env map[string]string, name string, args ...string) (RunResult, error) {
	return runWithTimeout(0, env, name, args...)
}

func runWithTimeout(timeout time.Duration, env map[string]string, name string, args ...string) (RunResult, error) {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = nil
	if len(env) > 0 {
		cmd.Env = os.Environ()
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return RunResult{}, fmt.Errorf("%s timed out after %ds", name, int(timeout.Seconds()))
	}
	res := RunResult{Stdout: stdout.String(), Stderr: stderr.String(), Success: err == nil}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return res, err
	}
	return res, nil
}

func cygportScript() string {
	return cygpath.Posix(fsutil.ExpandPath(filepath.Join(xezat.DataDir(), "cygport.sh")))
}

func loadConfig(o Options) (xezat.Config, error) {
	path, _ := o.String("config")
	// The default ~/.xezat/config.yml is optional
	if path == xezat.ConfigFile() && !fsutil.Exists(path) {
		path = ""
	}
	return xezat.LoadConfig(path)
}
