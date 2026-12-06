package scene

import (
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// mappedFile is a file's name as the package comment lists it, whole: builtin_textures.go, not the
// textures.go inside it.
var mappedFile = regexp.MustCompile(`(?:^|[^\w.-])([a-z0-9_]+\.go)\b`)

// TestThePackageCommentNamesEveryFile asks only that each file's name appear somewhere in the
// comment, so a file whose name ends another's passes unmapped: a textures.go beside
// builtin_textures.go, or a placed.go beside ground_placed.go, is let through, and a map naming
// a file that is gone passes too. The map names each file whole, and only files that are there.
func TestThePackageMapNamesEachFileWholeAndNoFileThatIsGone(test *testing.T) {
	test.Skip("hunter: scene's TestThePackageCommentNamesEveryFile matches names inside longer ones, as loaders' did (round 200); this test passes on today's code")
	parsed, err := parser.ParseFile(token.NewFileSet(), "scene.go", nil, parser.PackageClauseOnly|parser.ParseComments)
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
