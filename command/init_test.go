package command

import (
	"testing"

	"github.com/fd00/xezat-go"
	tu "github.com/fd00/xezat-go/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// spec/command/init_spec.rb
func TestInitGetCygportNotLib(t *testing.T) {
	out, err := NewInit(nil, "").GetCygport(nil, "", "", "", nil, "foo")
	require.NoError(t, err)
	assert.Contains(t, out, "libfoo0")
}

func TestInitGetCygportLib(t *testing.T) {
	out, err := NewInit(nil, "").GetCygport(nil, "", "", "", nil, "libfoo")
	require.NoError(t, err)
	assert.Contains(t, out, "libfoo0")
}

func TestInitGetRepositoryVariables(t *testing.T) {
	vars, err := NewInit(nil, "").GetRepositoryVariables("github")
	require.NoError(t, err)
	assert.NotEmpty(t, vars["HOMEPAGE"])
}

func TestInitGetNoRepositoryVariables(t *testing.T) {
	vars, err := NewInit(nil, "").GetRepositoryVariables("")
	require.NoError(t, err)
	assert.Empty(t, vars["HOMEPAGE"])
}

// extra coverage of the cygclass handling
func TestInitGetTemplateVariables(t *testing.T) {
	m, err := xezat.NewCygclassManager(tu.CygclassDir())
	require.NoError(t, err)
	c := NewInit(nil, "")
	repo, _ := c.GetRepositoryVariables("github")

	kv, err := c.GetTemplateVariables(repo, m, []string{"autotools", "git"})
	require.NoError(t, err)
	assert.Equal(t, []KV{{"HOMEPAGE", repo["HOMEPAGE"]}, {"GIT_URI", repo["GIT_URI"]}}, kv)

	_, err = c.GetTemplateVariables(repo, m, []string{"nosuchclass"})
	assert.ErrorIs(t, err, xezat.ErrNoSuchCygclass)
	_, err = c.GetTemplateVariables(repo, m, []string{"git", "svn"})
	assert.ErrorIs(t, err, xezat.ErrCygclassConflict)
	_, err = c.GetRepositoryVariables("nosuchrepository")
	assert.ErrorIs(t, err, xezat.ErrNoSuchRepository)
}
