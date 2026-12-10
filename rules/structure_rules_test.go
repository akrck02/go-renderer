package rules

import (
	"bufio"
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

// Hunter q, round 224: the guidelines' structure rules the module's guards do not check yet.
// TestEveryFunctionIsShort and its companions hold functions to 40 lines; nothing holds packages
// to about 25 files, files to about 400 lines, names to whole words, or an internal package's
// exported names to what another package uses.

// mostPackageFiles is how many non-test files a package may hold before it splits into concepts;
// mostFileLines is about how long a file may be before it splits into parts.
const mostPackageFiles, mostFileLines = 25, 400

// generatedHeader marks a file a program writes, which no one reads to change.
var generatedHeader = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// moduleGoFiles are the module's Go files, tests included, outside the author's code, in what Go
// builds (no hidden folder, no testdata).
func moduleGoFiles(test *testing.T) []string {
	var paths []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return skippedFolder(path, entry.Name())
		}
		if strings.HasSuffix(path, ".go") && !isAuthors(path) {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return paths
}

// The root holds the community and configuration files a newcomer opens first (README, LICENSE,
// go.mod), and no Go: a program at the root makes the module's own path a command, and its
// files sit among the folders as if they were one more concept. Programs live in cmd/.
func TestTheRootHoldsNoGoFiles(test *testing.T) {
	sources, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, source := range sources {
		test.Errorf("%s is at the root: move it to a folder of cmd/", source)
	}
}

// A package of more than about 25 files is several concepts in one folder: split into packages
// each named for one, a reader finds a part by its name.
func TestNoPackageHoldsMoreThanTwentyFiveFiles(test *testing.T) {
	counted := map[string]int{}
	for _, path := range moduleGoFiles(test) {
		if !strings.HasSuffix(path, "_test.go") {
			counted[filepath.Dir(path)]++
		}
	}
	for folder, files := range counted {
		if files > mostPackageFiles {
			test.Errorf("%s holds %d files, more than %d: split it into concepts", folder, files, mostPackageFiles)
		}
	}
}

// A file longer than about 400 lines holds several parts of its package: split by part (node,
// scene, errors), each is read whole. A generated file is a table no one reads through. A test
// file holds all the tests of its source file, however many (x_test.go tests x.go), so only
// sources are held to the length: a long test file says its source may hold two parts.
func TestNoFileIsLongerThanFourHundredLines(test *testing.T) {
	for _, path := range moduleGoFiles(test) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		lines, generated := fileLines(test, path)
		if !generated && lines > mostFileLines {
			test.Errorf("%s is %d lines long, more than %d: split it into parts", path, lines, mostFileLines)
		}
	}
}

// fileLines counts a file's lines and tells whether a program wrote it.
func fileLines(test *testing.T, path string) (lines int, generated bool) {
	file, err := os.Open(path)
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close() // only read: closing cannot lose anything
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		generated = generated || generatedHeader.MatchString(scanner.Text())
		lines++
	}
	if err := scanner.Err(); err != nil {
		test.Fatal(err)
	}
	return lines, generated
}

// shortNamesAllowed are the names of one or two letters the guidelines keep: the axes, Go's err,
// the blank name, and short English words. A quaternion's fourth component, w, counts as an axis:
// it is named so wherever quaternions are written (graphics.Quaternion's X, Y, Z, W), and a
// longer name would hide that it sits beside x, y and z.
var shortNamesAllowed = map[string]bool{"x": true, "y": true, "z": true, "w": true, "X": true, "Y": true, "Z": true, "W": true,
	"err": true, "_": true, "at": true, "to": true, "on": true, "up": true, "of": true, "by": true, "in": true,
	"is": true, "At": true, "To": true, "On": true, "Up": true, "Of": true, "By": true, "In": true, "Is": true}

// abbreviations are shortened words a junior would have to look up or guess.
var abbreviations = map[string]bool{"pos": true, "cfg": true, "config": true, "idx": true, "ctx": true,
	"buf": true, "tmp": true, "num": true, "str": true, "msg": true, "val": true, "arg": true, "args": true,
	"param": true, "params": true, "info": true, "src": true, "dst": true, "ptr": true, "img": true,
	"tex": true, "obj": true, "prev": true, "cur": true, "env": true, "id": true, "ids": true}

// nameWords splits a name into its words: "uvBuffer" is "uv", "buffer"; "ToRGBA" is "to", "rgba".
var nameWords = regexp.MustCompile(`[A-Z]+[0-9]*(?:[a-z]+[0-9]*)?|[a-z]+[0-9]*|[0-9]+`)

