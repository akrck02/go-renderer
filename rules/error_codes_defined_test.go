package rules

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// troubleshootingPages are the pages of the chapter that promises every error starts with a code
// found on them.
const troubleshootingPages = "docs/7-troubleshooting/*.md"

// definedCode is one failure.Define in the library's own code.
type definedCode struct {
	name     string // the code, as printed: "loaders.model-not-found"
	variable string // the Go name it is kept in: "ModelNotFound"
	file     string // the file that defines it, from the repository root
}

// definedCodes finds every failure.Define outside tests and this package's own comment example.
func definedCodes(test *testing.T) []definedCode {
	test.Helper()
	var codes []definedCode
	files := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		for _, declaration := range parsed.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral || general.Tok != token.VAR {
				continue
			}
			for _, spec := range general.Specs {
				codes = append(codes, codesIn(spec.(*ast.ValueSpec), path)...)
			}
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return codes
}

// codesIn reads the codes one var line defines with failure.Define.
func codesIn(spec *ast.ValueSpec, path string) []definedCode {
	var codes []definedCode
	for index, value := range spec.Values {
		call, isCall := value.(*ast.CallExpr)
		if !isCall || len(call.Args) == 0 {
			continue
		}
		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector || selector.Sel.Name != "Define" {
			continue
		}
		literal, isLiteral := call.Args[0].(*ast.BasicLit)
		if !isLiteral {
			continue
		}
		name, err := strconv.Unquote(literal.Value)
		if err != nil {
			continue // not a plain string; no code of the library is written so
		}
		codes = append(codes, definedCode{name: name, variable: spec.Names[index].Name, file: path})
	}
	return codes
}

// The author's rules: codes are declared once, near the top of each package's errors file, so
// one file per package lists everything the package can fail with.
func TestEveryCodeIsDefinedOnceInItsPackagesErrorsFile(test *testing.T) {
	seen := map[string]string{}
	for _, code := range definedCodes(test) {
		if earlier, found := seen[code.name]; found {
			test.Errorf("%s is defined in %s and again in %s", code.name, earlier, code.file)
		}
		seen[code.name] = code.file
		if filepath.Base(code.file) != "errors.go" {
			test.Errorf("%s is defined in %s, not in an errors.go", code.name, code.file)
		}
	}
}

// The author's rules: a test checks that each constructor returns its own code. A code no test
// of its package names cannot be checked by any.
func TestEveryCodeIsNamedByATestOfItsPackage(test *testing.T) {
	for _, code := range definedCodes(test) {
		tests, err := filepath.Glob(filepath.Join(filepath.Dir(code.file), "*_test.go"))
		if err != nil {
			test.Fatal(err)
		}
		if !anyFileNames(test, tests, code.variable) {
			test.Errorf("no test beside %s names %s (%s)", code.file, code.variable, code.name)
		}
	}
}

// The troubleshooting chapter says searching it for a code finds the code. It may name codes by a
// package (`opengl.…`) or an ending (`…shader-not-compiled`) shared by several. A code kept in an
// unexported name is on the page too: wrapped as the cause of an exported one, it is printed
// after it (overlay.font-not-read: …: fontfiles.not-a-font: …), and a person searches for it.
func TestEveryCodeIsFoundOnTheTroubleshootingPage(test *testing.T) {
	page := troubleshootingChapter(test)
	for _, code := range definedCodes(test) {
		if !pageCovers(page, code.name) {
			test.Errorf("%s (%s) is not on the troubleshooting page", code.name, code.file)
		}
	}
}

// troubleshootingChapter is the text of every troubleshooting page, one after the other.
func troubleshootingChapter(test *testing.T) string {
	test.Helper()
	paths, err := filepath.Glob(troubleshootingPages)
	if err != nil || len(paths) == 0 {
		test.Fatalf("no troubleshooting pages at %s: %v", troubleshootingPages, err)
	}
	var chapter strings.Builder
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		chapter.Write(content)
		chapter.WriteString("\n")
	}
	return chapter.String()
}

