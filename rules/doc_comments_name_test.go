package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// The guidelines ask that every public name have a comment that starts with the name: go doc and
// the reference show the comment beside the name, and a reader who searches for the name finds the
// sentence that explains it. A name made public later (a method moved to a package of its own)
// keeps its old lower-case comment unless something checks it, so this test reads every exported
// type, function and method of an exported type in the module's packages, and asks that a comment,
// where there is one, begin with the name (or "A", "An" or "The" and then the name).
func TestEveryPublicNamesCommentStartsWithItsName(test *testing.T) {
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		for _, wrong := range commentsNotStartingWithTheirName(test, path) {
			test.Errorf("%s: the comment of %s does not start with its name", path, wrong)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// commentsNotStartingWithTheirName is the exported names of one file whose comment does not
// start with the name; a command's file (package main) has no public names and gives none.
func commentsNotStartingWithTheirName(test *testing.T, path string) []string {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	if err != nil {
		test.Fatal(err)
	}
	if file.Name.Name == "main" {
		return nil
	}
	var wrong []string
	for _, declaration := range file.Decls {
		for name, comment := range publicComments(declaration) {
			if comment != nil && !commentStartsWith(comment.Text(), name) {
				wrong = append(wrong, name)
			}
		}
	}
	return wrong
}

// publicComments is each exported type, function or method of an exported type a declaration
// holds, with its comment (nil when it has none).
func publicComments(declaration ast.Decl) map[string]*ast.CommentGroup {
	comments := map[string]*ast.CommentGroup{}
	switch declared := declaration.(type) {
	case *ast.FuncDecl:
		if ast.IsExported(declared.Name.Name) && (declared.Recv == nil || ast.IsExported(receiverType(declared.Recv))) {
			comments[declared.Name.Name] = declared.Doc
		}
	case *ast.GenDecl:
		if declared.Tok != token.TYPE {
			return comments
		}
		for _, spec := range declared.Specs {
			typeSpec := spec.(*ast.TypeSpec)
			comment := typeSpec.Doc
			if comment == nil && len(declared.Specs) == 1 {
				comment = declared.Doc
			}
			if ast.IsExported(typeSpec.Name.Name) {
				comments[typeSpec.Name.Name] = comment
			}
		}
	}
	return comments
}

// receiverType is the name of the type a method belongs to, without its pointer or type
// parameters.
func receiverType(receiver *ast.FieldList) string {
	expression := receiver.List[0].Type
	if pointer, isPointer := expression.(*ast.StarExpr); isPointer {
		expression = pointer.X
	}
	switch named := expression.(type) {
	case *ast.IndexExpr:
		expression = named.X
	case *ast.IndexListExpr:
		expression = named.X
	}
	if identifier, isIdentifier := expression.(*ast.Ident); isIdentifier {
		return identifier.Name
	}
	return ""
}

// commentStartsWith tells whether a comment begins with a name as a whole word, or with "A", "An"
// or "The" and then the name, or marks the name deprecated.
func commentStartsWith(comment, name string) bool {
	if strings.HasPrefix(comment, "Deprecated:") {
		return true
	}
	for _, article := range []string{"", "A ", "An ", "The "} {
		rest, found := strings.CutPrefix(comment, article+name)
		if !found {
			continue
		}
		next, _ := utf8.DecodeRuneInString(rest)
		if rest == "" || !unicode.IsLetter(next) && !unicode.IsDigit(next) {
			return true
		}
	}
	return false
}

// TestEveryPublicNameHasAComment holds the other half of the rule: the test above reads a
// comment only where there is one, and constants and variables not at all, so a public name with
// no comment (a method beside its twin under one comment, an enumeration's values) passes it.
// A value in a group may lean on the group's comment, as an enumeration's often do.
func TestEveryPublicNameHasAComment(test *testing.T) {
	for _, path := range moduleSources(test) {
		if isAuthors(path) {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			test.Fatal(err)
		}
		if file.Name.Name == "main" {
			continue
		}
		for _, name := range uncommentedPublicNames(file) {
			test.Errorf("%s: %s is public and has no comment", path, name)
		}
	}
}

// uncommentedPublicNames are a file's exported functions, methods of exported types, types,
// constants and variables that have no comment of their own nor one over their group.
func uncommentedPublicNames(file *ast.File) []string {
	var names []string
	for _, declaration := range file.Decls {
		switch declared := declaration.(type) {
		case *ast.FuncDecl:
			isPublic := ast.IsExported(declared.Name.Name) &&
				(declared.Recv == nil || ast.IsExported(receiverType(declared.Recv)))
			if isPublic && declared.Doc == nil {
				names = append(names, declared.Name.Name)
			}
		case *ast.GenDecl:
			if declared.Doc != nil {
				continue // the declaration's comment covers it, or every value of its group
			}
			names = append(names, uncommentedSpecs(declared.Specs)...)
		}
	}
	return names
}

// uncommentedSpecs are the exported names of a declaration's types, constants and variables that
// have no comment above them or at the end of their line.
func uncommentedSpecs(specs []ast.Spec) []string {
	var names []string
	for _, spec := range specs {
		switch declared := spec.(type) {
		case *ast.TypeSpec:
			if ast.IsExported(declared.Name.Name) && declared.Doc == nil && declared.Comment == nil {
				names = append(names, declared.Name.Name)
			}
		case *ast.ValueSpec:
			if declared.Doc != nil || declared.Comment != nil {
				continue
			}
			for _, name := range declared.Names {
				if ast.IsExported(name.Name) {
					names = append(names, name.Name)
				}
			}
		}
	}
	return names
}
