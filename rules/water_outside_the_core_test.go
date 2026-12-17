package rules

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// The sea, its tides, rivers and waterfalls are the water package's: the core draws any surface
// through pieces of its own (a material's shading, the ground's depth, nodes that follow the
// camera) and knows none of them by name (docs/proposals/7-water-outside-the-core.md). These
// guards keep it so: a name or a line of shader text that says water in the core is water
// creeping back in.

// coreFolders are the folders of the core: the scene, what plans and draws it, the platforms,
// the glTF reader, the viewer and the cameras.
var coreFolders = []string{"scene", "internal/sceneplan", "backend", "platform", "gltf", "viewer", "viewpoint"}

// coreExceptions are folders inside the core that are no part of it: the sample scenes are a
// program's, and may have a sea.
var coreExceptions = []string{"scene/sample"}

// waterWords are the words the core never writes, singular and plural.
var waterWords = []string{"water", "waters", "sea", "seas", "tide", "tides", "seabed", "seabeds", "waterfall", "waterfalls"}

// shaderExtensions are the files of shader and native text beside the Go files, read whole but
// for their comments.
var shaderExtensions = []string{".metal", ".pica", ".glsl", ".h", ".m", ".c"}

// shaderComment matches a comment of a shader or native file: C's two kinds and PICA's semicolon.
var shaderComment = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|;[^\n]*`)

// wordPart matches one word of a name or a text: a run of letters, a capital starting a new one.
var wordPart = regexp.MustCompile(`[A-Z]+[a-z]*|[a-z]+`)

func TestNoCorePackageNamesWaterSeaTideSeabedOrWaterfall(test *testing.T) {
	for _, path := range coreSources(test) {
		source, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		for _, word := range waterWordsIn(path, source) {
			test.Errorf("%s writes %q: water is the water package's, not the core's", path, word)
		}
	}
}

func TestTheCoreImportsNoWater(test *testing.T) {
	for name, found := range modulePackages(test) {
		if !isCore(name) {
			continue
		}
		for dependency := range found.dependencies {
			if isInside(dependency, "water") {
				test.Errorf("%s imports %s, directly or not: the core knows no water", name, dependency)
			}
		}
	}
}

// The guard reads words, not letters: "season" and "seasonal" are no sea, and a name that joins
// words ("seaSurface", "WATER_LEVEL") is split before it is read.
func TestTheWaterGuardReadsWholeWordsOnly(test *testing.T) {
	cases := map[string]bool{
		"season": false, "seasonal": false, "research": false, "tidy": false, "underwaterless": false,
		"seaSurface": true, "WATER_LEVEL": true, "shadeWaterfall": true, "SeabedMap": true, "tides": true,
	}
	for text, isWater := range cases {
		if found := len(waterWordsOfText(text)) > 0; found != isWater {
			test.Errorf("%q: read as water is %v, want %v", text, found, isWater)
		}
	}
}

// coreSources are the core's Go files and shader files, tests left out: a test may build a sea
// from the water package to prove the core draws it.
func coreSources(test *testing.T) []string {
	var paths []string
	for _, folder := range coreFolders {
		err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() && slices.Contains(coreExceptions, path) {
				return filepath.SkipDir
			}
			if !entry.IsDir() && isCoreSource(path) {
				paths = append(paths, path)
			}
			return nil
		})
		if err != nil {
			test.Fatal(err)
		}
	}
	return paths
}

// isCoreSource tells whether a file is code the guard reads: Go without its tests, or shader text.
func isCoreSource(path string) bool {
	if strings.HasSuffix(path, "_test.go") {
		return false
	}
	return filepath.Ext(path) == ".go" || slices.Contains(shaderExtensions, filepath.Ext(path))
}

// isCore tells whether a package, by its path in the module, is in the core.
func isCore(name string) bool {
	for _, exception := range coreExceptions {
		if isInside(name, exception) {
			return false
		}
	}
	return slices.ContainsFunc(coreFolders, func(folder string) bool { return isInside(name, folder) })
}

// waterWordsIn are the water words a file writes outside its comments: in a Go file its names and
// its strings (where the shaders are), in a shader file its text.
func waterWordsIn(path string, source []byte) []string {
	if filepath.Ext(path) != ".go" {
		return waterWordsOfText(shaderComment.ReplaceAllString(string(source), ""))
	}
	var found []string
	files := token.NewFileSet()
	var reader scanner.Scanner
	reader.Init(files.AddFile(path, -1, len(source)), source, nil, 0) // comments are skipped
	for {
		_, kind, literal := reader.Scan()
		if kind == token.EOF {
			return found
		}
		if kind == token.IDENT || kind == token.STRING || kind == token.CHAR {
			found = append(found, waterWordsOfText(literal)...)
		}
	}
}

// waterWordsOfText are the water words of a text, each name split into its words.
func waterWordsOfText(text string) []string {
	var found []string
	names := strings.FieldsFunc(text, func(letter rune) bool { return !unicode.IsLetter(letter) })
	for _, name := range names {
		for _, word := range wordPart.FindAllString(name, -1) {
			if slices.Contains(waterWords, strings.ToLower(word)) {
				found = append(found, word)
			}
		}
	}
	return found
}
