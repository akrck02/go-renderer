package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// window's comment says it holds what every window loop shares (the desktop's, the browser's,
// Android's), so that an application advances the same way everywhere. FrameCap, FrameSchedule and
// PaintWanted came from android so their rules are tested on any computer, but only android used
// them: a reader of the shared loop takes them for shared rules, and android/internal, where its
// other plain-Go parts went (keyreading, pointerreading), is where one platform's tested rules
// live. Stepper, an interface whose one implementation was Clock, was used by no other package:
// every loop passes a *Clock. Each name window's loop exports is used by at least two other
// packages of the module.
func TestEveryNameTheWindowLoopExportsIsSharedByTwoPackages(test *testing.T) {
	users := map[string]map[string]bool{}
	for _, path := range moduleSources(test) {
		folder := filepath.ToSlash(filepath.Dir(path))
		if folder == "window" {
			continue
		}
		for _, found := range windowName.FindAllStringSubmatch(selectorsIn(test, path), -1) {
			if users[found[1]] == nil {
				users[found[1]] = map[string]bool{}
			}
			users[found[1]][folder] = true
		}
	}
	for _, name := range windowLoopExports(test) {
		if len(users[name]) < 2 {
			test.Errorf("window.%s is used by %d package(s) of the module, not shared", name, len(users[name]))
		}
	}
}

// windowName is a use of one of window's names in another package.
var windowName = regexp.MustCompile(`\bwindow\.([A-Z]\w*)`)

// windowLoopFiles are window's files that hold the loop every platform shares. The rest of the
// package (Application, Options, Callbacks, Backend, Kind) is what a program describes, which
// programs use and loops need not share.
var windowLoopFiles = []string{"window/clock.go", "window/paint.go", "window/settle.go"}

// windowLoopExports are the types and functions window's loop files export.
func windowLoopExports(test *testing.T) []string {
	var names []string
	for _, path := range moduleSources(test) {
		if !slices.Contains(windowLoopFiles, filepath.ToSlash(path)) {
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
	if len(names) == 0 {
		test.Fatalf("none of %v exports a name: the loop's files moved", windowLoopFiles)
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
