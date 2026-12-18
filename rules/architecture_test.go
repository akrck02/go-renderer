package rules

import (
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The rules of the floors (docs/4-guides/1-architecture.md, "The packages, in floors"), read from
// the real imports of every build a package has, as docs/4-guides/floors.py reads them.

const module = "github.com/akrck02/go-renderer"

// builds are the environments whose imports count, with their build tags: keep them as floors.py's.
var builds = []struct {
	environment []string
	tags        string
}{
	{[]string{"GOOS=linux"}, ""},
	{[]string{"GOOS=js", "GOARCH=wasm"}, ""},
	{[]string{"GOOS=android", "GOARCH=arm64", "CGO_ENABLED=1"}, ""},
	{[]string{"GOOS=darwin", "CGO_ENABLED=1"}, ""},
	{[]string{"GOOS=linux", "GOARCH=arm", "CGO_ENABLED=1"}, "nintendo3ds"},
	{[]string{"GOOS=linux"}, "ownfonts,ownicons"}, // the fonts and icons a program gives
	{[]string{"GOOS=linux"}, "smallfonts"},        // the small built-in fonts
}

// backendFolder holds the backends: what draws through one graphics interface, on any device that
// has it.
const backendFolder = "backend"

// backends are the backends a program picks from. sharedBackend, OpenGL ES, is the one the
// platforms draw through, so it is no peer of theirs.
var backends = []string{"backend/opengl", "backend/metal", "backend/software", "backend/vulkan", "backend/webgpu"}

const sharedBackend = "backend/gles"

// platformFolder holds the platforms: what runs a program on one kind of device, through its
// system's own window, events and services.
const platformFolder = "platform"

// platforms are the devices the renderer runs a program on, besides the desktop's window.
var platforms = []string{"platform/android", "platform/browser", "platform/nintendo3ds"}

// movedOut are the packages that left the module for a library of their own, with where they
// live now: they need only the module's public packages (docs/4-guides/1-architecture.md).
var movedOut = map[string]string{"openxr": "github.com/akrck02/go-meta-quest/openxr"}

// The backends and platforms: what draws, on which device. None of them imports another, nor a
// package inside another.
var backendsAndPlatforms = append(slices.Clone(backends), platforms...)

// The scene and what a program fills it with: they work in a test, on any device, so they import
// nothing that opens a window or draws.
var deviceFree = []string{"graphics", "scene", "gltf", "svg", "draw2d", "input", "viewpoint/camera", "viewpoint", "failure"}

// What opens a window or draws, which deviceFree packages never import.
var drawing = append(slices.Clone(backendsAndPlatforms), sharedBackend, "window", "window/desktop", "viewer")

// modulePackage is one package of the module, as every build sees it: the module's packages it
// imports, and those it depends on directly or not. A build a package is not made for (the desktop's
// OpenGL in a browser) still lists its imports, which is all the floors need.
type modulePackage struct {
	imports, dependencies map[string]bool
}

var (
	readPackages sync.Once
	packages     map[string]*modulePackage
	readProblem  error
)

// modulePackages reads the module's packages once, for every build, by their paths in the module.
func modulePackages(test *testing.T) map[string]*modulePackage {
	test.Helper()
	readPackages.Do(func() {
		packages = map[string]*modulePackage{}
		for _, build := range builds {
			if readProblem = readBuild(build.environment, build.tags); readProblem != nil {
				return
			}
		}
	})
	if readProblem != nil {
		test.Fatalf("go list: %v", readProblem)
	}
	return packages
}

// readBuild adds what one build's go list says of each package.
func readBuild(environment []string, tags string) error {
	// a folder of tests only (rules) is no package of code: it has no floor, no page, no API
	code := `{{if or .GoFiles .CgoFiles .IgnoredGoFiles}}`
	arguments := []string{"list", "-e", "-f", code + `{{.ImportPath}}|{{join .Imports " "}}|{{join .Deps " "}}{{end}}`}
	if tags != "" {
		arguments = append(arguments, "-tags="+tags)
	}
	command := exec.Command("go", append(arguments, "./...")...)
	command.Env = append(os.Environ(), environment...)
	output, err := command.Output()
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line == "" {
			continue // a folder of tests only
		}
		fields := strings.SplitN(line, "|", 3)
		found := packageNamed(nameInModule(fields[0]))
		addOurs(found.imports, fields[1])
		addOurs(found.dependencies, fields[2])
	}
	return nil
}

func packageNamed(name string) *modulePackage {
	if packages[name] == nil {
		packages[name] = &modulePackage{imports: map[string]bool{}, dependencies: map[string]bool{}}
	}
	return packages[name]
}

// addOurs adds the module's packages of a space-separated list of import paths.
func addOurs(set map[string]bool, paths string) {
	for _, path := range strings.Fields(paths) {
		if path == module || strings.HasPrefix(path, module+"/") {
			set[nameInModule(path)] = true
		}
	}
}

// nameInModule is a package's path inside the module; "." is the module's root command.
func nameInModule(path string) string {
	if path == module {
		return "."
	}
	return strings.TrimPrefix(path, module+"/")
}

