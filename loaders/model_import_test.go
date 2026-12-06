package loaders

import (
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// immediatePackage is the author's immediate-mode contract, which LoadModel returns a model of.
const immediatePackage = "github.com/akrck02/go-renderer/immediate"

// LoadModel is the only reason loaders imports the immediate-mode contract: the scene's loader
// knows nothing of it. Kept to one file, LoadModel can move to a package of its own, if its author
// wants it to, without the scene's loader changing.
func TestOnlyTheModelFileImportsTheImmediateContract(test *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		test.Fatal(err)
	}
	files := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "model.go" {
			continue
		}
		parsed, err := parser.ParseFile(files, name, nil, parser.ImportsOnly)
		if err != nil {
			test.Fatal(err)
		}
		for _, imported := range parsed.Imports {
			if path, _ := strconv.Unquote(imported.Path.Value); path == immediatePackage {
				test.Errorf("%s imports the immediate contract; only model.go, for LoadModel, may", name)
			}
		}
	}
}
