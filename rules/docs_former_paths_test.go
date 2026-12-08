package rules

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// formerPackages are the paths packages of the module had before the reorganisation of v0.5.0.
// A page that writes one teaches what is gone: a former path with a slash is told wherever it is
// written in backticks, a one-folder former path wherever it is written as a path of the module
// (formerFoldersOn), and a former name no package has any more is told in every package.Name
// (`loaders.LoadModel`). Error codes keep their old names, and are no package.Name. A step that
// moves or renames a package adds its old path here, one line each.
var formerPackages = []string{
	"loaders",
	"opengl/overlay",
	"opengl/overlay/lucide",
	"frameloop",
	"windowloop",
	"internal/etc1",
	"gles",
	"opengl",
	"metal",
	"software",
	"vulkan",
	"webgpu",
	"nintendo3ds",
}

// moduleFolders is what a page writes before the module's folders in a path of the module.
const moduleFolders = "go-renderer/"

// formerPath is a former package's path in backticks: alone, as an import path, or with a file.
var formerPath = regexp.MustCompile("`(?:github.com/akrck02/go-renderer/)?([a-z0-9/]+?)(?:/[a-z0-9_]+\\.go)?`")

// formerPathsOn are the former paths (formerPackages) a page writes: those with a slash in
// backticks, and the one-folder ones as formerFoldersOn finds them.
func formerPathsOn(page string) []string {
	var found []string
	for _, written := range formerPath.FindAllStringSubmatch(page, -1) {
		if strings.Contains(written[1], "/") && slices.Contains(formerPackages, written[1]) {
			found = append(found, written[1])
		}
	}
	return append(found, formerFoldersOn(page)...)
}

// formerFoldersOn are the one-folder former paths a page writes as a path of the module, anywhere
// on it: after the module (`github.com/akrck02/go-renderer/opengl`), after ./ (`go run ./gles`),
// or as a folder of the root (`nintendo3ds/`). A one-folder path is also the package's name, so
// alone (`opengl.FlatRenderer`, the nintendo3ds build tag) or under another folder
// (`backend/opengl`, another module's `go-3ds/nintendo3ds`) it is not told.
func formerFoldersOn(page string) []string {
	var found []string
	for _, former := range formerPackages {
		if strings.Contains(former, "/") {
			continue
		}
		written := regexp.MustCompile(`\b` + former + `\b`)
		for _, at := range written.FindAllStringIndex(page, -1) {
			before, after := page[:at[0]], page[at[1]:]
			if strings.HasSuffix(before, moduleFolders) || strings.HasSuffix(before, "./") ||
				strings.HasPrefix(after, "/") && isPathStart(before) {
				found = append(found, former)
			}
		}
	}
	return found
}

// isPathStart reports whether a path written right after this text starts there, at the root,
// rather than under another folder or inside a longer name.
func isPathStart(before string) bool {
	if before == "" {
		return true
	}
	last := before[len(before)-1]
	return !strings.ContainsRune("/.-_", rune(last)) && !('a' <= last && last <= 'z') &&
		!('A' <= last && last <= 'Z') && !('0' <= last && last <= '9')
}

// Hunter q, round 268: formerPackages says "a step that moves or renames a package adds its old
// path here", yet S7 (gles, opengl, metal, software, vulkan, webgpu into backend/) added none, and
// S8 (nintendo3ds into platform/) added only internal/etc1. Even listed, a one-folder former path
// would not be told: formerPathsOn keeps only paths with a slash, because a bare `opengl` may be
// the package's name. An import path is not a name, though: a guide that still tells the reader
// to import `github.com/akrck02/go-renderer/opengl` sends them to a package v0.5.0 no longer has,
// and every guard passes. The import path of each package these two steps moved is told.
func TestAGuideThatImportsAMovedBackendOrPlatformByItsOldPathIsTold(test *testing.T) {
	for _, old := range []string{"gles", "opengl", "metal", "software", "vulkan", "webgpu", "nintendo3ds"} {
		page := "Import `github.com/akrck02/go-renderer/" + old + "` first.\n"
		if len(formerPathsOn(page)) == 0 {
			test.Errorf("a guide that imports github.com/akrck02/go-renderer/%s, moved in v0.5.0, passes", old)
		}
	}
}

// The control: an import path a guide may write today, and one of S2's former paths, which the
// guard already tells.
func TestAGuideThatImportsAPackageWhereItIsNowPasses(test *testing.T) {
	if found := formerPathsOn("Import `github.com/akrck02/go-renderer/backend/opengl` first.\n"); len(found) != 0 {
		test.Errorf("backend/opengl, where the package is now, is told as former: %v", found)
	}
	if found := formerPathsOn("Import `github.com/akrck02/go-renderer/opengl/overlay` first.\n"); len(found) == 0 {
		test.Error("opengl/overlay, a former path, is not told")
	}
}

// A moved package keeps its name, so a guide may still write it: as a package (`opengl.FlatRenderer`),
// as a build tag or a CI job, where it is now, or in another module. None of these is told.
func TestAGuideMayStillNameAMovedPackageByItsName(test *testing.T) {
	page := "Call `opengl.FlatRenderer` on the nintendo3ds target, built with the `nintendo3ds` tag.\n" +
		"Import `github.com/akrck02/go-renderer/backend/gles`; its files are in `platform/nintendo3ds/`,\n" +
		"and Go for 3DS keeps go-3ds/nintendo3ds/ and a go-metal/ folder of its own.\n"
	if found := formerPathsOn(page); len(found) != 0 {
		test.Errorf("a guide that names moved packages by their names or new paths is told: %v", found)
	}
}

// S9 moved android (with android/java and android/callmain) and browser under platform/, and
// openxr left for Go for Meta Quest. A guide that still imports one by its old path, or runs
// `go test ./browser`, sends the reader to a package v0.5.0 no longer has.
func TestAGuideThatImportsAMovedPlatformByItsOldPathIsTold(test *testing.T) {
	for _, page := range []string{
		"Import `github.com/akrck02/go-renderer/android` first.\n",
		"Import `github.com/akrck02/go-renderer/openxr` first.\n",
		"The packaging tool reads `android/java`.\n",
		"Programs start through `github.com/akrck02/go-renderer/android/callmain`.\n",
		"Run `GOOS=js GOARCH=wasm go test ./browser` first.\n",
	} {
		if len(formerPathsOn(page)) == 0 {
			test.Errorf("a guide that writes %q, a path moved in v0.5.0, passes", page)
		}
	}
}
