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

// The guides teach a package through its names (`nintendo3ds.CheckTexture`, `input.State.KeyAxis`),
// and a name renamed or taken out in the code stays in the prose: nothing builds the docs. This
// test reads every name a page writes in backticks or in a fenced block of Go as package.Name,
// package.Type.Member or (*package.Type).Member, and asks that the package declare it. A package
// is found by its folder's name, and every file is read whatever its build constraints, so the 3DS
// and Android names count. A name written after a slash (`go-ui/window.Run`) is another module's,
// and is not read. The reference is generated from the code, and the proposals are history, so
// neither is read; the migration page names the old names on purpose, and only its new ones are.

// packageName is package.Name, package.Type.Member, or the method expression
// (*package.Type).Member, as a page writes it.
var packageName = regexp.MustCompile(`(?:^|[^/\w])([a-z][a-z0-9]*)\.([A-Z]\w*)(?:\)?\.([A-Z]\w*))?`)

// backticked is a span of code in Markdown.
var backticked = regexp.MustCompile("`[^`\n]+`")

// fencedGo is a fenced block of Go in Markdown, its code in the group.
var fencedGo = regexp.MustCompile("(?s)```go\n(.*?)```")

func TestEveryPackageNameTheGuidesWriteIsDeclared(test *testing.T) {
	declared := declaredNamesByPackage(test)
	for _, page := range guidePages(test) {
		text, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for _, missing := range undeclaredNamesOn(string(text), declared) {
			test.Errorf("%s names %s, which the package does not declare", page, missing)
		}
		for _, former := range formerPathsOn(string(text)) {
			test.Errorf("%s names %s, a package's path before v0.5.0", page, former)
		}
	}
}

// undeclaredNamesOn are the names of the module's packages a page writes, in backticks or in a
// fenced block of Go, that their package does not declare.
func undeclaredNamesOn(page string, declared map[string]map[string]bool) []string {
	spans := backticked.FindAllString(page, -1)
	for _, block := range fencedGo.FindAllStringSubmatch(page, -1) {
		spans = append(spans, block[1])
	}
	var missing []string
	for _, span := range spans {
		for _, found := range packageName.FindAllStringSubmatch(span, -1) {
			names, isPackage := declared[found[1]]
			if !isPackage {
				continue // another module's package, or the standard library's
			}
			written := found[2]
			if found[3] != "" && names[found[2]+"."] {
				written = found[2] + "." + found[3] // a member of a type
			}
			if !names[written] {
				missing = append(missing, found[1]+"."+written)
			}
		}
	}
	return missing
}

// migrationPage tells a program how to move to v0.5.0, so it names every former path and name on
// purpose: the guards that tell a former path or a missing name leave it out.
const migrationPage = "docs/6-project/3-moving-to-v0.5.md"

// oldQualifiers are the qualifiers of the old names the migration page writes: packages no longer
// in the module, and camera, whose aliases went to viewpoint.
var oldQualifiers = []string{"loaders", "frameloop", "windowloop", "camera"}

