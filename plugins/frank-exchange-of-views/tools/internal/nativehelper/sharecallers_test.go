package nativehelper

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestOnlyFeovRecordShares: sharing is turned on by cmd/feov-record for the product and by sharetest for a
// test, and by nothing else, so no other test binary and no developer tool starts a helper that outlives
// it, or reaches the user's.
func TestOnlyFeovRecordShares(t *testing.T) {
	root := filepath.Join("..", "..")
	var calls []string
	files := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files++
		ast.Inspect(f, func(n ast.Node) bool {
			var name string
			switch n := n.(type) {
			case *ast.SelectorExpr:
				name = n.Sel.Name
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok {
					name = id.Name
				}
			}
			if name == "ShareHelpers" {
				rel, _ := filepath.Rel(root, p)
				calls = append(calls, filepath.ToSlash(rel))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(calls)
	want := []string{"cmd/feov-record/main.go", "internal/nativehelper/sharetest/sharetest.go"}
	if !slices.Equal(calls, want) {
		t.Errorf("ShareHelpers is used in %q, of %d files; want one use in each of %q", calls, files, want)
	}
}
