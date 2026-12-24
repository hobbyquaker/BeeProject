package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	kindGo   = "Go module"
	kindNPM  = "npm package"
	kindFont = "font"
)

// targets are the platforms a release is built for; what is linked differs a little.
var targets = []string{"amd64", "arm64"}

var (
	licenseName = regexp.MustCompile(`(?i)^(un)?(licen[cs]e|copying)([.-].*)?$`)
	// These go along as they are; they grant or tell something, but are no licence on their own.
	noticeName = regexp.MustCompile(`(?i)^(notice|copyright|patents)([.-].*)?$`)
	thirdParty = regexp.MustCompile(`(?i)(3rd|third)`)
	spdxHeader = regexp.MustCompile(`SPDX-License-Identifier:[ \t]*([^\r\n*]+)`)
)

type goPackage struct {
	ImportPath string
	Dir        string
	Standard   bool
	GoFiles    []string
	SFiles     []string
	Module     *goModule
}

type goModule struct {
	Path, Version, Dir string
	Main               bool
	Replace            *struct{ Path string }
}

// collectGo takes the modules that have a package in the release binary, and Go itself.
func collectGo(root string) ([]component, error) {
	packages := map[string]goPackage{}
	for _, arch := range targets {
		cmd := exec.Command("go", "list", "-deps", "-tags", "webembed",
			"-json=ImportPath,Dir,Standard,GoFiles,SFiles,Module", "./cmd/beeproject")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
		}
		for dec := json.NewDecoder(bytes.NewReader(out)); ; {
			var p goPackage
			if err := dec.Decode(&p); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return nil, fmt.Errorf("go list: %w", err)
			}
			packages[arch+" "+p.ImportPath] = p
		}
	}
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, fmt.Errorf("go env GOROOT: %w", err)
	}
	std, err := goComponent(goModule{Path: "Go standard library and runtime", Dir: strings.TrimSpace(string(goroot))}, nil)
	if err != nil {
		return nil, err
	}
	std.source = "https://go.dev/dl/"
	parts, err := goComponents(packages)
	return append(parts, std), err
}

func goComponents(packages map[string]goPackage) ([]component, error) {
	modules := map[string]goModule{}
	linked := map[string][]goPackage{}
	for _, p := range packages {
		if p.Standard || p.Module == nil || p.Module.Main {
			continue
		}
		modules[p.Module.Path] = *p.Module
		linked[p.Module.Path] = append(linked[p.Module.Path], p)
	}
	var parts []component
	var errs []error
	for path, m := range modules {
		c, err := goComponent(m, linked[path])
		if err != nil {
			errs = append(errs, err)
			continue
		}
		parts = append(parts, c)
	}
	return parts, sortedErrors(errs)
}

func goComponent(m goModule, linked []goPackage) (component, error) {
	c := component{name: m.Path, version: m.Version, kind: kindGo, source: "https://pkg.go.dev/" + m.Path + "@" + m.Version}
	if m.Replace != nil {
		// The document says that everything is unmodified and where its source is.
		return c, fmt.Errorf("%s: is replaced in go.mod; the notices do not cover that", m.Path)
	}
	// The module's folder, and those between it and the linked packages: parts can have a licence
	// of their own.
	dirs := []string{m.Dir}
	for _, p := range linked {
		for d := p.Dir; len(d) > len(m.Dir) && strings.HasPrefix(d, m.Dir); d = filepath.Dir(d) {
			dirs = append(dirs, d)
		}
	}
	dirs = sorted(dirs)
	rules := goRules[m.Path]
	used := map[string]bool{}
	for _, dir := range dirs {
		names, err := licenseFiles(dir)
		if err != nil {
			return c, fmt.Errorf("%s: %w", m.Path, err)
		}
		for _, name := range names {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return c, fmt.Errorf("%s: %w", m.Path, err)
			}
			rel, _ := filepath.Rel(m.Dir, filepath.Join(dir, name))
			rel = filepath.ToSlash(rel)
			r, known := rules[rel]
			used[rel] = true
			if err := r.valid(rel, data, known, linked); err != nil {
				return c, fmt.Errorf("%s: %s: %w", m.Path, rel, err)
			}
			if r.skip != "" {
				continue
			}
			if err := c.add(rel, name, string(data)); err != nil {
				return c, fmt.Errorf("%s: %s %w", m.Path, rel, err)
			}
		}
	}
	for name := range rules {
		if !used[name] {
			return c, fmt.Errorf("%s: rules.go names %s, which does not exist any more", m.Path, name)
		}
	}
	if err := c.finish(); err != nil {
		return c, fmt.Errorf("%s: %w", m.Path, err)
	}
	return c, checkHeaders(c, linked)
}

func (r rule) valid(name string, data []byte, known bool, linked []goPackage) error {
	sum := sha256.Sum256(data)
	have := hex.EncodeToString(sum[:])
	if thirdParty.MatchString(name) && (!known || r.sha256 == "") {
		return fmt.Errorf("lists third parties: read it and enter it in internal/licenses/generate/rules.go (sha256 %s)", have)
	}
	if r.sha256 != "" && r.sha256 != have {
		return fmt.Errorf("changed: read it again and update internal/licenses/generate/rules.go (sha256 %s)", have)
	}
	for _, path := range r.unlessLinked {
		for _, p := range linked {
			if p.ImportPath == path || strings.HasPrefix(p.ImportPath, path+"/") {
				return fmt.Errorf("is left out in rules.go because %s is not used, but it is", path)
			}
		}
	}
	return nil
}

