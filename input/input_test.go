package input

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeClock is a clock tests move by hand.
type fakeClock struct{ now time.Time }

func (clock *fakeClock) read() time.Time { return clock.now }

func newStateWithClock() (*State, *fakeClock) {
	clock := &fakeClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	state := NewState()
	state.Now = clock.read
	return state, clock
}

// stateParts parses the package's code, tests left out, and gives each method of State and of
// Feed (which writes into a State) with the State's fields and the other methods it names.
func stateParts(test *testing.T) (fields map[string]bool, uses map[string][]string) {
	test.Helper()
	files := token.NewFileSet()
	notTests := func(info fs.FileInfo) bool { return !strings.HasSuffix(info.Name(), "_test.go") }
	parsed, err := parser.ParseDir(files, ".", notTests, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	fields, methods := map[string]bool{}, map[string]*ast.FuncDecl{}
	for _, file := range parsed["input"].Files {
		ast.Inspect(file, func(node ast.Node) bool {
			if declared, isType := node.(*ast.TypeSpec); isType && declared.Name.Name == "State" {
				for _, field := range declared.Type.(*ast.StructType).Fields.List {
					for _, name := range field.Names {
						fields[name.Name] = true
					}
				}
			}
			if function, isFunction := node.(*ast.FuncDecl); isFunction && function.Recv != nil {
				if receiver := receiverName(function); receiver == "State" || receiver == "Feed" {
					methods[function.Name.Name] = function
				}
			}
			return true
		})
	}
	uses = map[string][]string{}
	for name, function := range methods {
		ast.Inspect(function.Body, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
				if used := selector.Sel.Name; fields[used] || methods[used] != nil {
					uses[name] = append(uses[name], used)
				}
			}
			return true
		})
		uses[name] = append(uses[name], name)
	}
	return fields, uses
}

// receiverName is the type a method is declared on, without its pointer.
func receiverName(function *ast.FuncDecl) string {
	receiver := function.Recv.List[0].Type
	if pointer, isPointer := receiver.(*ast.StarExpr); isPointer {
		receiver = pointer.X
	}
	if name, isName := receiver.(*ast.Ident); isName {
		return name.Name
	}
	return ""
}

// jobsOfState groups State's and Feed's exported methods into jobs: two methods share a job when
// they reach a common field, directly or through the methods they call.
func jobsOfState(test *testing.T) [][]string {
	test.Helper()
	_, uses := stateParts(test)
	group := map[string]string{}
	var root func(string) string
	root = func(name string) string {
		if group[name] == "" || group[name] == name {
			group[name] = name
			return name
		}
		group[name] = root(group[name])
		return group[name]
	}
	for method, used := range uses {
		for _, name := range used {
			group[root(name)] = root(method)
		}
	}
	byRoot := map[string][]string{}
	for method := range uses {
		if token.IsExported(method) && method != "Feed" {
			byRoot[root(method)] = append(byRoot[root(method)], method)
		}
	}
	var jobs [][]string
	for _, methods := range byRoot {
		slices.Sort(methods)
		jobs = append(jobs, methods)
	}
	slices.SortFunc(jobs, func(first, second []string) int { return len(second) - len(first) })
	return jobs
}

// input.State is what a step's input is: keys, buttons, the pointer, fingers, pads and text,
// written through Feed and read by the program. Its other methods (a frame asked for, the
// cursor's shape and lock, the whole screen, the clipboard, the pad's layout) share no field with
// that job, nor with each other: they are requests the program sends to its window, kept in the
// same type only because both travel to the program together. One job per type: the methods of
// State and Feed all reach the same fields.
func TestTheInputStateDoesOneJob(test *testing.T) {
	jobs := jobsOfState(test)
	if len(jobs) <= 1 {
		return
	}
	test.Errorf("input.State's %d exported methods split into %d groups that share no field; the input is %d of them",
		countMethods(jobs), len(jobs), len(jobs[0]))
	for _, job := range jobs[1:] {
		test.Logf("apart: %v", job)
	}
}

// countMethods is how many methods the jobs hold.
func countMethods(jobs [][]string) int {
	count := 0
	for _, job := range jobs {
		count += len(job)
	}
	return count
}

// allocationsAfterWarmUp is how many times run allocates in a step, as a backend feeds and a
// program reads every frame, measured once a few steps have grown the buffers the state reuses.
func allocationsAfterWarmUp(state *State, run func()) float64 {
	step := func() {
		run()
		state.Feed().EndFrame()
	}
	for range 5 {
		step()
	}
	return testing.AllocsPerRun(100, step)
}
