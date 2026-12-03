package main

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func find(t *testing.T, root *cobra.Command, args ...string) *cobra.Command {
	t.Helper()
	cmd, _, err := root.Find(args)
	require.NoError(t, err)
	return cmd
}

func TestOptions(t *testing.T) {
	root := newRootCommand()
	bump := find(t, root, "bump")
	require.NoError(t, bump.ParseFlags([]string{"-m", "New upstream.", "--no-compiler-detection"}))
	opts := options(bump)
	assert.Equal(t, "New upstream.", opts["message"])
	assert.Equal(t, false, opts["compiler_detection"])
	assert.NotEmpty(t, opts["config"])

	root = newRootCommand()
	bump = find(t, root, "bump")
	require.NoError(t, bump.ParseFlags(nil))
	assert.Equal(t, true, options(bump)["compiler_detection"])

	root = newRootCommand()
	initCmd := find(t, root, "init")
	require.NoError(t, initCmd.ParseFlags([]string{"-i", "git,meson", "-o", "-r", "github"}))
	opts = options(initCmd)
	assert.Equal(t, "git,meson", opts["inherit"])
	assert.Equal(t, true, opts["overwrite"])
	assert.Equal(t, "github", opts["repository"])
}

func TestCommands(t *testing.T) {
	root := newRootCommand()
	for _, path := range [][]string{
		{"version"}, {"init"}, {"bump"}, {"debug", "variable"}, {"doctor"},
		{"generate", "pkgconfig"}, {"generate", "cmake"}, {"port"}, {"dist"},
		{"validate"}, {"announce"}, {"prep"}, {"zsh-completions"},
	} {
		cmd := find(t, root, path...)
		assert.Equal(t, path[len(path)-1], cmd.Name())
	}
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetArgs([]string{"zsh-completions"})
	require.NoError(t, root.Execute())
	assert.Contains(t, buf.String(), "#compdef xezat")
}
