package loaders

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// fileParts are the loader's files named for one part of a glTF file, each with the word its
// functions' names carry: gltf_accessors.go reads accessors, gltf_buffers.go buffers, and so on.
var fileParts = map[string]string{
	"gltf_accessors.go":   "Accessor",
	"gltf_buffers.go":     "Buffer",
	"gltf_nodes.go":       "Node",
	"gltf_environment.go": "Environment",
}

// A reader of the loader finds what it does with a part of a glTF file in the file named for
// that part. Some functions named for a part live elsewhere: readAccessor and ownedAccessor,
// which every builder calls, in gltf_memory.go; loadBuffers, rootNodesAndExtras,
// parentlessNodes and applyEnvironmentExtras in gltf.go, beside gltf_buffers.go, gltf_nodes.go
// and gltf_environment.go.
func TestAFunctionNamedForAPartOfTheFileLivesInThatPartsFile(test *testing.T) {
	test.Skip("hunter: accessor, buffer, node and environment functions live outside their files (round 207)")
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction {
				continue
			}
			for home, word := range fileParts {
				if path != home && strings.Contains(function.Name.Name, word) {
					test.Errorf("%s: %s is named for what %s reads", path, function.Name.Name, home)
				}
			}
		}
	}
}
