package command

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/fsutil"
	"gopkg.in/yaml.v3"
)

// KV is an ordered template variable.
type KV struct {
	Key   string
	Value string
}

// Init creates a new cygport (xezat init).
type Init struct {
	Options Options
	Cygport string
}

// NewInit creates the init command.
func NewInit(options Options, cygport string) *Init { return &Init{Options: options, Cygport: cygport} }

// Execute runs `xezat init`.
func (c *Init) Execute() error {
	conf, err := loadConfig(c.Options)
	if err != nil {
		return err
	}
	cygclassDir, _ := conf.Get("cygwin", "cygclassdir")
	repo, _ := c.Options.String("repository")
	repoVars, err := c.GetRepositoryVariables(repo)
	if err != nil {
		return err
	}
	if fsutil.Exists(c.Cygport) && !c.Options.Bool("overwrite") {
		return fmt.Errorf("%w: %s already exists", xezat.ErrUnoverwritableCygport, c.Cygport)
	}
	var cygclasses []string
	if inherit, ok := c.Options.String("inherit"); ok {
		cygclasses = strings.Split(inherit, ",")
		for len(cygclasses) > 0 && cygclasses[len(cygclasses)-1] == "" { // String#split drops trailing empty fields
			cygclasses = cygclasses[:len(cygclasses)-1]
		}
	}
	manager, err := xezat.NewCygclassManager(cygclassDir)
	if err != nil {
		return err
	}
	templateVars, err := c.GetTemplateVariables(repoVars, manager, cygclasses)
	if err != nil {
		return err
	}
	category, _ := c.Options.String("category")
	summary, _ := c.Options.String("summary")
	description, _ := c.Options.String("description")
	out, err := c.GetCygport(templateVars, category, summary, description, cygclasses, c.Cygport)
	if err != nil {
		return err
	}
	return fsutil.AtomicWrite(c.Cygport, []byte(out))
}

// GetRepositoryVariables loads share/xezat/repository/<repository>.yaml.
func (c *Init) GetRepositoryVariables(repository string) (map[string]string, error) {
	if repository == "" {
		return map[string]string{"HOMEPAGE": "", "SRC_URI": ""}, nil
	}
	file := fsutil.ExpandPath(filepath.Join(xezat.RepositoryDir(), repository+".yaml"))
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("%w: No such repository: %s", xezat.ErrNoSuchRepository, repository)
	}
	vars := map[string]string{}
	if err := yaml.Unmarshal(data, &vars); err != nil {
		return nil, err
	}
	return vars, nil
}

// GetTemplateVariables picks HOMEPAGE and the SRC_URI (or the VCS URI of the inherited VCS cygclass).
func (c *Init) GetTemplateVariables(original map[string]string, manager *xezat.CygclassManager, cygclasses []string) ([]KV, error) {
	vcsClass := ""
	for _, cygclass := range cygclasses {
		if !manager.Include(cygclass) {
			return nil, fmt.Errorf("%w: No such cygclass: %s", xezat.ErrNoSuchCygclass, cygclass)
		}
		if !manager.IsVCS(cygclass) {
			continue
		}
		if vcsClass != "" {
			return nil, fmt.Errorf("%w: %s conflict with %s", xezat.ErrCygclassConflict, cygclass, vcsClass)
		}
		vcsClass = cygclass
	}
	prefix := "SRC"
	if vcsClass != "" {
		prefix = strings.ToUpper(vcsClass)
	}
	uri := prefix + "_URI"
	return []KV{{"HOMEPAGE", original["HOMEPAGE"]}, {uri, original[uri]}}, nil
}

var (
	versionSuffix = regexp.MustCompile(`-[0-9].*$`)
	varUnsafe     = regexp.MustCompile(`[+-\.]`)
)

// GetCygport renders the new cygport.
func (c *Init) GetCygport(templateVars []KV, category, summary, description string, cygclasses []string, cygport string) (string, error) {
	pkgName := versionSuffix.ReplaceAllString(cygport, "")
	data := map[string]any{
		"TemplateVariables": templateVars,
		"Category":          category,
		"Summary":           summary,
		"Description":       description,
		"Cygclasses":        cygclasses,
		"PkgName":           pkgName,
		"PkgNameVar":        varUnsafe.ReplaceAllString(pkgName, "_"),
	}
	return xezat.RenderTemplate("cygport.tmpl", nil, data)
}
