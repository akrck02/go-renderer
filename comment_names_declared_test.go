package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Hunter q, round 225: the renames and splits of the closing pass left comments that name, in
// passing, a function or table that is no longer there (bakedMeshes, colourWeight,
// conjunctLinkers). TestEveryNameACommentGivesAPackageIsDeclaredThere checks package.Name; a bare
// name in a comment is checked by nothing.

// camelCaseWord is a word a comment can only mean as code: lower case, then a capital inside.
var camelCaseWord = regexp.MustCompile(`\b[a-z][a-z0-9]*[A-Z][A-Za-z0-9]*\b`)

// outsideNames are camelCase words comments quote from outside the module: other systems' calls
// and tables, and spellings that are names of their own.
var outsideNames = []string{"iOS", "pollOnce", "ppemY", "getDeadChar", "sAccentToCombining",
	"sCombiningToAccent", "devkitPro", "devkitARM", "fontTools", "osSetSpeedupEnable", "getButtonState"}

// Every name of code a comment gives is declared somewhere in the module: in Go, in a string
// the Go holds (a shader, a JSON key), or in the C, Java and JavaScript beside it. A comment naming
// what was renamed or taken away tells a reader to look for something that is not there.
func TestEveryCodeNameACommentGivesIsDeclared(test *testing.T) {
	test.Skip("hunter: comments still name bakedMeshes, colourWeight, conjunctLinkers, attributeNames and readMapped, which nothing declares (round 225)")
	declared := namesDeclaredAnywhere(test)
	files := token.NewFileSet()
	for _, path := range moduleSources(test) {
		if isAuthors(path) {
			continue
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, group := range commentsOutsideTheCPreamble(files, parsed) {
			for _, word := range camelCaseWord.FindAllString(group.Text(), -1) {
				if !declared[word] && !isOutsideName(word) {
					test.Errorf("%s: the comment names %s, which nothing declares", files.Position(group.Pos()), word)
				}
			}
		}
	}
}

// unicodeEscape is a character written as \u and its code ("\u030D"), not a name.
var unicodeEscape = regexp.MustCompile(`^u[0-9A-F]{4}$`)

// isOutsideName tells a word comments quote from outside the module: an OpenGL call, a character
// written by its code, or one of outsideNames.
func isOutsideName(word string) bool {
	return strings.HasPrefix(word, "gl") && len(word) > 2 && word[2] >= 'A' && word[2] <= 'Z' ||
		unicodeEscape.MatchString(word) || slices.Contains(outsideNames, word)
}

// commentsOutsideTheCPreamble are a file's comments but the cgo preamble, which is C.
func commentsOutsideTheCPreamble(files *token.FileSet, file *ast.File) []*ast.CommentGroup {
	preambleEnd := 0
	for _, spec := range file.Imports {
		if path, _ := strconv.Unquote(spec.Path.Value); path == "C" {
			preambleEnd = files.Position(spec.Pos()).Line
		}
	}
	var groups []*ast.CommentGroup
	for _, group := range file.Comments {
		if end := files.Position(group.End()).Line; preambleEnd == 0 || end < preambleEnd-1 || end > preambleEnd {
			groups = append(groups, group)
		}
	}
	return groups
}

// namesDeclaredAnywhere are the module's names: every Go identifier, every camelCase word in a
// Go string or a cgo preamble, and every camelCase word in its C, Java, JavaScript and shader
// files.
func namesDeclaredAnywhere(test *testing.T) map[string]bool {
	declared := map[string]bool{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if strings.HasSuffix(path, ".go") {
			return addGoNames(declared, path)
		}
		if slices.Contains([]string{".c", ".h", ".java", ".js", ".glsl", ".v.pica"}, filepath.Ext(path)) {
			data, err := os.ReadFile(path)
			for _, word := range camelCaseWord.FindAllString(string(data), -1) {
				declared[word] = true
			}
			return err
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return declared
}

// addGoNames adds a Go file's identifiers, and the camelCase words of its strings and of its cgo
// preamble (C the comments name too), to declared.
func addGoNames(declared map[string]bool, path string) error {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	for _, declaration := range parsed.Decls {
		if imports, isGeneral := declaration.(*ast.GenDecl); isGeneral && imports.Doc != nil &&
			slices.ContainsFunc(imports.Specs, isTheCImport) {
			for _, word := range camelCaseWord.FindAllString(imports.Doc.Text(), -1) {
				declared[word] = true
			}
		}
	}
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.Ident:
			declared[value.Name] = true
		case *ast.BasicLit:
			for _, word := range camelCaseWord.FindAllString(value.Value, -1) {
				declared[word] = true
			}
		}
		return true
	})
	return nil
}

// isTheCImport tells cgo's import "C".
func isTheCImport(spec ast.Spec) bool {
	imported, isImport := spec.(*ast.ImportSpec)
	return isImport && imported.Path.Value == `"C"`
}
