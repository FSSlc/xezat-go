package xezat

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
)

var libPrefix = regexp.MustCompile(`^lib`)

// RenderTemplate renders TEMPLATE_DIR/<name> (a Go text/template, the port of
// the ERB templates) with data. Inside the template, `v "KEY"`, `list "KEY"`
// and `first "KEY"` read vars.
func RenderTemplate(name string, vars Variables, data any) (string, error) {
	path := filepath.Join(TemplateDir(), filepath.FromSlash(name))
	src, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	funcs := template.FuncMap{
		"v":     func(k string) string { return vars.Str(k) },
		"list":  func(k string) []string { return vars.List(k) },
		"first": func(k string) string { return vars.First(k) },
		"replace1": func(s, old, repl string) string {
			return strings.Replace(s, old, repl, 1)
		},
		"trimLib": func(s string) string { return libPrefix.ReplaceAllString(s, "") },
		"at": func(list []string, i int) string {
			if i < 0 || i >= len(list) {
				return ""
			}
			return list[i]
		},
	}
	tmpl, err := template.New(filepath.Base(path)).Funcs(funcs).Option("missingkey=zero").Parse(string(src))
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Chop removes the last character like String#chop.
func Chop(s string) string {
	if strings.HasSuffix(s, "\r\n") {
		return s[:len(s)-2]
	}
	if s == "" {
		return s
	}
	r := []rune(s)
	return string(r[:len(r)-1])
}
