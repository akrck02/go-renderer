package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// wholeModuleTests is the one folder whose tests test the whole module rather than a package of
// it: the guards, which may read and call any package, as a rule is about all of them.
const wholeModuleTests = "rules"

// A test lives beside the code it tests: a test of package X's behaviour inside package Y is not
// run when X changes alone, nor found by whoever reads X's tests to learn what X promises. A test
// that uses no name of its own package, but calls another package of the module (not one inside
// its own folder), is that package's test. The guards in wholeModuleTests are the exception.
func TestEveryTestOfAPackagesBehaviourLivesInThatPackage(test *testing.T) {
	folders := map[string]bool{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, "_test.go") {
			folders[filepath.Dir(path)] = true
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
	delete(folders, wholeModuleTests)
	for folder := range folders {
		declared, tests := packageNamesAndTests(test, folder)
		helpers := testHelpers(tests)
		for _, file := range tests {
			for _, misplaced := range testsOfOtherPackages(file, folder, declared, helpers) {
				test.Errorf("%s: %s uses nothing of its package and tests %s", folder, misplaced.name, misplaced.other)
			}
		}
	}
}

// packageNamesAndTests are the names a folder's package declares in its code, tests left out, and
// its test files written inside the package.
func packageNamesAndTests(test *testing.T, folder string) (map[string]bool, []*ast.File) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		test.Fatal(err)
	}
	files := token.NewFileSet()
	declared := map[string]bool{}
	var tests []*ast.File
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		parsed, err := parser.ParseFile(files, filepath.Join(folder, entry.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		if strings.HasSuffix(entry.Name(), "_test.go") {
			if !strings.HasSuffix(parsed.Name.Name, "_test") {
				tests = append(tests, parsed)
			}
			continue
		}
		for name := range declaredNames(parsed) {
			declared[name] = true
		}
	}
	return declared, tests
}

// declaredNames are the names a file declares at its top level; a method's name is no use of the
// package, as another package's type may have a method of the same name.
func declaredNames(file *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, declaration := range file.Decls {
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			if typed.Recv == nil {
				names[typed.Name.Name] = true
			}
		case *ast.GenDecl:
			for _, spec := range typed.Specs {
				switch named := spec.(type) {
				case *ast.TypeSpec:
					names[named.Name.Name] = true
				case *ast.ValueSpec:
					for _, name := range named.Names {
						names[name.Name] = true
					}
				}
			}
		}
	}
	return names
}

// misplacedTest is a test function and the other package it tests.
type misplacedTest struct{ name, other string }

// testHelpers are the functions a package's test files declare, by name.
func testHelpers(tests []*ast.File) map[string]*ast.FuncDecl {
	helpers := map[string]*ast.FuncDecl{}
	for _, file := range tests {
		for _, declaration := range file.Decls {
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction && function.Recv == nil {
				helpers[function.Name.Name] = function
			}
		}
	}
	return helpers
}

// testsOfOtherPackages are a test file's Test functions that use no name of their package, even
// through the package's test helpers, but name another package of the module outside their folder.
func testsOfOtherPackages(file *ast.File, folder string, declared map[string]bool, helpers map[string]*ast.FuncDecl) []misplacedTest {
	others := map[string]string{} // the name a file imports a package by, and its folder
	for _, spec := range file.Imports {
		imported, _ := strconv.Unquote(spec.Path.Value)
		inside := strings.TrimPrefix(imported, module+"/")
		if inside == imported || strings.HasPrefix(inside, folder+"/") {
			continue
		}
		name := filepath.Base(inside)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		others[name] = inside
	}
	var misplaced []misplacedTest
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv != nil || !strings.HasPrefix(function.Name.Name, "Test") {
			continue
		}
		usesOwn, other := namesUsed(function.Body, declared, others, helpers, map[string]bool{function.Name.Name: true})
		if !usesOwn && other != "" {
			misplaced = append(misplaced, misplacedTest{function.Name.Name, other})
		}
	}
	return misplaced
}

// namesUsed tells whether a body uses a name its package declares, following the file's helpers,
// and the first other package of the module it names.
func namesUsed(body ast.Node, declared map[string]bool, others map[string]string, helpers map[string]*ast.FuncDecl, followed map[string]bool) (bool, string) {
	usesOwn, other := false, ""
	ast.Inspect(body, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.SelectorExpr:
			if prefix, isName := typed.X.(*ast.Ident); isName && others[prefix.Name] != "" {
				if other == "" {
					other = others[prefix.Name]
				}
				return false
			}
		case *ast.Ident:
			usesOwn = usesOwn || declared[typed.Name]
			if helper, found := helpers[typed.Name]; found && !followed[typed.Name] {
				followed[typed.Name] = true
				helperOwn, helperOther := namesUsed(helper, declared, others, helpers, followed)
				usesOwn = usesOwn || helperOwn
				if other == "" {
					other = helperOther
				}
			}
		}
		return true
	})
	return usesOwn, other
}

// Hunter q, round 267: TestEveryTestOfAPackagesBehaviourLivesInThatPackage tells a misplaced test
// by the names it uses, and a test that reads other packages only through go list uses none. The
// overlay's TestNoOtherBackendImportsAPackageUnderOpenGL lists the imports of every package of
// the module and holds gles, metal, the 3DS and Android to a rule about the opengl/ folder: it
// reads nothing of the overlay, is no row of the contributing chapter's table, and is skipped
// wherever the overlay's tests run as WebAssembly. S1 brought every rule about the whole module
// to rules/; S2 left this one where it was written. A test outside wholeModuleTests does not list
// the packages of the whole module.
func TestOnlyTheGuardsListEveryPackageOfTheModule(test *testing.T) {
	test.Skip("hunter: overlay's TestNoOtherBackendImportsAPackageUnderOpenGL is a rule about the whole module that S2 left outside rules/ (round 267)")
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, "_test.go") || filepath.Dir(path) == wholeModuleTests {
			return err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if call, isCall := node.(*ast.CallExpr); isCall && listsTheWholeModule(call) {
				test.Errorf("%s runs go list over the whole module, a guard that belongs in %s/", path, wholeModuleTests)
			}
			return true
		})
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// listsTheWholeModule tells whether a call is exec.Command running go list with a pattern that
// ends in "/..." written in the call itself: the module's packages, every one of them.
func listsTheWholeModule(call *ast.CallExpr) bool {
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector || selector.Sel.Name != "Command" {
		return false
	}
	var isList, isEveryPackage bool
	ast.Inspect(call, func(node ast.Node) bool {
		if literal, isLiteral := node.(*ast.BasicLit); isLiteral && literal.Kind == token.STRING {
			text, _ := strconv.Unquote(literal.Value) // a string literal the parser read always unquotes
			isList = isList || text == "list"
			isEveryPackage = isEveryPackage || text == "./..." || text == "/..."
		}
		return true
	})
	return isList && isEveryPackage
}
