package command

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/fd00/xezat-go"
)

// DebugVariable prints the variables of a cygport (xezat debug variable).
type DebugVariable struct {
	Cygport string
	Out     io.Writer
}

// NewDebugVariable creates the debug variable command.
func NewDebugVariable(cygport string) *DebugVariable {
	return &DebugVariable{Cygport: cygport, Out: os.Stdout}
}

// Debug prints the variables like Ruby's pp.
func (d *DebugVariable) Debug() error {
	vars, err := xezat.GetVariables(d.Cygport)
	if err != nil {
		return err
	}
	fmt.Fprintln(d.Out, PrettyVariables(vars))
	return nil
}

// PrettyVariables formats variables like Ruby's pp of a symbol-keyed Hash.
func PrettyVariables(vars xezat.Variables) string {
	keys := vars.Keys()
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = rubyKey(k) + " " + rubyInspect(vars[k])
	}
	return "{" + strings.Join(parts, ",\n ") + "}"
}

func rubyKey(k string) string {
	if plainSymbol.MatchString(k) {
		return k + ":"
	}
	return strconv.Quote(k) + ":"
}

func rubyInspect(v any) string {
	switch t := v.(type) {
	case nil:
		return "nil"
	case string:
		return strconv.Quote(t)
	case int:
		return strconv.Itoa(t)
	case []string:
		q := make([]string, len(t))
		for i, s := range t {
			q[i] = strconv.Quote(s)
		}
		return "[" + strings.Join(q, ", ") + "]"
	case map[string]string:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		q := make([]string, len(keys))
		for i, k := range keys {
			q[i] = strconv.Quote(k) + " => " + strconv.Quote(t[k])
		}
		return "{" + strings.Join(q, ", ") + "}"
	default:
		return fmt.Sprintf("%v", t)
	}
}
