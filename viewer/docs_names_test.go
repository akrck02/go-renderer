package viewer

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Hunter q, round 105: whether the names the guides and the tutorial give for the renderer's
// packages (opengl.Area, gles.NewSceneRenderer, input.KeyF11) are still in those packages, after
// thirty rounds of changes to the API. The reference pages are generated from the code, so they
// cannot fall behind; the guides are written by hand.

// documentedPackages are the folders of the packages the docs name, by the name they use.
var documentedPackages = map[string]string{
	"scene": "scene", "viewer": "viewer", "input": "input", "camera": "viewpoint/camera", "draw2d": "draw2d",
	"svg": "svg", "gltf": "gltf", "graphics": "graphics", "window": "window",
	"immediate": "immediate", "sample": "scene/sample", "opengl": "backend/opengl", "overlay": "overlay",
	"gles": "backend/gles", "browser": "browser", "android": "android", "desktop": "window/desktop",
	"lucide": "overlay/lucide", "failure": "failure",
	"metal": "backend/metal", "vulkan": "backend/vulkan", "software": "backend/software", "webgpu": "backend/webgpu",
	"openxr": "openxr", "nintendo3ds": "platform/nintendo3ds", "viewpoint": "viewpoint",
	"sceneplan": "internal/sceneplan", "handles": "internal/handles", "fitting": "internal/fitting",
	"shading": "internal/shading",
}

// exportedNames are the package-level names a folder's Go files declare, for every platform.
func exportedNames(test *testing.T, folder string) map[string]bool {
	test.Helper()
	files, err := filepath.Glob(filepath.Join("..", folder, "*.go"))
	if err != nil {
		test.Fatal(err)
	}
	names := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			switch declared := declaration.(type) {
			case *ast.FuncDecl:
				if declared.Recv == nil {
					names[declared.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range declared.Specs {
					switch named := spec.(type) {
					case *ast.TypeSpec:
						names[named.Name.Name] = true
					case *ast.ValueSpec:
						for _, name := range named.Names {
							names[name.Name] = true
						}
					}
				}
			}
		}
	}
	return names
}

// qualifiedName is a package's exported name as the docs write it: opengl.Area.
var qualifiedName = regexp.MustCompile(`\b([a-z0-9]+)\.([A-Z][A-Za-z0-9]*)`)

// Every package-level name the guides, the tutorial and Get started give for one of the
// renderer's packages, in their code and in their text, is declared in that package. A line about
// another module's package of the same name (Go UI's window) is left out.
func TestEveryNameTheGuidesGiveIsInItsPackage(test *testing.T) {
	pages, err := filepath.Glob(filepath.Join("..", "docs", "[234]-*", "*.md"))
	if err != nil {
		test.Fatal(err)
	}
	pages = append(pages, filepath.Join("..", "docs", "2-get-started.md"), filepath.Join("..", "README.md"),
		filepath.Join("..", "docs", "8-contributing.md"))
	declared := map[string]map[string]bool{}
	for _, page := range pages {
		if strings.Contains(page, "5-reference") {
			continue
		}
		text, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for number, line := range strings.Split(string(text), "\n") {
			if strings.Contains(line, "Go UI") {
				continue
			}
			for _, match := range qualifiedName.FindAllStringSubmatch(line, -1) {
				folder, known := documentedPackages[match[1]]
				if !known {
					continue
				}
				if declared[folder] == nil {
					declared[folder] = exportedNames(test, folder)
				}
				if !declared[folder][match[2]] {
					test.Errorf("%s:%d names %s.%s, which its package does not declare", page, number+1, match[1], match[2])
				}
			}
		}
	}
	if len(declared) < 5 {
		test.Errorf("the docs named only %d of the renderer's packages: the test reads nothing", len(declared))
	}
}
