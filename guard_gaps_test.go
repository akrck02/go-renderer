package main

import (
	"go/ast"
	"go/build"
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

// The tests in this file hold the structure's rules where the root tests above leave a gap: each
// names the smallest edit that breaks the rule and that the rule's own test lets through.

// gapSkip is the reason every test here is skipped until the rule's owner takes it up.
const gapSkip = "hunter: a plausible break the rule's own test lets through (round 195); this test catches it and passes on today's code"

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
// backend that the backend does not import (android/java) may import another backend unseen:
// android/java importing opengl passes every root test.
func TestNoPackageInsideABackendImportsAnotherBackend(test *testing.T) {
	test.Skip(gapSkip)
	for name, found := range modulePackages(test) {
		for _, backend := range backendsAndPlatforms {
			if !isInside(name, backend) {
				continue
			}
			for dependency := range found.dependencies {
				for _, other := range backendsAndPlatforms {
					if other != backend && isInside(dependency, other) && !sharedForNow[dependency] {
						test.Errorf("%s, inside %s, imports %s", name, backend, dependency)
					}
				}
			}
		}
	}
}

// TestTheSceneAndWhatFillsItImportNothingThatDraws reads only the packages it names. One inside
// them (scene/sample) may import what draws: scene/sample importing gles, with floors.py run as
// the floors test asks, passes every root test.
func TestNothingInsideTheDeviceFreePackagesImportsWhatDraws(test *testing.T) {
	test.Skip(gapSkip)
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
// in no build: svg importing gles in such a file passes every root test.
func TestEveryFileOfTheModuleIsInABuildTheFloorsRead(test *testing.T) {
	test.Skip(gapSkip)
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
// 48 lines passes every root test.
func TestEveryFunctionHeldByAPackageVariableIsShort(test *testing.T) {
	test.Skip(gapSkip)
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
	first, _, _ := strings.Cut(path, "/")
	return slices.Contains(authorsFolders, first) || slices.Contains(authorsFiles, path)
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
// cache keeps" over const MostPictures passes every root test.
func TestEveryPublicConstantsAndVariablesCommentStartsWithItsName(test *testing.T) {
	test.Skip(gapSkip)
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

// TestEveryTestOfAPackagesBehaviourLivesInThatPackage reads tests written inside the package. One
// written in the external test package (package gles_test) that uses only graphics passes every
// root test, where the same test in package gles fails.
func TestEveryExternalTestOfAPackagesBehaviourLivesInThatPackage(test *testing.T) {
	test.Skip(gapSkip)
	externals := map[string][]*ast.File{}
	files := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err == nil && strings.HasSuffix(parsed.Name.Name, "_test") {
			externals[filepath.Dir(path)] = append(externals[filepath.Dir(path)], parsed)
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
	for folder, tests := range externals {
		helpers := testHelpers(tests)
		for _, file := range tests {
			own := map[string]bool{ownImportName(file, folder): true}
			for _, misplaced := range testsOfOtherPackages(withoutOwnImport(file, folder), folder, own, helpers) {
				test.Errorf("%s: %s uses nothing of its package and tests %s", folder, misplaced.name, misplaced.other)
			}
		}
	}
}

// withoutOwnImport is a test file as testsOfOtherPackages reads it, without the import of the
// package it tests, which would count as another package.
func withoutOwnImport(file *ast.File, folder string) *ast.File {
	trimmed := *file
	trimmed.Imports = nil
	for _, spec := range file.Imports {
		if strings.Trim(spec.Path.Value, `"`) != module+"/"+filepath.ToSlash(folder) {
			trimmed.Imports = append(trimmed.Imports, spec)
		}
	}
	return &trimmed
}

// ownImportName is the name an external test file gives the package it tests.
func ownImportName(file *ast.File, folder string) string {
	for _, spec := range file.Imports {
		if strings.Trim(spec.Path.Value, `"`) != module+"/"+filepath.ToSlash(folder) {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return filepath.Base(folder)
	}
	return ""
}

// The error code tests look for errors.New and fmt.Errorf. A coded package that declares its own
// error type (type closedError struct{} with an Error method) makes errors without a code: gles
// returning one passes every root test. A type that wraps another error (Unwrap) keeps the code
// of what it wraps, as browser's stoppedAfterDrawing does.
func TestEveryErrorTypeOfACodedPackageWrapsAnError(test *testing.T) {
	test.Skip(gapSkip)
	for _, folder := range foldersThatDeclareCodes(test) {
		methods := map[string]map[string]bool{} // each type's methods, by the type's name
		for _, path := range packageFiles(test, folder) {
			parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				test.Fatal(err)
			}
			addMethods(methods, parsed)
		}
		for name, has := range methods {
			if has["Error"] && !has["Unwrap"] {
				test.Errorf("%s: %s is an error with no code, and wraps none", folder, name)
			}
		}
	}
}

// addMethods adds each method a file declares to its type's set.
func addMethods(methods map[string]map[string]bool, file *ast.File) {
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv == nil {
			continue
		}
		owner := receiverType(function.Recv)
		if methods[owner] == nil {
			methods[owner] = map[string]bool{}
		}
		methods[owner][function.Name.Name] = true
	}
}

// bareFileName is a file's name with no folder before it (scene.go, Activity.java), as a comment
// names one.
var bareFileName = regexp.MustCompile(`(?:^|[^/\w.-])([A-Za-z][A-Za-z0-9_-]*\.(?:go|md|py|java))\b`)

// TestEveryFileACommentNamesIsInTheRepository reads paths with a folder in them. A comment that
// names a file alone, the way most comments do ("as glb_reader.go reads a mesh"), may name one that
// moved or never was: it passes every root test.
func TestEveryFileACommentNamesAloneIsInTheRepository(test *testing.T) {
	test.Skip(gapSkip)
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
// counted: camera's entry commented out passes every root test.
func TestEveryPublicPackageHasAPageThatGenerateWrites(test *testing.T) {
	test.Skip(gapSkip)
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
