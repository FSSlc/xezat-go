package command

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fd00/xezat-go"
	tu "github.com/fd00/xezat-go/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeGz(t *testing.T, path string, lines ...string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write([]byte(strings.Join(lines, "\n") + "\n"))
	require.NoError(t, gz.Close())
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o644))
}

func TestDoctor(t *testing.T) {
	dir := t.TempDir()
	writeGz(t, filepath.Join(dir, "foo.lst.gz"), "usr/", "usr/bin/", "usr/bin/foo.exe", "usr/bin/common")
	writeGz(t, filepath.Join(dir, "lib-bar.lst.gz"), "usr/bin/common", "usr/bin/bar.exe")
	d := NewDoctor()
	owners, err := d.GetContentsUniqueness(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{"foo", "lib-bar"}, owners.Owners["usr/bin/common"])
	assert.NotContains(t, owners.Owners, "usr/bin/")
	assert.Equal(t, `[:foo, :"lib-bar"]`, rubySymbolArray(owners.Owners["usr/bin/common"]))
}

func TestPrettyVariables(t *testing.T) {
	out := PrettyVariables(xezat.Variables{"PN": "foo", "PV": []string{"1.0", "1"}, "N": 3})
	assert.Equal(t, "{N: 3,\n PN: \"foo\",\n PV: [\"1.0\", \"1\"]}", out)
}

// fakeCygport sets CYGPORT to a script that defines a few variables like cygport would.
func fakeCygport(t *testing.T, dir string) string {
	t.Helper()
	fake := filepath.Join(dir, "fake-cygport")
	tu.Write(t, fake, `PN=foo
PV=(1.0 1)
P=foo-1.0
PVR=1.0-1
PR=1
PF=foo-1.0-1
ARCH=x86_64
top=`+dir+`
C=`+dir+`/C
distdir=`+dir+`/dist
patchdir=`+dir+`/patch
pkg_name=(foo libfoo1)
DESCRIPTION="A   foo
   program"
"$2"
`)
	t.Setenv("CYGPORT", fake)
	return fake
}

func TestBashvarEndToEnd(t *testing.T) {
	dir := t.TempDir()
	fakeCygport(t, dir)
	cygport := filepath.Join(dir, "foo-1.0-1.cygport")
	tu.Touch(t, cygport)
	vars, err := xezat.GetVariables(cygport)
	require.NoError(t, err)
	assert.Equal(t, "foo", vars.Str("PN"))
	assert.Equal(t, []string{"1.0", "1"}, vars["PV"])
	assert.Equal(t, []string{"foo", "libfoo1"}, vars.List("pkg_name"))
	assert.Equal(t, "A foo program\n", vars.Str("DESCRIPTION"))
	assert.FileExists(t, filepath.Join(dir, "foo-1.0-1."+xezat.Machine()+".yml"))
}

func TestPortAndDist(t *testing.T) {
	dir := t.TempDir()
	fakeCygport(t, dir)
	cygport := "foo-1.0-1.cygport"
	tu.Write(t, filepath.Join(dir, cygport), "NAME=foo\n")
	tu.Write(t, filepath.Join(dir, "C", "README"), "readme\n")
	tu.Touch(t, filepath.Join(dir, "patch", "foo-1.0-1.src.patch"))
	tu.Write(t, filepath.Join(dir, "dist", "foo", "foo-1.0-1.tar.xz"), "x")
	wd, _ := os.Getwd()
	require.NoError(t, os.Chdir(dir))
	defer os.Chdir(wd)

	portDir := filepath.Join(dir, "ports")
	require.NoError(t, NewPort(Options{"portdir": portDir}, cygport).Execute())
	assert.FileExists(t, filepath.Join(portDir, "foo", cygport))
	assert.FileExists(t, filepath.Join(portDir, "foo", "README"))
	assert.NoFileExists(t, filepath.Join(portDir, "foo", "foo-1.0-1.src.patch")) // empty patch is skipped

	_, err := NewPort(Options{}, cygport).GetPortDirectory(Options{})
	assert.ErrorIs(t, err, xezat.ErrNoPortDirectory)

	distDir := filepath.Join(dir, "release-root")
	require.NoError(t, os.MkdirAll(filepath.Join(distDir, "x86_64", "release"), 0o755))
	require.NoError(t, NewDist(Options{"distdir": distDir}, cygport).Execute())
	assert.FileExists(t, filepath.Join(distDir, "x86_64", "release", "foo", "foo-1.0-1.tar.xz"))

	conf := filepath.Join(dir, "config.yml")
	tu.Write(t, conf, "xezat:\n  distdir: /from/config\n")
	got, err := NewDist(nil, cygport).GetDistDirectory(Options{"config": conf, "distdir": "/from/option"})
	require.NoError(t, err)
	assert.Equal(t, "/from/config", got) // like Ruby, the config wins over the option
}

func TestInitExecute(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "config.yml")
	tu.Write(t, conf, "cygwin:\n  cygclassdir: "+tu.CygclassDir()+"\n")
	cygport := filepath.Join(dir, "foo-1.0-1.cygport")
	opts := Options{"config": conf, "repository": "github", "inherit": "git", "category": "Devel"}
	require.NoError(t, NewInit(opts, cygport).Execute())
	b, _ := os.ReadFile(cygport)
	assert.Contains(t, string(b), "GIT_URI=\"https://github.com/${GITHUB_USER}/${PN}.git\"\n")
	assert.Contains(t, string(b), "inherit git\n")
	assert.ErrorIs(t, NewInit(opts, cygport).Execute(), xezat.ErrUnoverwritableCygport)
	opts["overwrite"] = true
	assert.NoError(t, NewInit(opts, cygport).Execute())
}
