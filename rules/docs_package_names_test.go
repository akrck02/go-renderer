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
// package.Type.Member or (*package.Type).Member, and asks that the package declare it. A package is found by its folder's name, and every file is
// read whatever its build constraints, so the 3DS and Android names count. A name written after a
// slash (`go-ui/window.Run`) is another module's, and is not read. The reference is generated from
// the code, and the proposals are history, so neither is read.

// packageName is package.Name, package.Type.Member, or the method expression
// (*package.Type).Member, as a page writes it.
var packageName = regexp.MustCompile(`(?:^|[^/\w])([a-z][a-z0-9]*)\.([A-Z]\w*)(?:\)?\.([A-Z]\w*))?`)

// backticked is a span of code in Markdown.
var backticked = regexp.MustCompile("`[^`\n]+`")

// fencedGo is a fenced block of Go in Markdown, its code in the group.
var fencedGo = regexp.MustCompile("(?s)```go\n(.*?)```")

// formerPackages are the paths packages of the module had before the reorganisation of v0.5.0.
// A page that writes one teaches what is gone: a former path with a slash is told wherever it is
// written in backticks, a one-folder former path wherever it is written as a path of the module
// (formerFoldersOn), and a former name no package has any more is told in every package.Name
// (`loaders.LoadModel`). Error codes keep their old names, and are no package.Name. A step that
// moves or renames a package adds its old path here, one line each.
var formerPackages = []string{
	"loaders",
	"opengl/overlay",
	"opengl/overlay/lucide",
	"frameloop",
	"windowloop",
	"internal/etc1",
	"gles",
	"opengl",
	"metal",
	"software",
	"vulkan",
	"webgpu",
	"nintendo3ds",
}

// moduleFolders is what a page writes before the module's folders in a path of the module.
const moduleFolders = "go-renderer/"

// formerPath is a former package's path in backticks: alone, as an import path, or with a file.
var formerPath = regexp.MustCompile("`(?:github.com/akrck02/go-renderer/)?([a-z0-9/]+?)(?:/[a-z0-9_]+\\.go)?`")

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

// formerPathsOn are the former paths (formerPackages) a page writes: those with a slash in
// backticks, and the one-folder ones as formerFoldersOn finds them.
func formerPathsOn(page string) []string {
	var found []string
	for _, written := range formerPath.FindAllStringSubmatch(page, -1) {
		if strings.Contains(written[1], "/") && slices.Contains(formerPackages, written[1]) {
			found = append(found, written[1])
		}
	}
	return append(found, formerFoldersOn(page)...)
}

// formerFoldersOn are the one-folder former paths a page writes as a path of the module, anywhere
// on it: after the module (`github.com/akrck02/go-renderer/opengl`), after ./ (`go run ./gles`),
// or as a folder of the root (`nintendo3ds/`). A one-folder path is also the package's name, so
// alone (`opengl.FlatRenderer`, the nintendo3ds build tag) or under another folder
// (`backend/opengl`, another module's `go-3ds/nintendo3ds`) it is not told.
func formerFoldersOn(page string) []string {
	var found []string
	for _, former := range formerPackages {
		if strings.Contains(former, "/") {
			continue
		}
		written := regexp.MustCompile(`\b` + former + `\b`)
		for _, at := range written.FindAllStringIndex(page, -1) {
			before, after := page[:at[0]], page[at[1]:]
			if strings.HasSuffix(before, moduleFolders) || strings.HasSuffix(before, "./") ||
				strings.HasPrefix(after, "/") && isPathStart(before) {
				found = append(found, former)
			}
		}
	}
	return found
}

// isPathStart reports whether a path written right after this text starts there, at the root,
// rather than under another folder or inside a longer name.
func isPathStart(before string) bool {
	if before == "" {
		return true
	}
	last := before[len(before)-1]
	return !strings.ContainsRune("/.-_", rune(last)) && !('a' <= last && last <= 'z') &&
		!('A' <= last && last <= 'Z') && !('0' <= last && last <= '9')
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

// guidePages are the Markdown pages people read, the README and CLAUDE.md among them, without
// the generated reference and the proposals.
func guidePages(test *testing.T) []string {
	pages := []string{"README.md", "CLAUDE.md"}
	err := filepath.WalkDir("docs", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (path == filepath.Join("docs", "5-reference") || path == filepath.Join("docs", "proposals")) {
			return filepath.SkipDir
		}
		if strings.HasSuffix(path, ".md") {
			pages = append(pages, path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return pages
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

// addExportedSpecNames adds a type's, constant's or variable's names, and a struct's fields.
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

// Hunter q, round 268: formerPackages says "a step that moves or renames a package adds its old
// path here", yet S7 (gles, opengl, metal, software, vulkan, webgpu into backend/) added none, and
// S8 (nintendo3ds into platform/) added only internal/etc1. Even listed, a one-folder former path
// would not be told: formerPathsOn keeps only paths with a slash, because a bare `opengl` may be
// the package's name. An import path is not a name, though: a guide that still tells the reader
// to import `github.com/akrck02/go-renderer/opengl` sends them to a package v0.5.0 no longer has,
// and every guard passes. The import path of each package these two steps moved is told.
func TestAGuideThatImportsAMovedBackendOrPlatformByItsOldPathIsTold(test *testing.T) {
	for _, old := range []string{"gles", "opengl", "metal", "software", "vulkan", "webgpu", "nintendo3ds"} {
		page := "Import `github.com/akrck02/go-renderer/" + old + "` first.\n"
		if len(formerPathsOn(page)) == 0 {
			test.Errorf("a guide that imports github.com/akrck02/go-renderer/%s, moved in v0.5.0, passes", old)
		}
	}
}

// The control: an import path a guide may write today, and one of S2's former paths, which the
// guard already tells.
func TestAGuideThatImportsAPackageWhereItIsNowPasses(test *testing.T) {
	if found := formerPathsOn("Import `github.com/akrck02/go-renderer/backend/opengl` first.\n"); len(found) != 0 {
		test.Errorf("backend/opengl, where the package is now, is told as former: %v", found)
	}
	if found := formerPathsOn("Import `github.com/akrck02/go-renderer/opengl/overlay` first.\n"); len(found) == 0 {
		test.Error("opengl/overlay, a former path, is not told")
	}
}

// A moved package keeps its name, so a guide may still write it: as a package (`opengl.FlatRenderer`),
// as a build tag or a CI job, where it is now, or in another module. None of these is told.
func TestAGuideMayStillNameAMovedPackageByItsName(test *testing.T) {
	page := "Call `opengl.FlatRenderer` on the nintendo3ds target, built with the `nintendo3ds` tag.\n" +
		"Import `github.com/akrck02/go-renderer/backend/gles`; its files are in `platform/nintendo3ds/`,\n" +
		"and Go for 3DS keeps go-3ds/nintendo3ds/ and a go-metal/ folder of its own.\n"
	if found := formerPathsOn(page); len(found) != 0 {
		test.Errorf("a guide that names moved packages by their names or new paths is told: %v", found)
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
