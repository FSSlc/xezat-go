package cygpath

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const mountOutput = `C:/cygwin64/bin on /usr/bin type ntfs (binary,auto)
C:/cygwin64/lib on /usr/lib type ntfs (binary,auto)
C:/cygwin64 on / type ntfs (binary,auto)
D:/src on /home/fd0/src type ntfs (binary,user)
C: on /cygdrive/c type ntfs (binary,posix=0,user,noumount,auto)
D: on /cygdrive/d type ntfs (binary,posix=0,user,noumount,auto)
`

func conv() *Converter {
	m, cd := ParseMountTable(mountOutput)
	return NewConverter(m, cd)
}

func TestParseMountTable(t *testing.T) {
	m, cd := ParseMountTable(mountOutput)
	assert.Equal(t, "/cygdrive", cd)
	assert.Len(t, m, 4)
	assert.Equal(t, Mount{Native: "C:/cygwin64/bin", Posix: "/usr/bin"}, m[0])
	_, cd = ParseMountTable("C: on /mnt/c type ntfs (binary)\n")
	assert.Equal(t, "/mnt", cd)
}

func TestToWindows(t *testing.T) {
	c := conv()
	cases := map[string]string{
		"/usr/bin/cygport":            "C:/cygwin64/bin/cygport",
		"/usr/lib/pkgconfig":          "C:/cygwin64/lib/pkgconfig",
		"/usr/src/foo-1.0-1.src":      "C:/cygwin64/usr/src/foo-1.0-1.src",
		"/etc/setup/installed.db":     "C:/cygwin64/etc/setup/installed.db",
		"/":                           "C:/cygwin64",
		"/home/fd0/src/foo/x.cygport": "D:/src/foo/x.cygport",
		"/home/fd0/other":             "C:/cygwin64/home/fd0/other",
		"/cygdrive/e/work/a.txt":      "E:/work/a.txt",
		"/usr/lib/../bin/x":           "C:/cygwin64/bin/x",
		`\usr\src\foo`:                "C:/cygwin64/usr/src/foo",
		"relative/path":               "relative/path",
		"C:/already/native":           "C:/already/native",
		`\\server\share\x`:            `\\server\share\x`,
		"/usr/binary":                 "C:/cygwin64/usr/binary",
	}
	for in, want := range cases {
		assert.Equal(t, want, c.ToWindows(in), in)
	}
}

func TestToPosix(t *testing.T) {
	c := conv()
	cases := map[string]string{
		`C:\cygwin64\bin\bash.exe`: "/usr/bin/bash.exe",
		"C:/cygwin64/usr/src":      "/usr/src",
		"c:/CYGWIN64/etc/setup":    "/etc/setup",
		"C:/cygwin64":              "/",
		"D:/src/foo":               "/home/fd0/src/foo",
		`E:\work\share\xezat`:      "/cygdrive/e/work/share/xezat",
		"/already/posix":           "/already/posix",
	}
	for in, want := range cases {
		assert.Equal(t, want, c.ToPosix(in), in)
	}
	for _, p := range []string{"/usr/src/foo", "/cygdrive/e/x", "/home/fd0/src/a"} {
		assert.Equal(t, p, c.ToPosix(c.ToWindows(p)), "round trip "+p)
	}
}

func TestMapBack(t *testing.T) {
	assert.Equal(t, "/usr/src/foo/a.c", MapBack("/usr/src/foo", "C:/cygwin64/usr/src/foo", `C:/cygwin64/usr/src/foo\a.c`))
	assert.Equal(t, "/usr/src/foo", MapBack("/usr/src/foo", "C:/cygwin64/usr/src/foo", "C:/cygwin64/usr/src/foo"))
	assert.Equal(t, "/a", MapBack("/", "C:/cygwin64", `C:/cygwin64\a`))
	assert.Equal(t, "/x/y", MapBack("/x/y", "/x/y", "/x/y"))
}

func TestInactiveIsIdentity(t *testing.T) {
	SetConverter(nil)
	defer SetConverter(nil)
	assert.Equal(t, "/usr/src", Native("/usr/src"))
	assert.Equal(t, "/usr/src", Posix("/usr/src"))
	assert.Equal(t, ":", PathListSeparator())
	name, args := ScriptCommand("/usr/bin/foo-config", "--libs")
	assert.Equal(t, "/usr/bin/foo-config", name)
	assert.Equal(t, []string{"--libs"}, args)

	SetConverter(conv())
	assert.Equal(t, ";", PathListSeparator())
	assert.Equal(t, []string{"C:/cygwin64/lib/pkgconfig", "C:/cygwin64/usr/share/pkgconfig"}, SplitPosixList("/usr/lib/pkgconfig:/usr/share/pkgconfig"))
	name, args = ScriptCommand("C:/cygwin64/bin/foo-config", "--libs")
	assert.Equal(t, "sh", name)
	assert.Equal(t, []string{"-c", `exec "$0" "$@"`, "/usr/bin/foo-config", "--libs"}, args)
}
