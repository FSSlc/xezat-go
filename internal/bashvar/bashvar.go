// Package bashvar parses the output of Bash's `declare -p` into Go values,
// like the Ruby gem "bashvar" used by xezat.
//
// Values are mapped as follows:
//   - indexed array (-a)      -> []string
//   - associative array (-A)  -> map[string]string
//   - integer (-i)            -> int (or string if it does not parse)
//   - anything else           -> string
//
// Each line is parsed with mvdan.cc/sh, so every bash quoting form
// ("...", '...', $'...') is decoded correctly.
package bashvar

import (
	"bufio"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

// Parse parses `declare -p` output.
func Parse(input string) map[string]any {
	vars := map[string]any{}
	if strings.TrimSpace(input) == "" {
		return vars
	}
	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	sc := bufio.NewScanner(strings.NewReader(input))
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "declare") {
			continue
		}
		file, err := parser.Parse(strings.NewReader(line), "")
		if err != nil || len(file.Stmts) != 1 {
			continue
		}
		decl, ok := file.Stmts[0].Cmd.(*syntax.DeclClause)
		if !ok || decl.Variant == nil || decl.Variant.Value != "declare" {
			continue
		}
		flags := ""
		for _, a := range decl.Args {
			if a.Naked && a.Name == nil && a.Value != nil {
				lit, err := expand.Literal(nil, a.Value)
				if err == nil && strings.HasPrefix(lit, "-") {
					flags += lit[1:]
				}
				continue
			}
			if a.Name == nil || a.Naked {
				continue
			}
			if strings.Contains(flags, "f") || strings.Contains(flags, "F") {
				continue
			}
			name := a.Name.Value
			switch {
			case strings.Contains(flags, "A"):
				vars[name] = assoc(line, a)
			case strings.Contains(flags, "a"):
				vars[name] = indexed(line, a)
			case strings.Contains(flags, "i"):
				s := scalar(a.Value)
				if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
					vars[name] = n
				} else {
					vars[name] = s
				}
			default:
				vars[name] = scalar(a.Value)
			}
		}
	}
	return vars
}

func scalar(w *syntax.Word) string {
	if w == nil {
		return ""
	}
	s, err := expand.Literal(nil, w)
	if err != nil {
		return ""
	}
	return s
}

func indexKey(src string, idx syntax.ArithmExpr) string {
	if idx == nil {
		return ""
	}
	if w, ok := idx.(*syntax.Word); ok {
		return scalar(w)
	}
	start, end := int(idx.Pos().Offset()), int(idx.End().Offset())
	if start >= 0 && end <= len(src) && start <= end {
		return src[start:end]
	}
	return ""
}

func indexed(src string, a *syntax.Assign) []string {
	result := []string{}
	if a.Array == nil {
		return result
	}
	next := 0
	for _, e := range a.Array.Elems {
		i := next
		if e.Index != nil {
			n, err := strconv.Atoi(strings.TrimSpace(indexKey(src, e.Index)))
			if err != nil {
				n = 0
			}
			i = n
		}
		for len(result) <= i {
			result = append(result, "")
		}
		result[i] = scalar(e.Value)
		next = i + 1
	}
	return result
}

func assoc(src string, a *syntax.Assign) map[string]string {
	result := map[string]string{}
	if a.Array == nil {
		return result
	}
	for _, e := range a.Array.Elems {
		result[indexKey(src, e.Index)] = scalar(e.Value)
	}
	return result
}
