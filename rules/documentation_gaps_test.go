package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The gaps of the rules about what comments and the reference name, as guard_gaps_test.go holds
// the others: each names the smallest edit that breaks the rule and that the rule's own test lets
// through.

// bareFileName is a file's name with no folder before it (scene.go, Activity.java), as a comment
// names one.
var bareFileName = regexp.MustCompile(`(?:^|[^/\w.-])([A-Za-z][A-Za-z0-9_-]*\.(?:go|md|py|java))\b`)

// TestEveryFileACommentNamesIsInTheRepository reads paths with a folder in them. A comment that
// names a file alone, the way most comments do ("as glb_reader.go reads a mesh"), may name one that
// moved or never was: it passes every other guard.
func TestEveryFileACommentNamesAloneIsInTheRepository(test *testing.T) {
	names := map[string]bool{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		names[entry.Name()] = true
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range moduleSources(test) {
		if isAuthors(path) {
			continue
		}
		for _, named := range bareNamesInComments(test, path) {
			if !names[named] {
				test.Errorf("%s names %s, which is not in the repository", path, named)
			}
		}
	}
}

// bareNamesInComments are the file names, with no folder, a Go file's comments name.
func bareNamesInComments(test *testing.T, path string) []string {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	if err != nil {
		test.Fatal(err)
	}
	preamble := cgoPreamble(parsed)
	var named []string
	for _, group := range parsed.Comments {
		if group == preamble {
			continue
		}
		for _, found := range bareFileName.FindAllStringSubmatch(group.Text(), -1) {
			named = append(named, found[1])
		}
	}
	return named
}

// cgoPreamble is the comment above import "C", which holds C code and not prose (nil when there is
// none).
func cgoPreamble(file *ast.File) *ast.CommentGroup {
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if isGeneral && general.Tok == token.IMPORT && len(general.Specs) == 1 &&
			general.Specs[0].(*ast.ImportSpec).Path.Value == `"C"` {
			return general.Doc
		}
	}
	return nil
}

// TestEveryPublicPackageHasAPageInTheReference reads every line of generate.py that looks like a
// package's entry, comments included. A page taken out with a # before its entry is still
// counted: camera's entry commented out passes every other guard.
func TestEveryPublicPackageHasAPageThatGenerateWrites(test *testing.T) {
	script, err := os.ReadFile("docs/5-reference/generate.py")
	if err != nil {
		test.Fatal(err)
	}
	var paged []string
	for _, line := range strings.Split(string(script), "\n") {
		code, _, _ := strings.Cut(line, "#")
		for _, listed := range referencePage.FindAllStringSubmatch(code, -1) {
			paged = append(paged, listed[1])
		}
	}
	for name := range modulePackages(test) {
		if isPublic(name) && !slices.Contains(paged, name) {
			test.Errorf("%s is public but has no page in the reference", name)
		}
	}
}