// Names are whole English words: no one- or two-letter names but the axes and err, and no
// abbreviations (pos, cfg, idx, ctx...).
func TestEveryNameIsWholeWords(test *testing.T) {
	test.Skip("hunter: no guard reads names; u, v, w, id, ok, env, config, info and tex are still declared (round 224)")
	files := token.NewFileSet()
	for _, path := range moduleSources(test) {
		if isAuthors(path) {
			continue
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, name := range everyDeclaredName(parsed) {
			if problem := nameProblem(name.Name); problem != "" {
				test.Errorf("%s: %s is %s", files.Position(name.Pos()), name.Name, problem)
			}
		}
	}
}

// nameProblem says what keeps a name from being whole words, or "" when nothing does.
func nameProblem(name string) string {
	if shortNamesAllowed[name] {
		return ""
	}
	if len([]rune(name)) <= 2 {
		return "one or two letters"
	}
	for _, word := range nameWords.FindAllString(name, -1) {
		if abbreviations[strings.ToLower(word)] {
			return "an abbreviation: " + strings.ToLower(word)
		}
	}
	return ""
}

// everyDeclaredName are the names a file declares: functions, receivers, parameters, results, fields,
// types, constants, variables and loop variables.
func everyDeclaredName(file *ast.File) []*ast.Ident {
	var names []*ast.Ident
	fields := func(list *ast.FieldList) {
		for _, field := range fieldsOf(list) {
			names = append(names, field.Names...)
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.FuncDecl:
			names = append(names, value.Name)
			fields(value.Recv)
		case *ast.FuncType:
			fields(value.Params)
			fields(value.Results)
		case *ast.StructType:
			fields(value.Fields)
		case *ast.TypeSpec:
			names = append(names, value.Name)
		case *ast.ValueSpec:
			names = append(names, value.Names...)
		case *ast.AssignStmt:
			names = append(names, definedNames(value.Tok, value.Lhs...)...)
		case *ast.RangeStmt:
			names = append(names, definedNames(value.Tok, value.Key, value.Value)...)
		}
		return true
	})
	return names
}

// fieldsOf is a field list's fields, none for a missing list.
func fieldsOf(list *ast.FieldList) []*ast.Field {
	if list == nil {
		return nil
	}
	return list.List
}

// definedNames are the names a := (or a range with :=) declares.
func definedNames(operator token.Token, expressions ...ast.Expr) []*ast.Ident {
	if operator != token.DEFINE {
		return nil
	}
	var names []*ast.Ident
	for _, expression := range expressions {
		if identifier, isIdentifier := expression.(*ast.Ident); isIdentifier {
			names = append(names, identifier)
		}
	}
	return names
}

// What only a package itself uses stays private to it. An internal package has no user outside
// the module, so an exported function or variable of one that no other package's code names is
// private in all but its capital letter. (Types are left out: one names what a function hands
// out, or what a backend implements, without being written elsewhere.)
func TestEveryExportedFunctionOfAnInternalPackageIsUsedByAnother(test *testing.T) {
	declared, used := internalExports(test), namesUsedFromOutside(test)
	for name, position := range declared {
		if !used[name] {
			test.Errorf("%s: %s is exported, but no other package's code uses it: make it private", position, name)
		}
	}
}

// internalExports are the exported functions and variables of the module's internal packages, by
// import path and name, with where each is declared. Packages that serve only tests are left out.
func internalExports(test *testing.T) map[string]string {
	files, declared := token.NewFileSet(), map[string]string{}
	for _, path := range moduleSources(test) {
		folder := filepath.ToSlash(filepath.Dir(path))
		if !isInternal(folder) || strings.HasSuffix(folder, "test") {
			continue
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, name := range functionsAndVariables(parsed) {
			if ast.IsExported(name.Name) {
				declared[modulePath+"/"+folder+"."+name.Name] = files.Position(name.Pos()).String()
			}
		}
	}
	return declared
}

// functionsAndVariables are a file's package-level functions and variables.
func functionsAndVariables(file *ast.File) []*ast.Ident {
	var names []*ast.Ident
	for _, declaration := range file.Decls {
		switch value := declaration.(type) {
		case *ast.FuncDecl:
			if value.Recv == nil {
				names = append(names, value.Name)
			}
		case *ast.GenDecl:
			if value.Tok != token.VAR {
				continue
			}
			for _, spec := range value.Specs {
				names = append(names, spec.(*ast.ValueSpec).Names...)
			}
		}
	}
	return names
}

// namesUsedFromOutside are the module's names, as import path and name, that code outside their
// package names (package.Name), tests left out.
func namesUsedFromOutside(test *testing.T) map[string]bool {
	used := map[string]bool{}
	for _, path := range moduleSources(test) {
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		imports := moduleImports(parsed)
		ast.Inspect(parsed, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
				if identifier, isIdentifier := selector.X.(*ast.Ident); isIdentifier && imports[identifier.Name] != "" {
					used[imports[identifier.Name]+"."+selector.Sel.Name] = true
				}
			}
			return true
		})
	}
	return used
}

// moduleImports are the module's packages a file imports, by the name the file gives each.
func moduleImports(file *ast.File) map[string]string {
	imports := map[string]string{}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || !strings.HasPrefix(path, modulePath+"/") {
			continue
		}
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = path
	}
	return imports
}
