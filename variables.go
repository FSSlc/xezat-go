package xezat

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/djherbis/times"
	"github.com/fd00/xezat-go/internal/bashvar"
	"github.com/fd00/xezat-go/internal/cygpath"
	"github.com/fd00/xezat-go/internal/fsutil"
	"gopkg.in/yaml.v3"
)

// Variables holds the cygport variables (the Ruby symbol-keyed hash).
// Values are string, int, []string (bash indexed arrays) or
// map[string]string (bash associative arrays).
type Variables map[string]any

// Has reports whether key is defined (Hash#key?).
func (v Variables) Has(key string) bool {
	_, ok := v[key]
	return ok
}

// Lookup returns the value of key as a string and whether it is set and non-nil.
func (v Variables) Lookup(key string) (string, bool) {
	val, ok := v[key]
	if !ok || val == nil {
		return "", false
	}
	return toString(val), true
}

// Str returns the value of key as a string ("" when missing).
func (v Variables) Str(key string) string {
	s, _ := v.Lookup(key)
	return s
}

// List returns the value of key as a list. A string becomes a one element list.
func (v Variables) List(key string) []string {
	switch val := v[key].(type) {
	case nil:
		return nil
	case []string:
		return val
	case []any:
		out := make([]string, len(val))
		for i, e := range val {
			out[i] = toString(e)
		}
		return out
	default:
		return []string{toString(val)}
	}
}

// First returns the first element of key (variables[:PV][0]).
func (v Variables) First(key string) string {
	l := v.List(key)
	if len(l) == 0 {
		return ""
	}
	return l[0]
}

func toString(val any) string {
	switch t := val.(type) {
	case nil:
		return ""
	case string:
		return t
	case int:
		return strconv.Itoa(t)
	case []string:
		return strings.Join(t, " ")
	default:
		return fmt.Sprint(t)
	}
}

// Keys returns the keys of the variables sorted.
func (v Variables) Keys() []string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// BashvarFunc runs bashvar.sh and parses the variables of a cygport.
// It is a variable so tests can replace it.
var BashvarFunc = Bashvar

// Bashvar runs `bash share/xezat/bashvar.sh <cygport>` and parses its output.
func Bashvar(cygport string) (Variables, error) {
	cmd := exec.Command("bash", cygpath.Posix(filepath.Join(DataDir(), "bashvar.sh")), cygpath.Posix(cygport))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if _, ok := err.(*exec.ExitError); ok {
			return nil, &CygportProcessError{Msg: stderr.String()}
		}
		return nil, &CygportProcessError{Msg: err.Error()}
	}
	return Variables(bashvar.Parse(stdout.String())), nil
}

// Machine returns the machine name like Etc.uname[:machine].
func Machine() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "386":
		return "i686"
	case "arm64":
		return "aarch64"
	default:
		return runtime.GOARCH
	}
}

func changeTime(path string) (int64, error) {
	ts, err := times.Stat(cygpath.Native(path))
	if err != nil {
		return 0, err
	}
	if ts.HasChangeTime() {
		return ts.ChangeTime().UnixNano(), nil
	}
	return ts.ModTime().UnixNano(), nil
}

// GetVariables extracts the variables of a cygport, caching them in
// <cygport dir>/<name>.<machine>.yml (the Ruby `variables` method).
func GetVariables(cygport string) (Variables, error) {
	cygportDir := filepath.Dir(fsutil.ExpandPath(cygport))
	base := strings.TrimSuffix(filepath.Base(cygport), ".cygport")
	cacheFile := filepath.Join(cygportDir, fmt.Sprintf("%s.%s.yml", base, Machine()))

	Log.Debug("  Extract variables")

	if cacheTime, err := changeTime(cacheFile); err == nil {
		if cygportTime, err := changeTime(cygport); err == nil && cacheTime > cygportTime {
			Log.Debug("    Read cache for variables")
			vars, err := readCache(cacheFile)
			if err == nil {
				return vars, nil
			}
		}
	}

	vars, err := BashvarFunc(cygport)
	if err != nil {
		return nil, err
	}
	if d, ok := vars["DESCRIPTION"].(string); ok {
		vars["DESCRIPTION"] = WordWrap(strings.Join(strings.Fields(d), " "), 79)
	}

	Log.Debug("    Write cache for variables")
	data, err := yaml.Marshal(map[string]any(vars))
	if err != nil {
		return nil, err
	}
	if err := fsutil.AtomicWrite(cacheFile, data); err != nil {
		return nil, err
	}
	return vars, nil
}

func readCache(path string) (Variables, error) {
	data, err := fsutil.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw := map[string]any{}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	vars := Variables{}
	for k, v := range raw {
		// Accept caches written by the Ruby xezat (symbol keys like ":PN")
		k = strings.TrimPrefix(k, ":")
		vars[k] = normalize(v)
		if s, ok := vars[k].(string); ok && k != "DESCRIPTION" {
			vars[k] = strings.TrimSpace(s)
		}
	}
	return vars, nil
}

func normalize(v any) any {
	switch t := v.(type) {
	case []any:
		out := make([]string, len(t))
		for i, e := range t {
			out[i] = toString(e)
		}
		return out
	case map[string]any:
		out := map[string]string{}
		for k, e := range t {
			out[k] = toString(e)
		}
		return out
	default:
		return t
	}
}

var (
	longWord = regexp.MustCompile(`\S+`)
)

// WordWrap is facets' String#word_wrap.
func WordWrap(s string, width int) string {
	// gsub(/(\S{width})(?=\S)/, '\1 ')
	s = longWord.ReplaceAllStringFunc(s, func(w string) string {
		r := []rune(w)
		if len(r) <= width {
			return w
		}
		var b strings.Builder
		for i := 0; i < len(r); i += width {
			end := i + width
			if end > len(r) {
				end = len(r)
			}
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(string(r[i:end]))
		}
		return b.String()
	})
	// gsub(/(.{1,width})(?:\s+|$)/, "\\1\n")
	re := regexp.MustCompile(fmt.Sprintf(`(?m)(.{1,%d})(?:\s+|$)`, width))
	return re.ReplaceAllString(s, "${1}\n")
}
