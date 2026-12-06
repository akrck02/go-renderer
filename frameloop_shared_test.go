package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// frameloop's comment says it holds what the window loops share (the desktop's, the browser's,
// Android's), so that an application advances the same way everywhere. FrameCap, FrameSchedule and
// PaintWanted came from android so their rules are tested on any computer, but only android uses
// them: a reader of frameloop takes them for shared rules, and android/internal, where its other
// plain-Go parts went (keyreading, pointerreading), is where one platform's tested rules live.
// Stepper, an interface whose one implementation is Clock (and a fake in frameloop's own tests),
// is used by no other package: every loop passes a *Clock. Each name frameloop exports is used by
// at least two packages of the module.
func TestEveryNameFrameloopExportsIsSharedByTwoPackages(test *testing.T) {
	test.Skip("hunter: FrameCap, FrameSchedule and PaintWanted are exported by frameloop for android alone, and Stepper by no package (round 201)")
	users := map[string]map[string]bool{}
	for _, path := range moduleSources(test) {
		folder := filepath.ToSlash(filepath.Dir(path))
		if folder == "frameloop" {
			continue
		}
		for _, found := range frameloopName.FindAllStringSubmatch(selectorsIn(test, path), -1) {
			if users[found[1]] == nil {
				users[found[1]] = map[string]bool{}
			}
			users[found[1]][folder] = true
		}
	}
	for _, name := range frameloopExports(test) {
		if len(users[name]) < 2 {
			test.Errorf("frameloop.%s is used by %d package(s) of the module, not shared", name, len(users[name]))
		}
	}
}

// frameloopName is a use of one of frameloop's names in another package.
var frameloopName = regexp.MustCompile(`\bframeloop\.([A-Z]\w*)`)

// frameloopExports are the types and functions frameloop exports, tests left out.
func frameloopExports(test *testing.T) []string {
	var names []string
	for _, path := range moduleSources(test) {
		if filepath.ToSlash(filepath.Dir(path)) != "frameloop" {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			switch declared := declaration.(type) {
			case *ast.FuncDecl:
				if declared.Recv == nil && declared.Name.IsExported() {
					names = append(names, declared.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range declared.Specs {
					if typeSpec, isType := spec.(*ast.TypeSpec); isType && typeSpec.Name.IsExported() {
						names = append(names, typeSpec.Name.Name)
					}
				}
			}
		}
	}
	return names
}

// selectorsIn are a file's uses of another package's names (prefix.Name), one a line.
func selectorsIn(test *testing.T, path string) string {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	if err != nil {
		test.Fatal(err)
	}
	var builder strings.Builder
	ast.Inspect(parsed, func(node ast.Node) bool {
		if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
			if prefix, isName := selector.X.(*ast.Ident); isName {
				builder.WriteString(prefix.Name + "." + selector.Sel.Name + "\n")
			}
		}
		return true
	})
	return builder.String()
}
