package nintendo3ds

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"testing"
)

// everyPathProgram is the folder, from the module's root, of a program that calls everything
// this package exports, so TinyGo compiles and reports the paths no program of cmd takes.
const everyPathProgram = "platform/nintendo3ds/testdata/everypath"

// tinyGoRequired is the environment variable the CI's 3DS job sets: there a missing TinyGo fails
// the tests instead of skipping them, so a broken install cannot leave the job green with nothing
// built.
const tinyGoRequired = "GO_RENDERER_TINYGO_REQUIRED"

// tinyGoOrSkip is the path of TinyGo, to build the 3DS programs with. Without it the test is
// skipped, as on most computers and in every other job, or fails where tinyGoRequired is set.
func tinyGoOrSkip(test *testing.T) string {
	tinygo, err := exec.LookPath("tinygo")
	if err == nil {
		return tinygo
	}
	if os.Getenv(tinyGoRequired) != "" {
		test.Fatalf("%s is set, and TinyGo is not on the PATH: %v", tinyGoRequired, err)
	}
	test.Skip("TinyGo is not on the PATH: the CI's 3DS job runs this test")
	return ""
}

// heapSite is a place TinyGo puts something on the heap, named so that it stays the same when
// lines move: the file from the module's root, the function (or package variable) it is in, and
// the expression allocated, as go/types writes it (a composite literal's fields as "…").
type heapSite struct {
	file, function, allocated string
}

// allowedHeapSite is a heap site that runs only when something is made or grows, and why. A
// site listed twice may be reported at two places: a function that makes the same thing twice.
type allowedHeapSite struct {
	heapSite
	reason string
}

// threeDSPrograms are the folders, from the module's root, of the programs the CI's 3DS job
// builds: those of cmd whose main.go has a //go:build nintendo3ds line, found as that job finds
// them. The program that calls every export of this package comes last.
func threeDSPrograms(test *testing.T) []string {
	mains, err := filepath.Glob(filepath.Join(moduleRoot, "cmd", "*", "main.go"))
	if err != nil {
		test.Fatal(err)
	}
	programs := []string{}
	for _, main := range mains {
		source, err := os.ReadFile(main)
		if err != nil {
			test.Fatal(err)
		}
		if threeDSBuildLine.Match(source) {
			programs = append(programs, filepath.ToSlash(filepath.Join("cmd", filepath.Base(filepath.Dir(main)))))
		}
	}
	if len(programs) == 0 {
		test.Fatal("no 3DS program found in cmd")
	}
	return append(programs, everyPathProgram)
}

// threeDSBuildLine is the build constraint of a program made for the 3DS.
var threeDSBuildLine = regexp.MustCompile(`(?m)^//go:build nintendo3ds$`)

// tinyGoReport is one line of TinyGo's -print-allocs: a file, line and column, and why.
var tinyGoReport = regexp.MustCompile(`(?m)^(.+\.go):(\d+):(\d+): object allocated on the heap: (.*)$`)

// checkHeapSites builds every 3DS program with TinyGo, asks where it allocates in the module's
// folders given, and fails for each heap site found at more places than allowed lists it.
func checkHeapSites(test *testing.T, tinygo string, folders []string, allowed []allowedHeapSite) {
	root, err := filepath.Abs(moduleRoot)
	if err != nil {
		test.Fatal(err)
	}
	places := map[heapSite]map[string]string{} // each site's places, and why TinyGo allocates there
	files := map[string]*parsedFile{}
	for _, program := range threeDSPrograms(test) {
		for _, found := range tinyGoReport.FindAllStringSubmatch(allocationsOf(test, tinygo, program), -1) {
			path, err := filepath.Rel(root, found[1])
			if err != nil || !slices.Contains(folders, filepath.ToSlash(filepath.Dir(path))) {
				continue // the standard library's, TinyGo's, or another package's
			}
			line, _ := strconv.Atoi(found[2])   // the pattern's digits always read as a number
			column, _ := strconv.Atoi(found[3]) // the same
			site := siteAt(test, files, filepath.ToSlash(path), line, column)
			if places[site] == nil {
				places[site] = map[string]string{}
			}
			places[site][found[1][len(root)+1:]+":"+found[2]+":"+found[3]] = found[4]
		}
	}
	for site, at := range places {
		if listed := allowedCount(allowed, site); len(at) > listed {
			test.Errorf("TinyGo allocates %s in %s (%s) at %d places, %d of them allowed, and it may run every frame: %v",
				site.allocated, site.function, site.file, len(at), listed, at)
		}
	}
}

