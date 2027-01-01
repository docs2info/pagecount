// Copyright © 2026 Peter Williams. All rights reserved.

package docs

// compat_test.go keeps COMPATIBILITY.md, CompatRules, and internal/pdf in sync by checking rule
// metadata, warning format strings, test names, and retired symbols against the parsed source AST.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type warnSite struct {
	file   string
	fn     string
	format string
}

// TestCompatLedgerSync verifies that COMPATIBILITY.md, CompatRules, and internal/pdf stay in sync
// so no undocumented repair or damage-warning branch can slip into internal/pdf.
func TestCompatLedgerSync(t *testing.T) {
	docBytes, err := os.ReadFile(filepath.Join("..", "COMPATIBILITY.md"))
	if err != nil {
		t.Fatalf("read COMPATIBILITY.md: %v", err)
	}
	docText := string(docBytes)

	validEv := map[EvidenceStatus]bool{Verified: true, Missing: true, Refuted: true}
	seenID := map[string]bool{}
	registeredWarns := map[warnSite]string{}

	for _, r := range CompatRules {
		if r.ID == "" || !strings.HasPrefix(r.ID, "COMPAT-") {
			t.Errorf("invalid rule ID %q", r.ID)
		}
		if seenID[r.ID] {
			t.Errorf("duplicate rule ID %q", r.ID)
		}
		seenID[r.ID] = true

		if r.Status != RuleActive && r.Status != RuleRetired {
			t.Errorf("%s: invalid status %q", r.ID, r.Status)
		}
		if r.TestName == "" {
			t.Errorf("%s: missing TestName", r.ID)
		}
		if r.AblationHook == "" {
			t.Errorf("%s: missing AblationHook", r.ID)
		}
		for name, ev := range map[string]EvidenceStatus{
			"RECAP200":       r.Evidence.RECAP200,
			"Damaged45":      r.Evidence.Damaged45,
			"HeldOutArbiter": r.Evidence.HeldOutArbiter,
			"StrictAblation": r.Evidence.StrictAblation,
		} {
			if !validEv[ev] {
				t.Errorf("%s: invalid %s evidence %q", r.ID, name, ev)
			}
		}
		if !strings.Contains(docText, r.ID) {
			t.Errorf("%s: missing from COMPATIBILITY.md", r.ID)
		}
		if r.Status == RuleActive && r.WarnFormat != "" {
			site := warnSite{file: r.File, fn: r.Func, format: r.WarnFormat}
			registeredWarns[site] = r.ID
		}
	}

	// Every COMPAT-* ID mentioned in COMPATIBILITY.md must exist in CompatRules.
	idRe := regexp.MustCompile(`COMPAT-[A-Z0-9-]+`)
	for _, id := range idRe.FindAllString(docText, -1) {
		if !seenID[id] {
			t.Errorf("COMPATIBILITY.md mentions %q, which is absent from CompatRules", id)
		}
	}

	// Parse internal/pdf non-test files and test files to verify source branches and tests.
	prodFuncs, prodDecls, foundWarns := scanProdPDF(t)
	testFuncs := scanTestPDF(t)

	for site := range foundWarns {
		if _, ok := registeredWarns[site]; !ok {
			t.Errorf("undocumented d.warn call in %s (%s): %q", site.file, site.fn, site.format)
		}
	}
	for site, id := range registeredWarns {
		if !foundWarns[site] {
			t.Errorf("%s: registered d.warn %q not found in %s (%s)",
				id, site.format, site.file, site.fn)
		}
	}

	for _, r := range CompatRules {
		if !testFuncs[r.TestName] {
			t.Errorf("%s: TestName %q not found in internal/pdf/*_test.go", r.ID, r.TestName)
		}
		switch r.Status {
		case RuleActive:
			key := r.File + ":" + r.Func
			if !prodFuncs[key] {
				t.Errorf("%s: active rule target %s not found", r.ID, key)
			}
		case RuleRetired:
			if r.RetiredSymbol == "" {
				t.Errorf("%s: retired rule must set RetiredSymbol", r.ID)
			} else if prodDecls[r.RetiredSymbol] {
				t.Errorf("%s: retired symbol %q reappeared in internal/pdf", r.ID, r.RetiredSymbol)
			}
		}
	}
}

func scanProdPDF(t *testing.T) (
	funcs map[string]bool,
	decls map[string]bool,
	warns map[warnSite]bool,
) {
	t.Helper()
	funcs = map[string]bool{}
	decls = map[string]bool{}
	warns = map[warnSite]bool{}

	paths, err := filepath.Glob(filepath.Join("..", "internal", "pdf", "*.go"))
	if err != nil {
		t.Fatalf("glob internal/pdf: %v", err)
	}
	fset := token.NewFileSet()
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", p, err)
		}
		rel := filepath.ToSlash(filepath.Join("internal", "pdf", filepath.Base(p)))
		for _, d := range f.Decls {
			switch decl := d.(type) {
			case *ast.FuncDecl:
				name := decl.Name.Name
				funcs[rel+":"+name] = true
				decls[name] = true
				ast.Inspect(decl.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok || len(call.Args) == 0 {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "warn" {
						return true
					}
					lit, ok := call.Args[0].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						t.Errorf("%s (%s): non-literal d.warn format string", rel, name)
						return true
					}
					s, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Errorf("%s (%s): unquote warn %s: %v", rel, name, lit.Value, err)
						return true
					}
					warns[warnSite{file: rel, fn: name, format: s}] = true
					return true
				})
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					if vs, ok := spec.(*ast.ValueSpec); ok {
						for _, id := range vs.Names {
							decls[id.Name] = true
						}
					}
				}
			}
		}
	}
	return funcs, decls, warns
}

func scanTestPDF(t *testing.T) map[string]bool {
	t.Helper()
	tests := map[string]bool{}
	paths, err := filepath.Glob(filepath.Join("..", "internal", "pdf", "*_test.go"))
	if err != nil {
		t.Fatalf("glob internal/pdf tests: %v", err)
	}
	fset := token.NewFileSet()
	for _, p := range paths {
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", p, err)
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "Test") {
				tests[fn.Name.Name] = true
			}
		}
	}
	return tests
}
