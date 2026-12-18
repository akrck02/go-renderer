package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Hunter q, round 362: the guides' whole programs are built (guidePrograms), but most of a
// guide's code is a snippet: a few lines a reader pastes into a program of their own. Nothing
// built those, so a method renamed in the code (SetSpan, an error's code) stayed on the page.
// These tests build every snippet of the guides, each in a function of its own whose parameters
// are the names the page says it already has, and run the ones that print to compare what they
// print with the comment the page writes beside it.

// snippetNames are, by guide, the names its snippets use without declaring them, as Go
// parameters: what the page says the reader's program already has.
var snippetNames = map[string]string{
	"10-scenes-in-areas.md":    "app *window.Application, renderer *opengl.SceneRenderer, world *scene.Scene, view, radar viewpoint.Lens",
	"12-textures-on-meshes.md": "square *scene.Mesh, file io.Reader",
	"13-svg-icons.md":          "list *draw2d.List",
	"14-headsets.md": "ground camera.GroundFunc, state *input.State, seconds float64, head graphics.Pose, rig viewpoint.Rig, " +
		"eyePoses []graphics.Pose, eyeFields []graphics.FieldOfView, eyeFramebuffers []gles.Framebuffer, eyeWidth, eyeHeight int, " +
		"renderer *gles.SceneRenderer, world *scene.Scene",
	"19-drawing-over-the-view.md": "world *scene.Scene, drawing *draw2d.List, room, signGlow *draw2d.Image",
	"2-viewer.md":                 "world *scene.Scene, options viewer.Options, placeSomething func(*scene.Scene, graphics.Vector)",
	"3-overlay.md":                "world *scene.Scene, lighthouseNode *scene.Node",
	"4-gltf-extras.md":            "lavaShading *scene.Shading",
}

// snippetsLeftOut are the guides whose snippets name a package that builds only with another
// system's C compiler (Android's NDK), which a machine running the rules need not have.
var snippetsLeftOut = []string{"22-android-notifications-access-and-files.md"}

// snippetImports are the import paths of the packages a snippet may name, by the name it uses.
var snippetImports = map[string]string{
	"fmt": "fmt", "io": "io", "log": "log", "os": "os", "slog": "log/slog", "color": "image/color",
	"water": "github.com/akrck02/go-renderer/water", "waterfile": "github.com/akrck02/go-renderer/water/waterfile",
}

// guideSnippet is one Go block of a guide that is not a whole program.
type guideSnippet struct {
	page  string // the guide's file name
	index int    // its place among the page's Go blocks, from 1
	code  string
}

// guideSnippets are the guides' Go blocks that are neither a whole program (built with the
// tutorial) nor a declaration to read (a type, a function's signature).
func guideSnippets(test *testing.T) []guideSnippet {
	test.Helper()
	pages, err := filepath.Glob("docs/4-guides/*.md")
	if err != nil {
		test.Fatal(err)
	}
	var snippets []guideSnippet
	for _, page := range pages {
		content, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for index, block := range regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(string(content), -1) {
			code := block[1]
			if strings.HasPrefix(code, "package main\n") || describesAType(code) || strings.HasPrefix(code, "func ") ||
				slices.Contains(snippetsLeftOut, filepath.Base(page)) {
				continue
			}
			snippets = append(snippets, guideSnippet{filepath.Base(page), index + 1, code})
		}
	}
	return snippets
}

// snippetFile is a guide's snippets as one Go file of a package, each in a function of its own
// with the page's names as parameters, importing what the snippets name.
func snippetFile(packageName, names string, snippets []guideSnippet) string {
	var functions strings.Builder
	for _, snippet := range snippets {
		functions.WriteString("\nfunc block" + strconv.Itoa(snippet.index) + "(" + names + ") error {\n\t{\n" +
			indented(indented(snippet.code)) + "\t}\n\treturn nil\n}\n")
	}
	return "package " + packageName + "\n\nimport (\n" + importsOf(names+functions.String()) + ")\n" + functions.String()
}

// importsOf are the import lines for the packages some code names.
func importsOf(code string) string {
	paths := map[string]string{}
	for name, folder := range documentedPackages {
		paths[name] = "github.com/akrck02/go-renderer/" + folder
	}
	for name, path := range snippetImports {
		paths[name] = path
	}
	var lines []string
	for name, path := range paths {
		if regexp.MustCompile(`(^|[^\w.])` + name + `\.[A-Z]`).MatchString(code) {
			lines = append(lines, "\t"+name+" "+strconv.Quote(path)+"\n")
		}
	}
	slices.Sort(lines)
	return strings.Join(lines, "")
}

