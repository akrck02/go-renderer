package loaders

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// The package comment maps each file to the part of a glTF file it reads, so a newcomer finds
// where the sky or a mesh is read without opening every file. A file added or renamed without
// the map fails here, not in a reader's search.
func TestThePackageCommentNamesEveryFile(test *testing.T) {
	parsed, err := parser.ParseFile(token.NewFileSet(), "gltf.go", nil, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		test.Fatal(err)
	}
	comment := parsed.Doc.Text()
	entries, err := os.ReadDir(".")
	if err != nil {
		test.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if !strings.Contains(comment, name) {
			test.Errorf("the package comment in gltf.go does not name %s", name)
		}
	}
}