// A newcomer looking for what draws opens one folder: every backend sits in backend/, and none at
// the root among the scene's packages, where a backend's name says nothing of what it is.
func TestEveryBackendSitsInTheBackendFolder(test *testing.T) {
	all := append(slices.Clone(backends), sharedBackend)
	for _, backend := range all {
		atTheRoot := strings.TrimPrefix(backend, backendFolder+"/")
		if _, err := os.Stat(atTheRoot); err == nil {
			test.Errorf("%s sits at the root: move it into %s/", atTheRoot, backendFolder)
		}
	}
	for name := range modulePackages(test) {
		if isInside(name, backendFolder) && !slices.ContainsFunc(all, func(backend string) bool { return isInside(name, backend) }) {
			test.Errorf("%s is in %s/ but not in backends, so the floors' rules skip it", name, backendFolder)
		}
	}
	for _, backend := range all {
		if modulePackages(test)[backend] == nil {
			test.Errorf("%s is in backends but holds no package", backend)
		}
	}
}

// A newcomer looking for what runs on a device opens one folder: every platform sits in
// platform/, and none at the root among the scene's packages.
func TestEveryPlatformSitsInThePlatformFolder(test *testing.T) {
	for _, platform := range platforms {
		atTheRoot := strings.TrimPrefix(platform, platformFolder+"/")
		if _, err := os.Stat(atTheRoot); err == nil {
			test.Errorf("%s sits at the root: move it into %s/", atTheRoot, platformFolder)
		}
		if modulePackages(test)[platform] == nil {
			test.Errorf("%s is in platforms but holds no package", platform)
		}
	}
	for name := range modulePackages(test) {
		if isInside(name, platformFolder) && !slices.ContainsFunc(platforms, func(platform string) bool { return isInside(name, platform) }) {
			test.Errorf("%s is in %s/ but not in platforms, so the floors' rules skip it", name, platformFolder)
		}
	}
}

// A package that moved to its own library is gone from here: a copy left behind would drift from
// the one its users import.
func TestNoPackageThatMovedOutIsStillHere(test *testing.T) {
	for folder, home := range movedOut {
		if _, err := os.Stat(folder); err == nil {
			test.Errorf("%s/ is still here: it lives in %s now", folder, home)
		}
	}
}

func TestNoBackendOrPlatformImportsAnother(test *testing.T) {
	all := modulePackages(test)
	for _, name := range backendsAndPlatforms {
		for _, other := range backendsAndPlatforms {
			for dependency := range all[name].dependencies {
				if other != name && isInside(dependency, other) {
					test.Errorf("%s imports %s, directly or not: backends and platforms share through the packages below them", name, dependency)
				}
			}
		}
	}
}

// isInternal tells whether a package sits in an internal folder, the module's own or a package's
// (platform/android/internal/keyreading): plain Go that serves the packages above it.
func isInternal(name string) bool {
	return strings.HasPrefix(name, "internal/") || strings.Contains(name, "/internal/")
}

// isInside tells whether a package is the given one or one inside its folder.
func isInside(name, folder string) bool {
	return name == folder || strings.HasPrefix(name, folder+"/")
}

func TestTheSceneAndWhatFillsItImportNothingThatDraws(test *testing.T) {
	all := modulePackages(test)
	for _, name := range deviceFree {
		for _, forbidden := range drawing {
			if all[name].dependencies[forbidden] {
				test.Errorf("%s imports %s, directly or not: it must work in a test, on any device", name, forbidden)
			}
		}
	}
}

func TestInternalPackagesImportOnlyTheSceneAndEachOther(test *testing.T) {
	for name, found := range modulePackages(test) {
		if !isInternal(name) {
			continue
		}
		for imported := range found.imports {
			if !isInternal(imported) && !slices.Contains(deviceFree, imported) {
				test.Errorf("%s imports %s: internal packages serve the packages above them", name, imported)
			}
		}
	}
}

// The diagram of floors in the architecture guide lists every package once, each above all it
// imports: run docs/4-guides/floors.py when this fails.
func TestTheFloorsDiagramHolds(test *testing.T) {
	floor, err := floorsInTheGuide()
	if err != nil {
		test.Fatal(err)
	}
	for name, found := range modulePackages(test) {
		at, listed := floor[name]
		if !listed {
			test.Errorf("%s is not in the diagram of floors", name)
			continue
		}
		for imported := range found.imports {
			if floor[imported] >= at {
				test.Errorf("%s (floor %d) imports %s (floor %d): it must sit above it", name, at, imported, floor[imported])
			}
		}
	}
}

// floorsInTheGuide reads the diagram of floors: each package's floor by its name.
func floorsInTheGuide() (map[string]int, error) {
	content, err := os.ReadFile("docs/4-guides/1-architecture.md")
	if err != nil {
		return nil, err
	}
	_, block, _ := strings.Cut(string(content), "<!-- floors: written by docs/4-guides/floors.py -->")
	block, _, _ = strings.Cut(block, "<!-- end of floors -->")
	floor := map[string]int{}
	current := -1
	for _, line := range strings.Split(block, "\n") {
		fields := strings.Fields(strings.ReplaceAll(line, "·", " "))
		if len(fields) == 0 || fields[0] == "```" {
			continue
		}
		if !strings.HasPrefix(line, " ") { // a floor's first line starts with its number
			current, err = strconv.Atoi(fields[0])
			if err != nil {
				return nil, err
			}
			fields = fields[1:]
		}
		for _, name := range fields {
			floor[name] = current
		}
	}
	return floor, nil
}
