package loaders

import (
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// mappedFile is a file's name as the package comment lists it, whole: gltf_sky.go, not the
// sky.go inside it.
var mappedFile = regexp.MustCompile(`(?:^|[^\w.-])([a-z0-9_]+\.go)\b`)

// TestThePackageCommentNamesEveryFile asks only that each file's name appear somewhere in the
// comment, so a file whose name ends another's passes unmapped: renaming gltf_sky.go back to
// sky.go, or adding a memory.go beside gltf_memory.go, is let through, and the map then names
// a file that is gone. The map names each file whole, and only files that are there.
func TestThePackageMapNamesEachFileWholeAndNoFileThatIsGone(test *testing.T) {
	test.Skip("hunter: TestThePackageCommentNamesEveryFile matches names inside longer ones (round 196); this test passes on today's code")
	parsed, err := parser.ParseFile(token.NewFileSet(), "gltf.go", nil, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		test.Fatal(err)
	}
	var mapped []string
	for _, found := range mappedFile.FindAllStringSubmatch(parsed.Doc.Text(), -1) {
		mapped = append(mapped, found[1])
	}
	files := packageSourceFiles(test)
	for _, name := range files {
		if !slices.Contains(mapped, name) {
			test.Errorf("the package comment does not name %s", name)
		}
	}
	for _, name := range mapped {
		if !slices.Contains(files, name) {
			test.Errorf("the package comment names %s, which is not in the package", name)
		}
	}
}

// packageSourceFiles are the package's Go files, tests left out.
func packageSourceFiles(test *testing.T) []string {
	entries, err := os.ReadDir(".")
	if err != nil {
		test.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			names = append(names, name)
		}
	}
	return names
}
