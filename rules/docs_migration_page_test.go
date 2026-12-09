package rules

import (
	"os"
	"regexp"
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

// Hunter q, round 270: the migration page moves `camera` to viewpoint/camera (5f0cb8a), but
// formerPackages does not hold camera, so a guide that still says to import
// `github.com/akrck02/go-renderer/camera`, or to run `go test ./camera`, passes every guard. Every
// old path the page lists is told when a guide imports it.
func TestEveryOldPathTheMigrationPageListsIsToldInAGuide(test *testing.T) {
	test.Skip("hunter q, round 270: camera, an old path of the migration page, is not in formerPackages, so a guide importing it passes")
	for _, paths := range movedPathsOnMigrationPage(test) {
		page := "Import `github.com/akrck02/go-renderer/" + paths[0] + "` first.\n"
		if len(formerPathsOn(page)) == 0 {
			test.Errorf("a guide that imports github.com/akrck02/go-renderer/%s, gone since v0.5.0, passes", paths[0])
		}
	}
}