// buildErrors builds a folder of a module and gives the compiler's errors, every one of them,
// leaving out a variable or an import a snippet declares and does not use: a reader's program
// goes on to use it.
func buildErrors(test *testing.T, module, folder string) []string {
	test.Helper()
	command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-gcflags=-e", "./"+folder)
	command.Dir = module
	command.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	output, err := command.CombinedOutput()
	if err == nil {
		return nil
	}
	var errors []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(output)), "\n") {
		if strings.HasPrefix(line, "#") || strings.Contains(line, "declared and not used") || strings.Contains(line, "imported and not used") {
			continue
		}
		errors = append(errors, line)
	}
	if len(errors) == 0 && !strings.Contains(string(output), "not used") {
		test.Fatalf("go build ./%s failed with no error of a snippet's: %v\n%s", folder, err, output)
	}
	return errors
}

// Every snippet of the guides builds against today's API, in a program that has the names its
// page says it has.
func TestEveryGuideSnippetBuildsAgainstTodaysAPI(test *testing.T) {
	if os.Getenv("GO_RENDERER_TUTORIAL_TESTS") == "" {
		test.Skip("set GO_RENDERER_TUTORIAL_TESTS=1 to build the guides' snippets (a cgo build of the viewer)")
	}
	byPage := map[string][]guideSnippet{}
	for _, snippet := range guideSnippets(test) {
		byPage[snippet.page] = append(byPage[snippet.page], snippet)
	}
	module := snippetModule(test)
	for page, snippets := range byPage {
		folder := "snippets/" + strings.TrimSuffix(page, ".md")
		write(test, filepath.Join(module, folder, "snippets.go"), snippetFile("snippets", snippetNames[page], snippets))
		for _, failure := range buildErrors(test, module, folder) {
			test.Errorf("%s: %s", page, failure)
		}
	}
}

// printedComment is a Println a snippet ends with the output it promises: fmt.Println(…) // 4 commands
var printedComment = regexp.MustCompile(`(?m)^\s*fmt\.Println\(.*\) // (.*)$`)

// Every snippet of the guides that needs no name of the reader's and prints prints what the
// comment beside it says, line by line.
func TestEveryGuideSnippetPrintsWhatItsPageSays(test *testing.T) {
	if os.Getenv("GO_RENDERER_TUTORIAL_TESTS") == "" {
		test.Skip("set GO_RENDERER_TUTORIAL_TESTS=1 to run the guides' snippets")
	}
	module := snippetModule(test)
	for _, snippet := range guideSnippets(test) {
		promised := printedComment.FindAllStringSubmatch(snippet.code, -1)
		if len(promised) == 0 || snippetNames[snippet.page] != "" {
			continue
		}
		folder := "printed/" + strings.TrimSuffix(snippet.page, ".md") + "-" + strconv.Itoa(snippet.index)
		program := snippetFile("main", "", []guideSnippet{snippet}) +
			"\nfunc main() {\n\tif err := block" + strconv.Itoa(snippet.index) + "(); err != nil {\n\t\tpanic(err)\n\t}\n}\n"
		write(test, filepath.Join(module, folder, "main.go"), program)
		command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "run", "./"+folder)
		command.Dir = module
		command.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
		output, err := command.CombinedOutput()
		if err != nil {
			test.Errorf("%s, block %d does not run: %v\n%s", snippet.page, snippet.index, err, output)
			continue
		}
		printed := strings.Split(strings.TrimSpace(string(output)), "\n")
		for line, promise := range promised {
			if line >= len(printed) || printed[line] != promise[1] {
				test.Errorf("%s, block %d: the page says it prints %q, and it prints %q", snippet.page, snippet.index, promise[1], printed)
				break
			}
		}
	}
}

// snippetModule is an empty module that takes Go Renderer from this repository.
func snippetModule(test *testing.T) string {
	test.Helper()
	repository, err := filepath.Abs(".")
	if err != nil {
		test.Fatal(err)
	}
	module := test.TempDir()
	write(test, filepath.Join(module, "go.mod"), "module example.com/snippets\n\ngo "+rootGoVersion(test, repository)+"\n\nrequire github.com/akrck02/go-renderer v0.0.0\n\n"+
		"replace github.com/akrck02/go-renderer => "+repository+"\n")
	sums, err := os.ReadFile(filepath.Join(repository, "go.sum"))
	if err != nil {
		test.Fatal(err)
	}
	write(test, filepath.Join(module, "go.sum"), string(sums))
	return module
}

// write writes a file, with the folders it goes in.
func write(test *testing.T, path, content string) {
	test.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		test.Fatal(err)
	}
}
