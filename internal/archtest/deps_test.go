// Package archtest checks the dependency rules of DESIGN.md 1.1 with go list.
package archtest

import (
	"encoding/json"
	"io"
	"os/exec"
	"strings"
	"testing"
)

const module = "github.com/yukiharada1228/houritsu-cli"

type pkg struct {
	ImportPath string
	Imports    []string
	Deps       []string
	Standard   bool
}

func listPackages(t *testing.T) map[string]pkg {
	t.Helper()
	cmd := exec.Command("go", "list", "-deps", "-json", module+"/...")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	pkgs := map[string]pkg{}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var p pkg
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		pkgs[p.ImportPath] = p
	}
	return pkgs
}

func internal(p string) string { return strings.TrimPrefix(p, module+"/internal/") }

func TestDependencyRules(t *testing.T) {
	pkgs := listPackages(t)
	bannedInDomain := []string{"os", "os/exec", "database/sql", "net/http"}
	checked := 0
	for path, p := range pkgs {
		if !strings.HasPrefix(path, module+"/") {
			continue
		}
		rel := internal(path)
		switch {
		case rel == "domain":
			checked++
			for _, d := range p.Deps {
				if !pkgs[d].Standard {
					t.Errorf("domain depends on non-standard package %s", d)
				}
			}
			for _, b := range bannedInDomain {
				if contains(p.Imports, b) {
					t.Errorf("domain imports %s", b)
				}
			}
		case rel == "usecase":
			checked++
			for _, imp := range p.Imports {
				if !pkgs[imp].Standard && imp != module+"/internal/domain" {
					t.Errorf("usecase imports %s; only domain is allowed", imp)
				}
			}
		case strings.HasPrefix(rel, "adapter/"):
			checked++
			for _, imp := range p.Imports {
				if strings.HasPrefix(imp, module+"/internal/adapter/") {
					t.Errorf("%s imports adapter %s; adapters must not depend on each other", rel, imp)
				}
				if strings.HasPrefix(imp, module+"/internal/testutil") || strings.HasPrefix(imp, module+"/cmd/") {
					t.Errorf("%s imports %s", rel, imp)
				}
			}
		}
	}
	if checked < 3 {
		t.Fatalf("only %d packages checked; go list output unexpected", checked)
	}
	for path, p := range pkgs {
		if !strings.HasPrefix(path, module+"/") || strings.HasPrefix(path, module+"/cmd/") || strings.HasSuffix(path, "/testutil") {
			continue
		}
		for _, imp := range p.Imports {
			if strings.HasPrefix(imp, module+"/cmd/") {
				t.Errorf("%s imports cmd package %s", path, imp)
			}
		}
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
