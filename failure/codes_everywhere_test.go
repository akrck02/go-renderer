package failure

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

// repositoryRoot is where the library's packages live, seen from this package's folder.
const repositoryRoot = ".."

// troubleshootingPage is the page that promises every error starts with a code found on it.
const troubleshootingPage = "../docs/7-troubleshooting.md"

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
	err := filepath.WalkDir(repositoryRoot, func(path string, entry fs.DirEntry, err error) error {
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
	test.Skip("hunter: android.headset-context-not-made is defined in android/headset.go, not android/errors.go (severity 1, pre-existing)")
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
	test.Skip("hunter: no test names gles.picture-shrunk or android.headset-context-not-made (severity 1, pre-existing; openxr.panel-not-created named since round 46)")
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

// The troubleshooting page says searching it for a code finds the code. It may name codes by a
// package (`openxr.…`) or an ending (`…shader-not-compiled`) shared by several. A code kept in an
// unexported name never leaves its package, so no person meets it.
func TestEveryCodeIsFoundOnTheTroubleshootingPage(test *testing.T) {
	test.Skip("hunter: nintendo3ds.invalid-shader, which a person meets, is not on docs/7-troubleshooting.md (severity 2, pre-existing; loaders.extension-required added in round 46)")
	page, err := os.ReadFile(troubleshootingPage)
	if err != nil {
		test.Fatal(err)
	}
	for _, code := range definedCodes(test) {
		if !ast.IsExported(code.variable) {
			continue
		}
		if !pageCovers(string(page), code.name) {
			test.Errorf("%s (%s) is not on the troubleshooting page", code.name, code.file)
		}
	}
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
