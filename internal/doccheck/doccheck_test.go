package doccheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// moduleRoot is the repository root, relative to this package's folder,
// where go test runs.
const moduleRoot = "../.."

// TestDocComments fails with one line per declaration that breaks the
// documentation standard described in the package comment.
func TestDocComments(t *testing.T) {
	fset := token.NewFileSet()
	documented := map[string]bool{} // package folder -> has a package comment
	files := 0
	var problems []string
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != moduleRoot && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		files++
		dir := filepath.Dir(path)
		documented[dir] = documented[dir] || f.Doc != nil
		problems = append(problems, checkFile(fset, f)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatalf("found no Go files under %s; is moduleRoot right?", moduleRoot)
	}
	for dir, ok := range documented {
		if !ok {
			problems = append(problems, dir+": package has no package comment")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

// checkFile returns a problem for each function, method or type in f that
// lacks a doc comment or whose comment does not start with its name.
func checkFile(fset *token.FileSet, f *ast.File) []string {
	var problems []string
	check := func(pos token.Pos, kind, name string, doc *ast.CommentGroup) {
		where := fset.Position(pos)
		loc := filepath.ToSlash(strings.TrimPrefix(where.Filename, moduleRoot+"/")) + ":" + strconv.Itoa(where.Line)
		switch {
		case doc == nil:
			problems = append(problems, loc+": "+kind+" "+name+" has no doc comment")
		case !startsWithName(doc.Text(), name):
			problems = append(problems, loc+": doc comment for "+kind+" "+name+" should start with its name")
		}
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == "init" || d.Name.Name == "main" && d.Recv == nil && f.Name.Name == "main" {
				if d.Doc == nil {
					check(d.Pos(), "func", d.Name.Name, nil)
				}
				continue // these cannot be referred to by name, so any wording is fine
			}
			check(d.Pos(), "func", d.Name.Name, d.Doc)
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts := spec.(*ast.TypeSpec)
				doc := ts.Doc
				if doc == nil && len(d.Specs) == 1 {
					doc = d.Doc
				}
				check(ts.Pos(), "type", ts.Name.Name, doc)
			}
		}
	}
	return problems
}

// startsWithName reports whether a doc comment begins with name, either as
// its first word or after an article, as in "A Note is…".
func startsWithName(text, name string) bool {
	words := strings.Fields(text)
	if len(words) > 1 && (words[0] == "A" || words[0] == "An" || words[0] == "The") {
		words = words[1:]
	}
	return len(words) > 0 && strings.TrimRight(words[0], ".,:;") == name
}