// builtPrograms are what TinyGo printed as it built each 3DS program with -print-allocs for the
// whole module: the tests that read it share one build of each program, the slowest part.
var builtPrograms = struct {
	sync.Mutex
	printed map[string]string
}{printed: map[string]string{}}

// allocationsOf builds a 3DS program, the first time it is asked for, and gives what TinyGo's
// -print-allocs says of the module's packages.
func allocationsOf(test *testing.T, tinygo, program string) string {
	builtPrograms.Lock()
	defer builtPrograms.Unlock()
	if printed, built := builtPrograms.printed[program]; built {
		return printed
	}
	command := exec.Command(tinygo, "build", "-target=nintendo3ds", "-print-allocs=github.com/akrck02/go-renderer/",
		"-o", filepath.Join(test.TempDir(), "program.3dsx"), "./"+program)
	command.Dir = moduleRoot
	output, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("tinygo build %s: %v\n%s", program, err, output)
	}
	builtPrograms.printed[program] = string(output)
	return string(output)
}

// allowedCount is how many times allowed lists a site.
func allowedCount(allowed []allowedHeapSite, site heapSite) int {
	count := 0
	for _, entry := range allowed {
		if entry.heapSite == site {
			count++
		}
	}
	return count
}

// parsedFile is a file of the module, parsed once for every place reported in it.
type parsedFile struct {
	positions *token.FileSet
	syntax    *ast.File
}

// siteAt names the heap site at a line and column of a file of the module: the function or
// package variable around it, and the expression TinyGo points at. TinyGo points at a call or a
// composite literal by its opening bracket, and at anything else, a variable or a closure, by
// where it starts.
func siteAt(test *testing.T, files map[string]*parsedFile, path string, line, column int) heapSite {
	file := parsedOnce(test, files, path)
	site := heapSite{file: path, function: "nothing", allocated: "nothing"}
	at := func(position token.Pos) bool {
		place := file.positions.Position(position)
		return place.Line == line && place.Column == column
	}
	for _, declaration := range file.syntax.Decls {
		if file.positions.Position(declaration.Pos()).Line > line || file.positions.Position(declaration.End()).Line < line {
			continue
		}
		site.function = declaredName(declaration)
		ast.Inspect(declaration, func(node ast.Node) bool {
			if site.allocated != "nothing" {
				return false
			}
			switch expression := node.(type) {
			case *ast.CallExpr:
				if at(expression.Lparen) {
					site.allocated = types.ExprString(expression)
				}
			case *ast.CompositeLit:
				if at(expression.Lbrace) {
					site.allocated = types.ExprString(expression)
				}
			}
			if expression, isExpression := node.(ast.Expr); isExpression && site.allocated == "nothing" && at(expression.Pos()) {
				site.allocated = types.ExprString(expression)
			}
			return site.allocated == "nothing"
		})
	}
	return site
}

// declaredName is the name of a function, or of the first variable or constant declared.
func declaredName(declaration ast.Decl) string {
	switch declared := declaration.(type) {
	case *ast.FuncDecl:
		return declared.Name.Name
	case *ast.GenDecl:
		if value, isValue := declared.Specs[0].(*ast.ValueSpec); isValue {
			return value.Names[0].Name
		}
	}
	return "nothing"
}

// parsedOnce parses a file of the module the first time a place in it is asked for.
func parsedOnce(test *testing.T, files map[string]*parsedFile, path string) *parsedFile {
	if file := files[path]; file != nil {
		return file
	}
	positions := token.NewFileSet()
	syntax, err := parser.ParseFile(positions, filepath.Join(moduleRoot, path), nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	files[path] = &parsedFile{positions, syntax}
	return files[path]
}