// add takes a licence file or a notice into the component.
func (c *component) add(rel, name, text string) error {
	if licenseName.MatchString(name) {
		found, err := classify(text)
		if err != nil {
			return err
		}
		c.licenses = sorted(append(c.licenses, found...))
	}
	c.files = append(c.files, file{rel, text})
	return nil
}

func (c *component) finish() error {
	if len(c.licenses) == 0 {
		return errors.New("has no licence file")
	}
	for _, id := range c.licenses {
		if !slices.Contains(allowed, id) {
			return fmt.Errorf("has the licence %s, which is not allowed", id)
		}
	}
	return nil
}

// checkHeaders compares the licence headers of the linked source files with what was found.
func checkHeaders(c component, linked []goPackage) error {
	buf := make([]byte, 2048)
	for _, p := range linked {
		for _, name := range slices.Concat(p.GoFiles, p.SFiles) {
			f, err := os.Open(filepath.Join(p.Dir, name))
			if err != nil {
				return err
			}
			n, err := io.ReadFull(f, buf)
			f.Close()
			if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
				return err
			}
			if m := spdxHeader.FindSubmatch(buf[:n]); m != nil && !covered(strings.TrimSpace(string(m[1])), c.licenses) {
				return fmt.Errorf("%s/%s is under %s, but the module's licence files are %s",
					p.ImportPath, name, strings.TrimSpace(string(m[1])), strings.Join(c.licenses, ", "))
			}
		}
	}
	return nil
}

// licenseFiles lists the licence files and notices directly in a folder.
func licenseFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		// "license.go" is code.
		if !e.IsDir() && (licenseName.MatchString(e.Name()) || noticeName.MatchString(e.Name())) && !slices.Contains([]string{".go", ".js", ".ts", ".json"}, filepath.Ext(e.Name())) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// collectNPM takes the packages the last build of the frontend put into the bundle.
func collectNPM(web string) ([]component, error) {
	const list = ".svelte-kit/bundled-packages.json"
	data, err := os.ReadFile(filepath.Join(web, list))
	if err != nil {
		return nil, fmt.Errorf("%w: build the frontend first (make web)", err)
	}
	var folders []string
	if err := json.Unmarshal(data, &folders); err != nil {
		return nil, fmt.Errorf("web/%s: %w", list, err)
	}
	if len(folders) == 0 {
		return nil, fmt.Errorf("web/%s is empty", list)
	}
	for i := 0; i < len(folders); i++ {
		_, name, _ := cutLast(folders[i], "node_modules/")
		for _, extra := range npmRules[name].contains {
			if !slices.Contains(folders, extra) {
				folders = append(folders, extra)
			}
		}
	}
	var parts []component
	var errs []error
	seen := map[string]bool{}
	for _, folder := range folders {
		c, err := npmComponent(filepath.Join(web, filepath.FromSlash(folder)))
		if err != nil {
			errs = append(errs, fmt.Errorf("web/%s: %w", folder, err))
			continue
		}
		if !seen[c.title()] { // the same version can be installed twice
			seen[c.title()] = true
			parts = append(parts, c)
		}
	}
	return parts, sortedErrors(errs)
}

func npmComponent(dir string) (component, error) {
	var pkg struct {
		Name, Version string
		License       any
	}
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return component{}, err
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return component{}, fmt.Errorf("package.json: %w", err)
	}
	c := component{name: pkg.Name, version: pkg.Version, kind: kindNPM,
		source: "https://www.npmjs.com/package/" + pkg.Name + "/v/" + pkg.Version}
	r := npmRules[pkg.Name]
	names, err := licenseFiles(dir)
	if err != nil {
		return c, err
	}
	for _, name := range names {
		if r.file != "" && licenseName.MatchString(name) && name != r.file {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return c, err
		}
		text := string(data)
		if r.cut != "" {
			before, _, ok := strings.Cut(text, r.cut)
			if !ok {
				return c, fmt.Errorf("%s has no line %q any more: look at it and update rules.go", name, r.cut)
			}
			text = before
		}
		if err := c.add(name, name, text); err != nil {
			return c, fmt.Errorf("%s %w", name, err)
		}
	}
	if err := c.finish(); err != nil {
		return c, err
	}
	declared, _ := pkg.License.(string)
	if r.choose != "" {
		if !slices.Equal(c.licenses, []string{r.choose}) || !strings.Contains(declared, r.choose) {
			return c, fmt.Errorf("does not offer %s any more: update rules.go", r.choose)
		}
	} else if strings.Contains(declared, " OR ") {
		return c, fmt.Errorf("offers %s: choose one in rules.go", declared)
	} else if declared != "" && !covered(declared, c.licenses) {
		return c, fmt.Errorf("package.json says %s, the licence file %s", declared, strings.Join(c.licenses, ", "))
	}
	// The bundler changes files (it joins and shortens them), so the MPL's terms for modified files
	// would apply.
	if slices.Contains(c.licenses, "MPL-2.0") {
		return c, errors.New("MPL-2.0 is allowed for unmodified files only, not in the bundle")
	}
	if slices.Contains(c.licenses, "OFL-1.1") {
		c.kind = kindFont
	}
	return c, nil
}

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

func sortedErrors(errs []error) error {
	slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
	return joinErrors(errs...)
}
