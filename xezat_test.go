package xezat

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	_, file, _, _ := runtime.Caller(0)
	DataDirOverride = filepath.Join(filepath.Dir(file), "share", "xezat")
	Log = NullLogger{}
	os.Exit(m.Run())
}

func TestVersion(t *testing.T) {
	assert.NotEmpty(t, Version)
}

// spec/config_spec.rb
func TestConfigDefault(t *testing.T) {
	conf, err := LoadConfig("")
	require.NoError(t, err)
	v, _ := conf.Get("cygwin", "cygclassdir")
	assert.Equal(t, "/usr/share/cygport/cygclass", v)
}

func TestConfigFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(p, []byte("cygwin:\n  cygclassdir: /tmp\n"), 0o644))
	conf, err := LoadConfig(p)
	require.NoError(t, err)
	v, _ := conf.Get("cygwin", "cygclassdir")
	assert.Equal(t, "/tmp", v)
}

// spec/cygchangelog_spec.rb
func TestCygchangelogValid(t *testing.T) {
	str := "Port Notes:\n----- version 2.0 -----\nVersion bump.\n\n----- version 1.0 -----\nInitial release.\n"
	c, err := NewCygchangelog(str)
	require.NoError(t, err)
	v1, _ := c.Get("1.0")
	v2, _ := c.Get("2.0")
	assert.Equal(t, "Initial release.", v1)
	assert.Equal(t, "Version bump.", v2)
}

func TestCygchangelogOrdersReleasesNumerically(t *testing.T) {
	c, _ := NewCygchangelog("")
	for _, v := range []string{"0.6.2-1bl1", "0.6.2-1bl10", "0.6.2-1bl2", "0.6.2-1bl9"} {
		c.Set(v, v)
	}
	var got []string
	for _, e := range c.Entries() {
		got = append(got, e.Version)
	}
	assert.Equal(t, []string{"0.6.2-1bl10", "0.6.2-1bl9", "0.6.2-1bl2", "0.6.2-1bl1"}, got)
}

func TestCygchangelogMultiline(t *testing.T) {
	c, err := NewCygchangelog("foo\nPort Notes:\n\n----- version 1.0-1 -----\nline1\nline2\n")
	require.NoError(t, err)
	v, _ := c.Get("1.0-1")
	assert.Equal(t, "line1\nline2", v)
	_, err = NewCygchangelog("Port Notes:\norphan\n")
	assert.ErrorIs(t, err, ErrReadmeSyntax)
}

// spec/cygclasses_spec.rb
func TestCygclassManagerNoDir(t *testing.T) {
	_, err := NewCygclassManager(filepath.Join(t.TempDir(), "nosuchdir"))
	assert.ErrorIs(t, err, ErrArgument)
}

func TestCygclassManager(t *testing.T) {
	m, err := NewCygclassManager(CygportSpecCygclassDir(t))
	require.NoError(t, err)
	assert.True(t, m.Include("autotools"))
	assert.True(t, m.Include("git"))
	assert.False(t, m.Include("nosuchclass"))
	assert.False(t, m.IsVCS("autotools"))
	assert.True(t, m.IsVCS("git"))
	assert.False(t, m.IsVCS("nosuchclass"))
}

// spec/cygversion_spec.rb
func TestCygversion(t *testing.T) {
	v, r, rel := MustCygversion("1.2.3-4").ToA()
	assert.Equal(t, "1.2.3", v)
	assert.Equal(t, -1, r)
	assert.Equal(t, "4", rel)

	v, r, rel = MustCygversion("1.2.3+git20191001-4").ToA()
	assert.Equal(t, "1.2.3", v)
	assert.Equal(t, 20191001, r)
	assert.Equal(t, "4", rel)
}

func TestCygversionComparesReleasesNumerically(t *testing.T) {
	assert.Equal(t, 1, MustCygversion("0.6.2-1bl10").Compare(MustCygversion("0.6.2-1bl9")))
	assert.Equal(t, -1, MustCygversion("0.6.2-1bl2").Compare(MustCygversion("0.6.2-1bl10")))
	assert.Equal(t, 1, MustCygversion("0.6.2-10").Compare(MustCygversion("0.6.2-9")))
}

