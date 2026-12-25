//go:build !simboard

package boardtest

import (
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestNeedsTheGuest names, as skipped, each test here that only runs inside the
// simulator's guest, so that a run without the simulator does not read as if
// they had passed.
func TestNeedsTheGuest(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if !guestOnly(f) {
			continue
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Name.Name == "TestMain" {
				continue
			}
			n++
			t.Run(fn.Name.Name, func(t *testing.T) {
				t.Skip("runs only in the simulator's guest (build tag simboard): make sim-test, with the private reference workspace")
			})
		}
	}
	if n == 0 {
		t.Error("no guest test found: this list is wrong")
	}
}

// guestOnly reports a file built only with the tag simboard.
func guestOnly(f *ast.File) bool {
	for _, g := range f.Comments {
		for _, c := range g.List {
			if x, err := constraint.Parse(c.Text); err == nil {
				return x.Eval(func(tag string) bool { return tag == "simboard" }) && !x.Eval(func(string) bool { return false })
			}
		}
	}
	return false
}
