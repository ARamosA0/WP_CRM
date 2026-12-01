// Package architecture checks the backend dependency rules R1–R7 (design
// document, section 7.2), plus R8 (test libraries such as testcontainers
// only under tests/), over the import graph reported by go list.
package architecture

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// Pkg is a package of the Go module together with the packages imported by
// its non-test files.
type Pkg struct {
	Path    string
	Imports []string
}

// Violation is an import of Pkg that breaks the dependency rule Rule.
type Violation struct {
	Pkg, Import, Rule string
}

// area is the part of the backend structure a package belongs to.
type area int

const (
	// areaExternal: standard library and third-party packages.
	areaExternal area = iota
	// areaUnstructured: module packages outside internal/, cmd/ and tests/
	// (api/, migrations/, the module root, any new top-level folder). They
	// are not composition roots, so R7 applies to them.
	areaUnstructured
	// areaTests: packages under tests/. They are the composition root of the
	// tests and may import anything.
	areaTests
	// areaInternal: packages under internal/ outside the known areas. They
	// are not composition roots, so R7 applies to them.
	areaInternal
	areaModules
	areaPlatform
	areaShared
	areaWorkers
	areaCmd
)

// location classifies a package. module and layer are set only for
// areaModules: internal/modules/<module>/<layer>/... belongs to that layer
// of that module, whatever its depth.
type location struct {
	area   area
	module string
	layer  string
}

func locate(module, path string) location {
	if path == module {
		return location{area: areaUnstructured}
	}
	rel, ok := strings.CutPrefix(path, module+"/")
	if !ok {
		return location{area: areaExternal}
	}
	seg := strings.Split(rel, "/")
	switch seg[0] {
	case "cmd":
		return location{area: areaCmd}
	case "tests":
		return location{area: areaTests}
	case "internal":
		// Classified below by its second segment.
	default:
		return location{area: areaUnstructured}
	}
	if len(seg) < 2 {
		return location{area: areaInternal}
	}
	switch seg[1] {
	case "platform":
		return location{area: areaPlatform}
	case "shared":
		return location{area: areaShared}
	case "workers":
		return location{area: areaWorkers}
	case "modules":
		loc := location{area: areaModules}
		if len(seg) > 2 {
			loc.module = seg[2]
		}
		if len(seg) > 3 {
			loc.layer = seg[3]
		}
		return loc
	}
	return location{area: areaInternal}
}

// infrastructureLibs are import path prefixes the domain layer must not use
// (part of R2). They match as plain prefixes on purpose, so sibling packages
// such as github.com/jackc/pgxlisten are caught too.
var infrastructureLibs = []string{
	"database/sql",
	"net/http",
	"github.com/jackc/pgx",
	"github.com/pressly/goose",
	"github.com/testcontainers",
}

// rule returns the rule broken by a package at from importing imp, located
// at to, or "" when the import is allowed. When several rules apply, the one
// with the lowest number is reported.
func rule(from, to location, imp string) string {
	if to.area == areaExternal {
		return externalRule(from, imp)
	}
	var r string
	switch from.area {
	case areaModules:
		r = moduleRule(from, to)
	case areaPlatform, areaShared:
		if to.area == areaModules {
			r = "R5"
		} else if from.area == areaShared && to.area == areaPlatform {
			r = "R6"
		}
	}
	if r == "" {
		r = compositionRule(from, to)
	}
	return r
}

// testLibs are import path prefixes reserved to tests/ (R8).
var testLibs = []string{
	"github.com/testcontainers/",
}

// externalRule checks imports from outside the Go module (standard library
// and third-party packages). They are allowed, except infrastructure
// libraries in the domain layer (R2) and test libraries outside tests/ (R8).
func externalRule(from location, imp string) string {
	if from.area == areaModules && from.layer == "domain" {
		for _, prefix := range infrastructureLibs {
			if strings.HasPrefix(imp, prefix) {
				return "R2"
			}
		}
	}
	return testLibRule(from, imp)
}

// testLibRule applies R8: only packages under tests/ (testkit and the
// integration suites) import test libraries such as testcontainers, so they
// never reach a production binary. Like every rule, it covers non-test files
// only.
func testLibRule(from location, imp string) string {
	if from.area == areaTests {
		return ""
	}
	for _, prefix := range testLibs {
		if strings.HasPrefix(imp, prefix) {
			return "R8"
		}
	}
	return ""
}

// compositionRule applies R7: only cmd/ and internal/workers/ connect
// modules (tests/ does the same for the tests). Any other package that
// imports a module from outside it (R1 and R5 already cover modules,
// platform and shared), or that imports cmd/, internal/workers/ or tests/
// and so inherits their wiring, breaks it.
func compositionRule(from, to location) string {
	switch from.area {
	case areaCmd, areaWorkers, areaTests:
		return ""
	}
	if to.area == areaWorkers || to.area == areaCmd || to.area == areaTests {
		return "R7"
	}
	if (from.area == areaInternal || from.area == areaUnstructured) && to.area == areaModules {
		return "R7"
	}
	return ""
}

// moduleRule applies R1–R4. domain and application work as allow lists:
// besides external packages they may only import shared and the listed
// layers of their own module. Other layer names, and the module root, only
// follow R1.
func moduleRule(from, to location) string {
	sameModule := to.area == areaModules && to.module == from.module
	if to.area == areaModules && !sameModule {
		return "R1"
	}
	switch from.layer {
	case "domain":
		if to.area != areaShared && (!sameModule || to.layer != "domain") {
			return "R2"
		}
	case "application":
		if to.area != areaShared && (!sameModule || (to.layer != "domain" && to.layer != "application")) {
			return "R3"
		}
	case "infrastructure":
		if sameModule && to.layer == "delivery" {
			return "R4"
		}
	}
	return ""
}

// Check returns the violations of the dependency rules in pkgs. module is the
// Go module path; packages outside it are external and allowed everywhere
// except, for infrastructure libraries, in the domain layer.
func Check(module string, pkgs []Pkg) []Violation {
	var out []Violation
	for _, pkg := range pkgs {
		from := locate(module, pkg.Path)
		for _, imp := range pkg.Imports {
			if r := rule(from, locate(module, imp), imp); r != "" {
				out = append(out, Violation{Pkg: pkg.Path, Import: imp, Rule: r})
			}
		}
	}
	slices.SortFunc(out, func(a, b Violation) int {
		return cmp.Or(strings.Compare(a.Pkg, b.Pkg), strings.Compare(a.Import, b.Import))
	})
	return out
}

// LoadPackages runs "go list -json ./..." in dir and returns every package
// with the imports of its non-test files.
//
// Only the default build context is inspected: the current GOOS and GOARCH
// and no build tags (besides any set through GOFLAGS). Imports in files
// excluded by build constraints, for example //go:build integration, are not
// checked.
func LoadPackages(t *testing.T, dir string) []Pkg {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "list", "-json=ImportPath,Imports", "./...")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list falló en %s: %v\n%s", dir, err, stderr.String())
	}

	var pkgs []Pkg
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var lp struct {
			ImportPath string
			Imports    []string
		}
		err := dec.Decode(&lp)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("no se pudo leer la salida de go list: %v", err)
		}
		pkgs = append(pkgs, Pkg{Path: lp.ImportPath, Imports: lp.Imports})
	}
	return pkgs
}