func TestCygversionSnapshotAfterBase(t *testing.T) {
	assert.Equal(t, 1, MustCygversion("1.11+svn58-1bl1").Compare(MustCygversion("1.11-1bl1")))
	assert.Equal(t, 1, MustCygversion("1.0+git20251223-1bl1").Compare(MustCygversion("1.0-1bl1")))
	assert.Equal(t, 1, MustCygversion("1.14-1bl1").Compare(MustCygversion("1.11+svn58-1bl1")))
}

// spec/packages_spec.rb
func TestPackagesNoDB(t *testing.T) {
	_, err := GetPackages(filepath.Join(t.TempDir(), "nosuchdb"))
	assert.ErrorIs(t, err, ErrArgument)
}

func TestPackagesInvalidAndValid(t *testing.T) {
	p := filepath.Join(t.TempDir(), "installed.db")
	require.NoError(t, os.WriteFile(p, []byte("foo foo-1.0-1bl1.tar.bz2 0\nbar bar-2.0-1bl1.tar.bz2\nbaz baz-3.0-1bl1.tar.bz2 0\n"), 0o644))
	pkgs, err := GetPackages(p)
	require.NoError(t, err)
	assert.Equal(t, "foo-1.0-1bl1", pkgs["foo"])
	_, ok := pkgs["bar"]
	assert.False(t, ok)
	assert.Equal(t, "baz-3.0-1bl1", pkgs["baz"])
}

// spec/variables_spec.rb
func TestVariablesRewrapsDescription(t *testing.T) {
	dir := t.TempDir()
	cygport := filepath.Join(dir, "foo-1.0-1.cygport")
	require.NoError(t, os.WriteFile(cygport, nil, 0o644))
	orig := BashvarFunc
	defer func() { BashvarFunc = orig }()
	BashvarFunc = func(string) (Variables, error) {
		return Variables{"DESCRIPTION": "C++ library for the efficient computation of scattering form factors (Fourier shape transforms)\n  of arbitrary polyhedra"}, nil
	}
	vars, err := GetVariables(cygport)
	require.NoError(t, err)
	assert.Equal(t, "C++ library for the efficient computation of scattering form factors (Fourier\nshape transforms) of arbitrary polyhedra\n", vars["DESCRIPTION"])
}

func TestVariablesCache(t *testing.T) {
	dir := t.TempDir()
	cygport := filepath.Join(dir, "foo-1.0-1.cygport")
	require.NoError(t, os.WriteFile(cygport, nil, 0o644))
	orig := BashvarFunc
	defer func() { BashvarFunc = orig }()
	calls := 0
	BashvarFunc = func(string) (Variables, error) {
		calls++
		return Variables{"PN": "foo", "PV": []string{"1.0", "1"}, "N": 3, "DESCRIPTION": "d"}, nil
	}
	// the cache must be strictly newer than the cygport (ctime); some file
	// systems only keep seconds
	past := time.Now().Add(-2 * time.Second)
	require.NoError(t, os.Chtimes(cygport, past, past))
	time.Sleep(1100 * time.Millisecond)
	_, err := GetVariables(cygport)
	require.NoError(t, err)
	vars, err := GetVariables(cygport)
	require.NoError(t, err)
	assert.Equal(t, 1, calls)
	assert.Equal(t, "foo", vars.Str("PN"))
	assert.Equal(t, "1.0", vars.First("PV"))
	assert.Equal(t, 3, vars["N"])
	assert.Equal(t, "d\n", vars["DESCRIPTION"])
}

func TestReadRubyCache(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.yml")
	require.NoError(t, os.WriteFile(p, []byte("---\n:PN: foo \n:pkg_name:\n- foo\n- libfoo0\n"), 0o644))
	vars, err := readCache(p)
	require.NoError(t, err)
	assert.Equal(t, "foo", vars["PN"])
	assert.Equal(t, []string{"foo", "libfoo0"}, vars["pkg_name"])
}

func TestWordWrap(t *testing.T) {
	assert.Equal(t, "a b\n", WordWrap("a b", 79))
	long := ""
	for i := 0; i < 100; i++ {
		long += "x"
	}
	out := WordWrap(long, 79)
	assert.Equal(t, long[:79]+"\n"+long[79:]+"\n", out)
}
