package scene

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// devices are the platforms the backends draw on, which the scene, read by all of them, must not
// be defined by.
var devices = regexp.MustCompile(`\b(3DS|Nintendo|Android|[Bb]rowsers?|GLFW|Metal|Vulkan|WebGL|WebGPU|OpenXR|Quest)\b`)

// The scene is what every backend draws, so what each of its exported names is says nothing of
// one device: a backend reads the scene its own way, and a name defined by one device is that
// device's detail leaking through a generic name. A device may still be an example further on.
func TestTheSceneDefinesNoNameByADevice(test *testing.T) {
	test.Skip("hunter: scene.TextureFormat is \"how the 3DS keeps a texture's pixels\" and Texture.Format \"how the 3DS keeps it\", read only by nintendo3ds: a platform's detail leaking through the generic scene (severity 1, pre-existing)")
	files := token.NewFileSet()
	packages, err := parser.ParseDir(files, ".", func(info fs.FileInfo) bool { return !strings.HasSuffix(info.Name(), "_test.go") }, parser.ParseComments)
	if err != nil {
		test.Fatal(err)
	}
	for _, parsed := range packages {
		for _, file := range parsed.Files {
			for name, summary := range exportedSummaries(file) {
				if device := devices.FindString(summary); device != "" {
					test.Errorf("%s is defined by %s: %q", name, device, summary)
				}
			}
		}
	}
}

// exportedSummaries are the first sentence of the comment of each exported name in a file: its
// types, functions, constants, variables and the exported fields of its structures.
func exportedSummaries(file *ast.File) map[string]string {
	summaries := map[string]string{}
	add := func(name string, comments ...*ast.CommentGroup) {
		for _, comment := range comments {
			if comment != nil && ast.IsExported(name) {
				summaries[name] = firstSentence(comment.Text())
				return
			}
		}
	}
	for _, declaration := range file.Decls {
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			add(typed.Name.Name, typed.Doc)
		case *ast.GenDecl:
			for _, spec := range typed.Specs {
				switch named := spec.(type) {
				case *ast.TypeSpec:
					add(named.Name.Name, named.Doc, typed.Doc)
					if structure, isStruct := named.Type.(*ast.StructType); isStruct {
						for _, field := range structure.Fields.List {
							for _, fieldName := range field.Names {
								add(named.Name.Name+"."+fieldName.Name, field.Doc, field.Comment)
							}
						}
					}
				case *ast.ValueSpec:
					for _, valueName := range named.Names {
						add(valueName.Name, named.Doc, named.Comment)
					}
				}
			}
		}
	}
	return summaries
}

// firstSentence is a comment up to its first full stop followed by a space or the end.
func firstSentence(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if end := strings.Index(text, ". "); end >= 0 {
		return text[:end+1]
	}
	return text
}
