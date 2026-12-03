package command

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/internal/cygpath"
	"github.com/fd00/xezat-go/internal/fsutil"
	"github.com/fd00/xezat-go/internal/pkgconfig"
	"github.com/github/go-spdx/v2/spdxexp"
)

// ExecutableTimeout bounds how long a *-config script may run.
const ExecutableTimeout = 5 * time.Second

// SSLError marks a TLS failure during a live check.
type SSLError struct{ Err error }

func (e *SSLError) Error() string { return "SSL error: " + e.Err.Error() }
func (e *SSLError) Unwrap() error { return e.Err }

// Validate checks a cygport and its build result (xezat validate).
type Validate struct {
	Options Options
	Cygport string

	// HTTPGet returns the status code of a GET request (Net::HTTP.get_response).
	HTTPGet func(rawURL string) (string, error)
	// Run runs *-config scripts.
	Run Runner
}

// NewValidate creates the validate command.
func NewValidate(options Options, cygport string) *Validate {
	return &Validate{Options: options, Cygport: cygport, HTTPGet: defaultHTTPGet, Run: DefaultRunner}
}

func defaultHTTPGet(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	client := &http.Client{
		Timeout: 60 * time.Second,
		// Net::HTTP does not follow redirects
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get(u.String())
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	return fmt.Sprint(resp.StatusCode), nil
}

// Execute runs `xezat validate`.
func (v *Validate) Execute() error {
	xezat.Log.Debug("Start validating")
	vars, err := xezat.GetVariables(v.Cygport)
	if err != nil {
		return err
	}
	pkgs, err := xezat.GetPackages("")
	if err != nil {
		return err
	}
	gccCore, ok := pkgs["gcc-core"]
	if !ok {
		return fmt.Errorf("Package gcc-core is not installed in your system")
	}
	cv, err := xezat.NewCygversion(strings.TrimPrefix(gccCore, "gcc-core-"))
	if err != nil {
		return err
	}
	gccVersion := strings.Split(cv.Version, ".")[0]

	xezat.Log.Debug("  Validate .cygport")
	if err := v.ValidateCygport(v.Cygport); err != nil {
		return err
	}
	xezat.Log.Debug("  Validate category")
	if err := v.ValidateCategory(vars.Str("CATEGORY")); err != nil {
		return err
	}
	xezat.Log.Debug("  Validate homepage")
	if err := v.ValidateHomepage(vars.Str("HOMEPAGE")); err != nil {
		return err
	}
	xezat.Log.Debug("  Validate licenses")
	if err := v.ValidateLicense(vars); err != nil {
		return err
	}
	xezat.Log.Debug("  Validate BUILD_REQUIRES")
	v.ValidateBuildRequires(vars, pkgs)
	xezat.Log.Debug("  Validate *.pc")
	if err := v.ValidatePkgconfig(vars, gccVersion); err != nil {
		return err
	}
	xezat.Log.Debug("  Validate *-config")
	if err := v.ValidateConfig(vars, gccVersion); err != nil {
		return err
	}
	xezat.Log.Debug("  Validate AppStream path")
	v.ValidateAppstreamPath(vars)
	xezat.Log.Debug("End validating")
	return nil
}

const bom = "\xEF\xBB\xBF"

// ValidateCygport reports a BOM at the start of any line.
func (v *Validate) ValidateCygport(cygport string) error {
	data, err := fsutil.ReadFile(cygport)
	if err != nil {
		return err
	}
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if strings.HasPrefix(line, bom) {
			xezat.Log.Error("    .cygport contains BOM")
			break
		}
	}
	return nil
}

// ValidateCategory checks every CATEGORY entry against categories.yaml.
func (v *Validate) ValidateCategory(category string) error {
	var valid []string
	if err := loadYAML("categories.yaml", &valid); err != nil {
		return err
	}
	for _, cat := range strings.Fields(category) {
		if !containsStr(valid, strings.ToLower(cat)) {
			xezat.Log.Error(fmt.Sprintf("    Category is invalid : %s", cat))
		}
	}
	return nil
}

// ValidateHomepage checks HOMEPAGE is alive.
func (v *Validate) ValidateHomepage(homepage string) error {
	xezat.Log.Debug(fmt.Sprintf("    HOMEPAGE = %s", homepage))
	return v.livecheck(homepage)
}

// ValidateBuildRequires checks every BUILD_REQUIRES package is installed.
func (v *Validate) ValidateBuildRequires(vars xezat.Variables, pkgs xezat.Packages) {
	buildRequires, ok := vars.Lookup("BUILD_REQUIRES")
	if !ok {
		return
	}
	for _, req := range strings.Fields(buildRequires) {
		if pkg, ok := pkgs[req]; ok {
			xezat.Log.Debug(fmt.Sprintf("    %s", pkg))
		} else {
			xezat.Log.Error(fmt.Sprintf("    %s not found", req))
		}
	}
}

