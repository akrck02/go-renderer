package rules

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The migration page is left out of every guard that reads the guides (guidePages), so the paths
// in its table of new paths are read by nothing: a mistyped new path, or an old one the page lists
// but the guards do not know, passes. These tests read that table.

// movedPath is a row of the migration page's table of new paths that moves a folder of this module
// to another: the old path and the new one, each the first span in backticks of its column.
var movedPath = regexp.MustCompile("(?m)^\\| `([a-z0-9/]+)`[^|]*\\| `([a-z0-9/]+)` \\|$")

// movedPathsOnMigrationPage are the old and new paths of the migration page's table of new paths,
// the rows that leave the module (openxr) and the root's program left out.
func movedPathsOnMigrationPage(test *testing.T) [][2]string {
	text, err := os.ReadFile(migrationPage)
	if err != nil {
		test.Fatal(err)
	}
	var moved [][2]string
	for _, row := range movedPath.FindAllStringSubmatch(string(text), -1) {
		moved = append(moved, [2]string{row[1], row[2]})
	}
	if len(moved) < 15 {
		test.Fatalf("the migration page's table gives %d moved paths, fewer than the reorganisation moved", len(moved))
	}
	return moved
}

// A program is told to write each new path, so each is a folder of the module, and each old path
// is gone from it.
func TestEveryPathTheMigrationPageMovesIsGoneAndItsNewOneIsThere(test *testing.T) {
	for _, paths := range movedPathsOnMigrationPage(test) {
		old, now := paths[0], paths[1]
		if info, err := os.Stat(now); err != nil || !info.IsDir() {
			test.Errorf("the migration page moves %s to %s, which is not a folder of the module", old, now)
		}
		if _, err := os.Stat(old); err == nil {
			test.Errorf("the migration page moves %s to %s, yet %s is still there", old, now, old)
		}
	}
}

// Every old path the migration page lists is told when a guide imports it: a guide that still
// imports `github.com/akrck02/go-renderer/camera` (hunter q, round 270) sends the reader to a
// folder v0.5.0 no longer has.
func TestEveryOldPathTheMigrationPageListsIsToldInAGuide(test *testing.T) {
	for _, paths := range movedPathsOnMigrationPage(test) {
		page := "Import `github.com/akrck02/go-renderer/" + paths[0] + "` first.\n"
		if len(formerPathsOn(page)) == 0 {
			test.Errorf("a guide that imports github.com/akrck02/go-renderer/%s, gone since v0.5.0, passes", paths[0])
		}
	}
}

// goDirective is the go line of a go.mod: the least Go a module that requires this one builds with.
var goDirective = regexp.MustCompile(`(?m)^go ([0-9.]+)$`)

// rootGoVersion is the go version the repository's go.mod asks for: a module a test makes asks for
// the same, as go mod tidy would raise a lower one to it.
func rootGoVersion(test *testing.T, repository string) string {
	test.Helper()
	module, err := os.ReadFile(filepath.Join(repository, "go.mod"))
	if err != nil {
		test.Fatal(err)
	}
	found := goDirective.FindSubmatch(module)
	if found == nil {
		test.Fatal("the repository's go.mod has no go line")
	}
	return string(found[1])
}

// The migration page tells a program which Go v0.5.0 needs, which go get then writes into the
// program's go.mod; a go.mod that asks for a newer Go than the page says (hunter q, round 273)
// stops a program the page told it would build.
func TestTheMigrationPageNamesTheGoTheModuleAsksFor(test *testing.T) {
	version := rootGoVersion(test, ".")
	page, err := os.ReadFile(migrationPage)
	if err != nil {
		test.Fatal(err)
	}
	if want := "v0.5.0 asks for Go " + version + "."; !strings.Contains(string(page), want) {
		test.Errorf("%s does not say %q, the go line of go.mod", migrationPage, want)
	}
}