// guidePages are the Markdown pages people read, the README and CLAUDE.md among them, without
// the generated reference, the proposals and the migration page.
func guidePages(test *testing.T) []string {
	pages := []string{"README.md", "CLAUDE.md"}
	err := filepath.WalkDir("docs", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && isGeneratedOrHistory(path) {
			return filepath.SkipDir
		}
		if strings.HasSuffix(path, ".md") && path != migrationPage {
			pages = append(pages, path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return pages
}

// isGeneratedOrHistory reports whether a path of docs/ is in the generated reference or the
// proposals, which the guards do not read.
func isGeneratedOrHistory(path string) bool {
	return strings.HasPrefix(path, filepath.Join("docs", "5-reference")) ||
		strings.HasPrefix(path, filepath.Join("docs", "proposals"))
}

// declaredNamesByPackage is, for each folder name of the module's packages, the exported names
// its files declare: Name, "Type." for a type, and Type.Member for its methods and fields.
// Packages that share a folder name share one set.
func declaredNamesByPackage(test *testing.T) map[string]map[string]bool {
	declared := map[string]map[string]bool{}
	for _, path := range moduleSources(test) {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		folder := filepath.Base(filepath.Dir(path))
		if declared[folder] == nil {
			declared[folder] = map[string]bool{}
		}
		addExportedNames(file, declared[folder])
	}
	for _, names := range declared {
		promoteEmbeddedMembers(names)
	}
	for _, former := range formerPackages {
		if name := filepath.Base(former); declared[name] == nil {
			declared[name] = map[string]bool{} // a former name declares nothing
		}
	}
	return declared
}

// promoteEmbeddedMembers gives a type the members of the types it embeds from its own package,
// as Go does (Application.Update is Callbacks.Update): addExportedSpecNames records an embedded
// type as "Type.>Embedded".
func promoteEmbeddedMembers(names map[string]bool) {
	for range 3 { // embedded types of embedded types, a few levels down
		for name := range names {
			outer, embedded, isEmbedding := strings.Cut(name, ".>")
			if !isEmbedding {
				continue
			}
			for member := range names {
				if field, isMember := strings.CutPrefix(member, embedded+"."); isMember && field != "" {
					names[outer+"."+field] = true
				}
			}
		}
	}
}

// addExportedNames adds a file's exported names to a package's set.
func addExportedNames(file *ast.File, names map[string]bool) {
	for _, declaration := range file.Decls {
		switch declared := declaration.(type) {
		case *ast.FuncDecl:
			if declared.Recv == nil {
				names[declared.Name.Name] = true
				continue
			}
			names[receiverType(declared.Recv)+"."+declared.Name.Name] = true
		case *ast.GenDecl:
			for _, spec := range declared.Specs {
				addExportedSpecNames(spec, names)
			}
		}
	}
}

// addExportedSpecNames adds a type's, constant's or variable's names, a struct's fields and an
// interface's methods.
func addExportedSpecNames(spec ast.Spec, names map[string]bool) {
	switch declared := spec.(type) {
	case *ast.TypeSpec:
		name := declared.Name.Name
		names[name], names[name+"."] = true, true
		if structure, isStruct := declared.Type.(*ast.StructType); isStruct {
			for _, field := range structure.Fields.List {
				for _, fieldName := range field.Names {
					names[name+"."+fieldName.Name] = true
				}
				if embedded, isNamed := field.Type.(*ast.Ident); isNamed && len(field.Names) == 0 {
					names[name+".>"+embedded.Name] = true
				}
			}
		}
		if contract, isInterface := declared.Type.(*ast.InterfaceType); isInterface {
			for _, method := range contract.Methods.List {
				for _, methodName := range method.Names {
					names[name+"."+methodName.Name] = true
				}
			}
		}
	case *ast.ValueSpec:
		for _, name := range declared.Names {
			names[name.Name] = true
		}
	}
}

// A guide's Go snippets, in fenced blocks, are not whole programs and nothing compiles them
// (about 245 package names across the docs), and a method written on its pointer type,
// (*scene.Mesh).Method, was once read as scene.Mesh alone. Each name below is undeclared, and the
// guard's reading finds it, inline, in a fenced block and on a pointer type.
func TestEveryPackageNameInAGuidesCodeIsRead(test *testing.T) {
	page := "Inline, `scene.InlineMissing` (a control).\n\n" +
		"```go\nworld := scene.FencedMissing()\n```\n\n" +
		"Call `(*scene.Mesh).MethodMissing` on it.\n"
	reported := undeclaredNamesOn(page, declaredNamesByPackage(test))
	for _, missing := range []string{"scene.InlineMissing", "scene.FencedMissing", "scene.Mesh.MethodMissing"} {
		if !slices.Contains(reported, missing) {
			test.Errorf("a page naming %s, which scene does not declare, passes the guard", missing)
		}
	}
}

// Hunter q, round 267: TestEveryPackageNameTheGuidesWriteIsDeclared reads a name only when a
// package of the module has its folder's name, and lets any other through as another module's or
// the standard library's. A rename takes the old name out of that set: since loaders became gltf,
// a guide that still teaches `loaders.LoadModel` passes, where before the rename a misspelt
// `loaders.LoadModle` failed. S3's guides were rewritten by hand, and S4 does the same to
// frameloop and windowloop. A name a guide writes with a package's former name is told.
func TestAGuideThatWritesAPackagesFormerNameIsTold(test *testing.T) {
	declared := declaredNamesByPackage(test)
	for _, written := range []string{"`loaders.LoadModel(path)`", "`loaders.ReadScene`", "`loaders.FileNotRead`"} {
		if len(undeclaredNamesOn(written, declared)) == 0 {
			test.Errorf("a guide that writes %s passes, though no package of the module is named loaders", written)
		}
	}
}

// Hunter q, round 269: S9 moved android (with java and callmain) and browser into platform/ and
// sent openxr to go-meta-quest, but added none of their old paths to formerPackages. A guide that
// imports them, or runs a command on the old folder, passes every guard: the web guide still says
// `GOOS=js GOARCH=wasm go test ./browser ./backend/gles ./overlay`, which fails with "directory not
// found" since S9. Each of these is told.
func TestAGuideThatWritesAPlatformMovedInS9ByItsOldPathIsTold(test *testing.T) {
	pages := []string{
		"Import `github.com/akrck02/go-renderer/android` first.\n",
		"Import `github.com/akrck02/go-renderer/android/java` first.\n",
		"Import `github.com/akrck02/go-renderer/android/callmain` first.\n",
		"Import `github.com/akrck02/go-renderer/browser` first.\n",
		"Import `github.com/akrck02/go-renderer/openxr` first.\n",
		"- `GOOS=js GOARCH=wasm go test ./browser ./backend/gles ./overlay` runs the tests under Node.js\n",
	}
	for _, page := range pages {
		if len(formerPathsOn(page)) == 0 {
			test.Errorf("a guide that writes %q passes, though S9 moved that path", strings.TrimSpace(page))
		}
	}
}

// The README and CLAUDE.md are the first pages a newcomer and an assistant read, and they name
// packages and paths too: the guards read them with the guides.
func TestTheGuardsReadTheReadmeAndClaudeMd(test *testing.T) {
	pages := guidePages(test)
	for _, page := range []string{"README.md", "CLAUDE.md"} {
		if !slices.Contains(pages, page) {
			test.Errorf("the guards do not read %s", page)
		}
	}
}

// The migration page names every former path on purpose, so the guards leave it out, and it alone:
// every other page of docs/ that a person reads is still read.
func TestOnlyTheMigrationPageIsLeftOutOfTheGuides(test *testing.T) {
	read := guidePages(test)
	if _, err := os.Stat(migrationPage); err != nil {
		test.Fatalf("the migration page the guards leave out is not there: %v", err)
	}
	err := filepath.WalkDir("docs", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".md") || isGeneratedOrHistory(path) {
			return err
		}
		if isRead := slices.Contains(read, path); isRead == (path == migrationPage) {
			test.Errorf("%s: read by the guards is %v", path, isRead)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// The migration page's new names are what a program is told to write, so each must be declared.
// Its old names are not: those of a package no longer in the module (loaders, frameloop,
// windowloop), and camera's aliases, which went to viewpoint.
func TestEveryNewNameTheMigrationPageWritesIsDeclared(test *testing.T) {
	text, err := os.ReadFile(migrationPage)
	if err != nil {
		test.Fatal(err)
	}
	for _, missing := range undeclaredNamesOn(string(text), declaredNamesByPackage(test)) {
		if qualifier, _, _ := strings.Cut(missing, "."); !slices.Contains(oldQualifiers, qualifier) {
			test.Errorf("%s names %s, which the package does not declare", migrationPage, missing)
		}
	}
}

// typeMember is Type.Member written without its package (`Limits.SamplesAnySides`,
// `Shading.OpaqueInFog`), as the guides write a field or a method once its package is known.
var typeMember = regexp.MustCompile(`(?:^|[^./\w*])([A-Z]\w*)\.([A-Z]\w*)`)

// A guide names a field or a method by its type alone once the package is clear, and a member
// renamed in the code stays there as surely as a package's name does: the package's guard above
// reads only names written with their package. So a Type.Member a page writes in backticks, of a
// type the module declares, must be a member of that type in one of the packages declaring it.
func TestEveryTypesMemberTheGuidesWriteIsDeclared(test *testing.T) {
	declared := declaredNamesByPackage(test)
	for _, page := range guidePages(test) {
		text, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for _, span := range backticked.FindAllString(string(text), -1) {
			for _, found := range typeMember.FindAllStringSubmatch(span, -1) {
				if missing := memberIsMissing(declared, found[1], found[2]); missing {
					test.Errorf("%s names %s.%s, which no type %s of the module declares", page, found[1], found[2], found[1])
				}
			}
		}
	}
}

// memberIsMissing tells whether a type the module declares has, in none of its packages, a
// member of that name; a type the module does not declare is another's, and nothing is missing.
func memberIsMissing(declared map[string]map[string]bool, typeName, member string) bool {
	typeFound := false
	for _, names := range declared {
		if !names[typeName+"."] {
			continue
		}
		typeFound = true
		if names[typeName+"."+member] {
			return false
		}
	}
	return typeFound
}

// The member guard finds a member renamed away, a field and an interface's method that are
// there, and passes over a type the module does not declare.
func TestATypesMemberRenamedAwayIsFoundAndOneThereIsNot(test *testing.T) {
	declared := declaredNamesByPackage(test)
	for _, written := range [][2]string{{"Limits", "SamplesAnySides"}, {"Functions", "Limits"}, {"Duration", "Seconds"}} {
		if memberIsMissing(declared, written[0], written[1]) {
			test.Errorf("%s.%s, which is there or another module's, is reported missing", written[0], written[1])
		}
	}
	if !memberIsMissing(declared, "Limits", "RepeatsAnySides") {
		test.Error("Limits.RepeatsAnySides, a name Limits does not declare, passes the guard")
	}
}
