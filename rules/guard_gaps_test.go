package rules

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The tests in this file hold the structure's rules where the other guards leave a gap: each
// names the smallest edit that breaks the rule and that the rule's own test lets through.
// documentation_gaps_test.go and test_and_error_gaps_test.go hold the rest of them.

// moduleSources are the module's Go files, tests left out, in what Go builds (no hidden folder,
// no testdata).
func moduleSources(test *testing.T) []string {
	var paths []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return paths
}

// TestNoBackendOrPlatformImportsAnother reads only the backend's own package. A package inside a
// backend that the backend does not import (platform/android/java) may import another backend
// unseen: platform/android/java importing opengl passes every other guard.
func TestNoPackageInsideABackendImportsAnotherBackend(test *testing.T) {
	for name, found := range modulePackages(test) {
		for _, backend := range backendsAndPlatforms {
			if !isInside(name, backend) {
				continue
			}
			for dependency := range found.dependencies {
				for _, other := range backendsAndPlatforms {
					if other != backend && isInside(dependency, other) {
						test.Errorf("%s, inside %s, imports %s", name, backend, dependency)
					}
				}
			}
		}
	}
}

// TestTheSceneAndWhatFillsItImportNothingThatDraws reads only the packages it names. One inside
// them (scene/sample) may import what draws: scene/sample importing gles, with floors.py run as
// the floors test asks, passes every other guard.
func TestNothingInsideTheDeviceFreePackagesImportsWhatDraws(test *testing.T) {
	for name, found := range modulePackages(test) {
		for _, free := range deviceFree {
			if !isInside(name, free) {
				continue
			}
			for _, forbidden := range drawing {
				if found.dependencies[forbidden] {
					test.Errorf("%s, inside %s, imports %s", name, free, forbidden)
				}
			}
		}
	}
}

// The floors read the imports of each build in builds, and TestEveryBuildTagOfTheModuleIsReadByTheFloors
// asks only that each tag be set by some build. A file for two tags no single build sets together
// (smallfonts && ownicons), or for a system no build reads (windows, or a _windows.go name), is
// in no build: svg importing gles in such a file passes every other guard.
func TestEveryFileOfTheModuleIsInABuildTheFloorsRead(test *testing.T) {
	for _, path := range moduleSources(test) {
		if isToolRunByHand(test, path) || inSomeBuild(test, path) {
			continue
		}
		test.Errorf("%s is in none of the builds the floors read", path)
	}
}

// isToolRunByHand tells whether a file is built only with the ignore tag, as a generator is.
func isToolRunByHand(test *testing.T, path string) bool {
	source, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	return strings.HasPrefix(string(source), "//go:build ignore")
}

// inSomeBuild tells whether one of the floors' builds compiles a file, by its //go:build line and
// its name's system and processor.
func inSomeBuild(test *testing.T, path string) bool {
	for _, environment := range builds {
		context := build.Default
		context.GOARCH = "amd64"
		context.CgoEnabled = false
		for _, setting := range environment.environment {
			key, value, _ := strings.Cut(setting, "=")
			switch key {
			case "GOOS":
				context.GOOS = value
			case "GOARCH":
				context.GOARCH = value
			case "CGO_ENABLED":
				context.CgoEnabled = value == "1"
			}
		}
		context.BuildTags = strings.Split(environment.tags, ",")
		matched, err := context.MatchFile(filepath.Dir(path), filepath.Base(path))
		if err != nil {
			test.Fatal(err)
		}
		if matched {
			return true
		}
	}
	return false
}

// TestEveryFunctionIsShort reads function declarations only. A function written as a value of a
// package variable (var parse = func() ..., as bake.go's gammaTable is) may be any length: one of
// 48 lines passes every other guard.
func TestEveryFunctionHeldByAPackageVariableIsShort(test *testing.T) {
	files := token.NewFileSet()
	for _, path := range moduleSources(test) {
		if isAuthors(path) {
			continue
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, function := range packageFunctionValues(parsed) {
			lines := files.Position(function.End()).Line - files.Position(function.Pos()).Line + 1
			if lines > mostFunctionLines {
				test.Errorf("%s: a function of %d lines, more than %d", files.Position(function.Pos()), lines, mostFunctionLines)
			}
		}
	}
}

// isAuthors tells whether a file is the author's own, which these rules leave alone.
func isAuthors(path string) bool {
	path = filepath.ToSlash(path)
	inAuthorsFolder := slices.ContainsFunc(authorsFolders, func(folder string) bool { return isInside(path, folder) })
	return inAuthorsFolder || slices.Contains(authorsFiles, path)
}

// packageFunctionValues are the functions a file's package variables are given as values.
func packageFunctionValues(file *ast.File) []*ast.FuncLit {
	var functions []*ast.FuncLit
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.VAR {
			continue
		}
		for _, spec := range general.Specs {
			for _, value := range spec.(*ast.ValueSpec).Values {
				if function, isFunction := value.(*ast.FuncLit); isFunction {
					functions = append(functions, function)
				}
			}
		}
	}
	return functions
}

// TestEveryPublicNamesCommentStartsWithItsName reads types, functions and methods. An exported
// constant or variable (an error code, a limit) may have any comment: "// the most pictures a
// cache keeps" over const MostPictures passes every other guard.
func TestEveryPublicConstantsAndVariablesCommentStartsWithItsName(test *testing.T) {
	for _, path := range moduleSources(test) {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			test.Fatal(err)
		}
		if file.Name.Name == "main" {
			continue
		}
		for _, name := range valuesNotStartingWithTheirName(file) {
			test.Errorf("%s: the comment of %s does not start with its name", path, name)
		}
	}
}

// valuesNotStartingWithTheirName are the exported constants and variables of a file whose own
// comment, where there is one, starts with none of the names it declares. A group's comment
// ("The ways a picture wraps.") speaks of the group, not of a name, and is left alone.
func valuesNotStartingWithTheirName(file *ast.File) []string {
	var wrong []string
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.CONST && general.Tok != token.VAR {
			continue
		}
		for _, spec := range general.Specs {
			value := spec.(*ast.ValueSpec)
			comment := value.Doc
			if comment == nil && !general.Lparen.IsValid() {
				comment = general.Doc
			}
			if comment != nil && !startsWithAnExportedName(comment.Text(), value.Names) {
				wrong = append(wrong, value.Names[0].Name)
			}
		}
	}
	return wrong
}

// startsWithAnExportedName tells whether a comment starts with one of the names, or whether none
// of them is exported.
func startsWithAnExportedName(comment string, names []*ast.Ident) bool {
	exported := false
	for _, name := range names {
		if !name.IsExported() {
			continue
		}
		exported = true
		if commentStartsWith(comment, name.Name) {
			return true
		}
	}
	return !exported
}