// ValidateLibs checks every -l option resolves to an import or static library.
func (v *Validate) ValidateLibs(vars xezat.Variables, libs, gccVersion string) {
	d := vars.Str("D")
	libDirs := []string{fsutil.Join(d, "/usr/lib"), "/usr/lib", "/usr/lib/w32api", "/usr/lib/gcc/x86_64-pc-cygwin/" + gccVersion}
	for _, option := range strings.Fields(libs) {
		if !strings.HasPrefix(option, "-l") {
			continue
		}
		libName := option[2:]
		if len(libName) > 255 { // Assume file length limit
			libName = libName[:255]
		}
		found := false
		for _, dir := range libDirs {
			archive := fsutil.Join(dir, "lib"+libName+".dll.a")
			if fsutil.Exists(archive) {
				shown := archive
				if d != "" {
					shown = strings.ReplaceAll(archive, d, "$D")
				}
				xezat.Log.Debug(fmt.Sprintf("        %s -> %s", libName, shown))
				found = true
				break
			}
			static := fsutil.Join(dir, "lib"+libName+".a")
			if !fsutil.Exists(static) {
				continue
			}
			xezat.Log.Debug(fmt.Sprintf("        %s -> %s", libName, static))
			found = true
			break
		}
		if !found {
			xezat.Log.Error(fmt.Sprintf("        %s not found", libName))
		}
	}
}

func errorClass(err error) string {
	var netErr net.Error
	var dnsErr *net.DNSError
	var opErr *net.OpError
	var urlErr *url.Error
	switch {
	case errors.As(err, &dnsErr):
		return "SocketError"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "Net::OpenTimeout"
	case errors.As(err, &opErr):
		return "SystemCallError"
	case errors.As(err, &urlErr):
		return "SocketError"
	}
	return fmt.Sprintf("%T", err)
}

func isSSLError(err error) bool {
	var sslErr *SSLError
	var certErr *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var invalid x509.CertificateInvalidError
	var recordErr tls.RecordHeaderError
	return errors.As(err, &sslErr) || errors.As(err, &certErr) || errors.As(err, &unknownAuth) ||
		errors.As(err, &hostErr) || errors.As(err, &invalid) || errors.As(err, &recordErr)
}

func (v *Validate) livecheck(rawURL string) error {
	code, err := v.HTTPGet(rawURL)
	if err != nil {
		if isSSLError(err) {
			if !v.Options.Bool("ignore") {
				return err
			}
			xezat.Log.Warn("      Ignore SSLError")
			return nil
		}
		xezat.Log.Warn(fmt.Sprintf("      Cannot reach %s : %s", rawURL, errorClass(err)))
		return nil
	}
	if code == "200" {
		xezat.Log.Debug(fmt.Sprintf("      code = %s", code))
	} else {
		xezat.Log.Error(fmt.Sprintf("      code = %s", code))
	}
	return nil
}

// ValidLicense reports whether license is a valid SPDX license expression.
func ValidLicense(license string) bool {
	ok, _ := spdxexp.ValidateLicenses([]string{license})
	return ok
}

// ValidateLicense checks LICENSE (SPDX) and LICENSE_URI.
func (v *Validate) ValidateLicense(vars xezat.Variables) error {
	license := vars.Str("LICENSE")
	switch {
	case license == "":
		xezat.Log.Warn("     LICENSE is not defined")
	case ValidLicense(license):
		xezat.Log.Debug(fmt.Sprintf("    LICENSE = %s", license))
	default:
		xezat.Log.Error(fmt.Sprintf("    LICENSE = %s (invalid)", license))
	}

	licenseURI := vars.Str("LICENSE_URI")
	switch {
	case licenseURI == "":
		xezat.Log.Warn("     LICENSE_URI is not defined")
	case strings.HasPrefix(licenseURI, "https://") || strings.HasPrefix(licenseURI, "http://"):
		xezat.Log.Debug(fmt.Sprintf("    LICENSE_URI = %s", licenseURI))
		return v.livecheck(licenseURI)
	case fsutil.Exists(fsutil.Join(vars.Str("S"), licenseURI)):
		xezat.Log.Debug(fmt.Sprintf("    LICENSE_URI = %s", licenseURI))
	default:
		xezat.Log.Error(fmt.Sprintf("    LICENSE_URI = %s (not found)", licenseURI))
	}
	return nil
}

var plusSuffix = regexp.MustCompile(`\+.+$`)

func pvWithoutSnapshot(vars xezat.Variables) string {
	return plusSuffix.ReplaceAllString(vars.First("PV"), "")
}

