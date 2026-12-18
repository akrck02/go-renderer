// Package rules holds the guards that check the whole module: its layout, its floors, its error
// codes, its comments, its docs and its CI. It has test files only, as nothing imports a rule.
// Each guard reads the module from its root, as a person standing there would.
package rules

import (
	"os"
	"testing"
)

// moduleRoot is the module's root, seen from this folder.
const moduleRoot = ".."

// TestMain runs the guards from the module's root, so a path in a guard reads as it does in the
// docs and in CI: "docs/8-contributing.md", not "../docs/8-contributing.md".
func TestMain(main *testing.M) {
	if err := os.Chdir(moduleRoot); err != nil {
		os.Stderr.WriteString("rules: cannot reach the module's root: " + err.Error() + "\n")
		os.Exit(1)
	}
	os.Exit(main.Run())
}