// pageCovers says whether the page names the code whole, by its ending, by its package in a
// heading, or by its package on a line that names its ending. The opening lines name packages
// only as examples, so a package outside a heading covers nothing.
func pageCovers(page, name string) bool {
	if strings.Contains(page, name) {
		return true
	}
	packageName, ending, _ := strings.Cut(name, ".")
	if strings.Contains(page, "…"+ending) {
		return true
	}
	for _, line := range strings.Split(page, "\n") {
		if strings.HasPrefix(line, "#") && strings.Contains(line, "`"+packageName+".…`") {
			return true
		}
		if strings.Contains(line, "`"+packageName+".`") && strings.Contains(line, ending) {
			return true
		}
	}
	return false
}

// anyFileNames says whether any of the files holds the word.
func anyFileNames(test *testing.T, paths []string, word string) bool {
	test.Helper()
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		if strings.Contains(string(content), word) {
			return true
		}
	}
	return false
}

// A program that filters its logs by the code the migration page gives must find that code: each
// code the page names is one the library defines. The page says gltf's codes still read
// `loaders.…`, so a row that calls the old tide error `gltf.invalid-gltf` sends a search nowhere.
func TestEveryCodeTheMigrationPageNamesIsDefined(test *testing.T) {
	page, err := os.ReadFile(migrationPage)
	if err != nil {
		test.Fatal(err)
	}
	defined := map[string]bool{}
	for _, code := range definedCodes(test) {
		defined[code.name] = true
	}
	for _, named := range regexp.MustCompile("`([a-z0-9]+\\.[a-z0-9]+(?:-[a-z0-9]+)+)`").FindAllStringSubmatch(string(page), -1) {
		if !defined[named[1]] {
			test.Errorf("the migration page names %s, which no failure.Define makes", named[1])
		}
	}
}

// formerPackageNames are the code prefixes kept from a package's old name when it moved: a code
// is a stable name, and a move that changed no behaviour changed no code.
var formerPackageNames = map[string]string{
	"gltf":    "loaders",    // gltf's codes read loaders.… (docs/6-project/3-moving-to-v0.5.md)
	"desktop": "windowloop", // window/desktop was windowloop
}

// A code's name starts with the name of the package that defines it, a dot, and words joined by
// dashes, so a person who searches for "opengl." finds what opengl can fail with. A program's
// codes (package main) start with the program's folder, as visor.…; a package that moved keeps its
// former name.
func TestEveryCodeStartsWithItsPackagesName(test *testing.T) {
	shape := regexp.MustCompile(`^[a-z0-9]+\.[a-z0-9]+(-[a-z0-9]+)*$`)
	files := token.NewFileSet()
	for _, code := range definedCodes(test) {
		parsed, err := parser.ParseFile(files, code.file, nil, parser.PackageClauseOnly)
		if err != nil {
			test.Fatal(err)
		}
		owner := parsed.Name.Name
		if owner == "main" {
			owner = filepath.Base(filepath.Dir(code.file))
		}
		prefix, _, _ := strings.Cut(code.name, ".")
		if !shape.MatchString(code.name) || (prefix != owner && prefix != formerPackageNames[owner]) {
			test.Errorf("%s, defined in %s, is not %q followed by words joined by dashes", code.name, code.file, owner+".")
		}
	}
}

// A person who reads a code in the docs and searches the code for it must find it: every code a
// page outside the proposals names, in backticks or not, is one failure.Define makes. A name is
// taken for a code when it starts with a prefix some code has (opengl., loaders.…) and its words
// are joined by dashes. Proposals are records of their time and may name codes since renamed.
func TestEveryCodeTheDocsNameIsDefined(test *testing.T) {
	defined, prefixes := map[string]bool{}, map[string]bool{}
	for _, code := range definedCodes(test) {
		defined[code.name] = true
		prefix, _, _ := strings.Cut(code.name, ".")
		prefixes[prefix] = true
	}
	named := regexp.MustCompile(`\b([a-z0-9]+)\.([a-z0-9]+(?:-[a-z0-9]+)+)\b`)
	err := filepath.WalkDir("docs", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() && path == filepath.Join("docs", "proposals") {
			return cmp.Or(err, filepath.SkipDir)
		}
		if entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		page, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range named.FindAllStringSubmatch(string(page), -1) {
			if prefixes[match[1]] && !defined[match[0]] {
				test.Errorf("%s names %s, which no failure.Define makes", path, match[0])
			}
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}
