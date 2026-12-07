package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The guides teach a package through its names (`nintendo3ds.CheckTexture`, `input.State.KeyAxis`),
// and a name renamed or taken out in the code stays in the prose: nothing builds the docs. This
// test reads every name a page writes in backticks as package.Name, or package.Type.Member, and
// asks that the package declare it. A package is found by its folder's name, and every file is
// read whatever its build constraints, so the 3DS and Android names count. A name written after a
// slash (`go-ui/window.Run`) is another module's, and is not read. The reference is generated from
// the code, and the proposals are history, so neither is read.

// packageName is package.Name, or package.Type.Member, as a page writes it in backticks.
var packageName = regexp.MustCompile(`(?:^|[^/\w])([a-z][a-z0-9]*)\.([A-Z]\w*)(?:\.([A-Z]\w*))?`)

// backticked is a span of code in Markdown.
var backticked = regexp.MustCompile("`[^`\n]+`")

func TestEveryPackageNameTheGuidesWriteIsDeclared(test *testing.T) {
	declared := declaredNamesByPackage(test)
	for _, page := range guidePages(test) {
		text, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for _, span := range backticked.FindAllString(string(text), -1) {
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
					test.Errorf("%s names %s.%s, which the package does not declare", page, found[1], written)
				}
			}
		}
	}
}

// guidePages are the Markdown pages people read, without the generated reference and the
// proposals.
func guidePages(test *testing.T) []string {
	var pages []string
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

// TestEveryPackageNameTheGuidesWriteIsDeclared reads names in spans of one backtick only, so a
// guide's Go snippet, in a fenced block, is not read: a guide's snippets that are not whole
// programs (about 245 package names across the docs) are compiled by nothing either, and a
// renamed name stays in them. A method written on its pointer type, (*scene.Mesh).Method, is read
// as scene.Mesh alone. Each name below is undeclared, and the guard's reading must find it.
func TestEveryPackageNameInAGuidesCodeIsRead(test *testing.T) {
	test.Skip("hunter: the docs guard reads neither fenced Go blocks nor the method of (*package.Type).Method (round 237)")
	declared := declaredNamesByPackage(test)
	page := "Inline, `scene.InlineMissing` (a control).\n\n" +
		"```go\nworld := scene.FencedMissing()\n```\n\n" +
		"Call `(*scene.Mesh).MethodMissing` on it.\n"
	reported := map[string]bool{}
	for _, span := range backticked.FindAllString(page, -1) {
		for _, found := range packageName.FindAllStringSubmatch(span, -1) {
			written := found[2]
			if found[3] != "" && declared[found[1]][found[2]+"."] {
				written = found[2] + "." + found[3]
			}
			if !declared[found[1]][written] {
				reported[found[1]+"."+written] = true
			}
		}
	}
	for _, missing := range []string{"scene.InlineMissing", "scene.FencedMissing", "scene.Mesh.MethodMissing"} {
		if !reported[missing] {
			test.Errorf("a page naming %s, which scene does not declare, passes the guard", missing)
		}
	}
}
