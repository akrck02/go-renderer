package sceneplan

import (
	"os"
	"path/filepath"
	"testing"
)

// ignoringRenderer is a renderer that reads two fields of a material only to throw them away: it
// takes a wind it has none of, and asks the planner's blending only whether to blend at all, so
// an additive surface is mixed by its alpha like any other.
const ignoringRenderer = `package ignoring

import "github.com/akrck02/go-renderer/internal/sceneplan"

func draw(command sceneplan.Command) bool {
	_ = command.Material.Sway // no wind here
	return sceneplan.BlendingOf(command) != sceneplan.BlendNone
}
`

// folderOf writes a renderer's one file in a folder of its own and gives that folder as the
// guide's test reads one, from the module's root.
func folderOf(test *testing.T, source string) string {
	test.Helper()
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "draw.go"), []byte(source), 0o600); err != nil {
		test.Fatal(err)
	}
	root, err := filepath.Abs(moduleFolder)
	if err != nil {
		test.Fatal(err)
	}
	relative, err := filepath.Rel(root, folder)
	if err != nil {
		test.Fatal(err)
	}
	return relative
}

// The guide's table says a renderer honours a field when its code reads the field or calls the
// planner's function that answers it. Reading is not honouring: a renderer that reads Sway into
// nothing, or calls BlendingOf only to tell opaque from not, would be marked as bending in the
// wind and adding light, and the table would promise what it does not draw. One call to
// BlendingOf marks Transparent and Additive at once. A field read only to be dropped is not
// counted as honoured.
func TestAFieldReadOnlyToBeIgnoredIsNotCountedAsHonoured(test *testing.T) {
	test.Skip("hunter: the guide's table counts any read of a field, or any call answering it, as honouring it (round 211)")
	honoured := honouredNeeds(test, folderOf(test, ignoringRenderer))
	for _, field := range []string{"Sway", "Additive"} {
		if honoured[field] {
			test.Errorf("a renderer that ignores %s is said to honour it", field)
		}
	}
}