// ValidatePkgconfig checks the installed *.pc files.
func (v *Validate) ValidatePkgconfig(vars xezat.Variables, gccVersion string) error {
	dir := fsutil.Join(vars.Str("D"), "usr", "lib", "pkgconfig")
	pkgconfig.AddPath(dir)
	entries, _ := fsutil.Glob(fsutil.Join(dir, "*.pc"))
	sort.Strings(entries)
	for _, entry := range entries {
		pc := filepath.Base(entry)
		if strings.HasPrefix(pc, ".") {
			continue
		}
		xezat.Log.Debug(fmt.Sprintf("    %s found", pc))
		pkg := pkgconfig.New(strings.TrimSuffix(pc, ".pc"))

		modversion, err := pkg.Modversion()
		if err != nil {
			return err
		}
		xezat.Log.Debug(fmt.Sprintf("      modversion = %s", modversion))
		pv := pvWithoutSnapshot(vars)
		if modversion != pv {
			xezat.Log.Error(fmt.Sprintf("        modversion differs from $PN = %s", pv))
		}

		prefix, _, err := pkg.Variable("prefix")
		if err != nil {
			return err
		}
		if prefix == "" || prefix == "/usr" {
			xezat.Log.Debug(fmt.Sprintf("      prefix = %s", prefix))
		} else {
			xezat.Log.Warn(fmt.Sprintf("       prefix = %s (not standard)", prefix))
		}

		cflags, err := pkg.Cflags()
		if err != nil {
			return err
		}
		xezat.Log.Debug(fmt.Sprintf("      cflags = %s", cflags))

		libs, err := pkg.Libs()
		if err != nil {
			return err
		}
		xezat.Log.Debug(fmt.Sprintf("      libs = %s", libs))
		v.ValidateLibs(vars, libs, gccVersion)
	}
	return nil
}

// ValidateConfig checks the installed *-config scripts.
func (v *Validate) ValidateConfig(vars xezat.Variables, gccVersion string) error {
	configs, _ := fsutil.Glob(fsutil.Join(vars.Str("D"), "/usr/bin/*-config"))
	sort.Strings(configs)
	for _, config := range configs {
		xezat.Log.Debug(fmt.Sprintf("    %s found", filepath.Base(config)))
		name, args := cygpath.ScriptCommand(config)
		if _, err := runWithTimeout(ExecutableTimeout, nil, name, args...); err != nil {
			xezat.Log.Warn(fmt.Sprintf("       %s not executable: %s", config, err))
			continue
		}
		v.validateModversion(config, vars)
		v.validateFlags(config, "cflags")
		v.validateFlags(config, "cxxflags")

		res, err := v.runConfig(config, "--libs")
		if err == nil && res.Success {
			libs := strings.TrimSpace(res.Stdout)
			xezat.Log.Debug(fmt.Sprintf("      libs = %s", libs))
			v.ValidateLibs(vars, libs, gccVersion)
		} else {
			xezat.Log.Warn("       libs not supported")
		}
	}
	return nil
}

func (v *Validate) runConfig(config, option string) (RunResult, error) {
	name, args := cygpath.ScriptCommand(config, option)
	return v.Run(nil, name, args...)
}

func (v *Validate) validateModversion(config string, vars xezat.Variables) {
	res, err := v.runConfig(config, "--version")
	if err != nil || !res.Success {
		xezat.Log.Warn("       modversion not supported")
		return
	}
	modversion := strings.TrimSpace(res.Stdout)
	xezat.Log.Debug(fmt.Sprintf("      modversion = %s", modversion))
	pv := pvWithoutSnapshot(vars)
	if modversion != pv {
		xezat.Log.Error(fmt.Sprintf("        modversion differs from $PN = %s", pv))
	}
}

func (v *Validate) validateFlags(config, kind string) {
	res, err := v.runConfig(config, "--"+kind)
	if err != nil || !res.Success {
		xezat.Log.Warn(fmt.Sprintf("       %s not supported", kind))
		return
	}
	xezat.Log.Debug(fmt.Sprintf("      %s = %s", kind, strings.TrimSpace(res.Stdout)))
}

// ValidateAppstreamPath reports AppStream files in the legacy /usr/share/appdata.
func (v *Validate) ValidateAppstreamPath(vars xezat.Variables) {
	legacy := fsutil.Join(vars.Str("D"), "/usr/share/appdata")
	entries, err := fsutil.ReadDir(legacy)
	if err != nil {
		return
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		xezat.Log.Error(fmt.Sprintf("    %s is in the legacy AppStream path /usr/share/appdata, move it to /usr/share/metainfo", e.Name()))
	}
}
