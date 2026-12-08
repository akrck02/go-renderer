package nintendo3ds

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// Hunter q, round 267: TestTheOverlayMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo holds
// only the folders textFolders names, compared whole (overlay/internal/fontfiles, not what is
// under it), and TinyGo's reports in any other folder are let through. The overlay's move wrote
// the helpers it took along under overlay/internal/, but not overlay/lucide, which every 3DS
// program builds (its 2,000 icon names, looked up whenever an icon is drawn); and it kept
// internal/deadkeys, which only Android's key reading imports, so that entry matches nothing. A
// folder named but never built, or built but not named, is one the guard silently does not hold:
// textFolders names only folders a 3DS program builds, and every one of the overlay's tree it
// builds.
func TestTextFoldersAreTheOverlaysPackagesThe3DSProgramsBuild(test *testing.T) {
	test.Skip("hunter: textFolders leaves out overlay/lucide, which every 3DS program builds, and names internal/deadkeys, which none does (round 267)")
	built := modulePackagesThe3DSProgramsBuild(test)
	for _, folder := range textFolders {
		if !slices.Contains(built, folder) {
			test.Errorf("textFolders names %s, which no 3DS program builds", folder)
		}
	}
	for _, folder := range built {
		if (folder == "overlay" || strings.HasPrefix(folder, "overlay/")) && !slices.Contains(textFolders, folder) {
			test.Errorf("the 3DS programs build %s, which textFolders leaves out", folder)
		}
	}
}

// modulePackagesThe3DSProgramsBuild are the folders, from the module's root, of the module's
// packages that the 3DS programs build, as go list finds them for the 3DS's build.
func modulePackagesThe3DSProgramsBuild(test *testing.T) []string {
	const module = "github.com/akrck02/go-renderer/"
	arguments := []string{"list", "-e", "-tags", "nintendo3ds", "-deps", "-f", "{{.ImportPath}}"}
	for _, program := range threeDSPrograms(test) {
		arguments = append(arguments, "./"+program)
	}
	command := exec.Command("go", arguments...)
	command.Dir = moduleRoot
	command.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm", "CGO_ENABLED=0")
	output, err := command.Output()
	if err != nil {
		test.Fatalf("go list: %v", err)
	}
	var folders []string
	for line := range strings.Lines(string(output)) {
		if folder, ours := strings.CutPrefix(strings.TrimSpace(line), module); ours && !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	return folders
}
