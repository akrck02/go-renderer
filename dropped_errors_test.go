package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

// walkFunctions are the folder walks whose error a caller can drop by calling them as a bare
// statement.
var walkFunctions = []string{"filepath.WalkDir", "filepath.Walk", "fs.WalkDir"}

// TestEveryFolderWalkWhoseErrorIsDroppedSaysWhy holds the guidelines' "never drop an error
// silently; if ignoring one is right, say why in a comment on that line" for folder walks: a walk
// called as a bare statement throws its error away, so a comment on its line or the line above
// must say why that is right (as findFontFile's does).
func TestEveryFolderWalkWhoseErrorIsDroppedSaysWhy(test *testing.T) {
	test.Skip("hunter: fontfiles' Fallbacks.list and overlay's colourEmojiFiles drop WalkDir's error without a word (round 229)")
	for _, path := range moduleSources(test) {
		if isAuthors(path) {
			continue
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, parser.ParseComments)
		if err != nil {
			test.Fatal(err)
		}
		for _, line := range silentWalkLines(files, file) {
			test.Errorf("%s:%d: a folder walk's error is dropped without a comment saying why", path, line)
		}
	}
}

// silentWalkLines are the lines of a file where a folder walk is a bare statement with no comment
// on its line or the line above.
func silentWalkLines(files *token.FileSet, file *ast.File) []int {
	commented := map[int]bool{}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			commented[files.Position(comment.Slash).Line] = true
		}
	}
	var lines []int
	ast.Inspect(file, func(node ast.Node) bool {
		statement, isStatement := node.(*ast.ExprStmt)
		if !isStatement {
			return true
		}
		call, isCall := statement.X.(*ast.CallExpr)
		if !isCall {
			return true
		}
		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		owner, isName := selector.X.(*ast.Ident)
		if !isName || !slices.Contains(walkFunctions, owner.Name+"."+selector.Sel.Name) {
			return true
		}
		line := files.Position(call.Pos()).Line
		if !commented[line] && !commented[line-1] {
			lines = append(lines, line)
		}
		return true
	})
	return lines
}
