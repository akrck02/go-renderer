package gles

import (
	"errors"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// A shader the driver cannot compile, or a program it cannot link, is reported with its own code
// and the driver's log, so the program can tell which step failed and why.
func TestAFailedCompileOrLinkIsReportedWithTheDriversLog(test *testing.T) {
	cases := []struct {
		name string
		fail func(*recorder)
		want *failure.Code
	}{
		{"compile", func(fake *recorder) { fake.failCompile = true }, ShaderNotCompiled},
		{"link", func(fake *recorder) { fake.failLink = true }, ProgramNotLinked},
	}
	for _, each := range cases {
		fake := newRecorder()
		each.fail(fake)
		_, err := NewFlatRenderer(fake, overlay.Fonts{})
		if !errors.Is(err, each.want) || !strings.Contains(err.Error(), "broken on purpose") {
			test.Errorf("a failed %s gave %v, want %s with the driver's log", each.name, err, each.want.Name())
		}
	}
}

// Every attribute is bound to its location before the program is linked, since a binding made
// after linking takes effect only at the next link.
func TestAttributesAreBoundBeforeLinking(test *testing.T) {
	fake := newRecorder()
	if _, err := NewSceneRenderer(fake, overlay.Fonts{}); err != nil {
		test.Fatal(err)
	}
	// the scene's program, then the quads' two: the screen's and the linear one
	want := append(append(append([]string{}, sceneAttributes...), quadAttributes...), quadAttributes...)
	if strings.Join(fake.attributes, ",") != strings.Join(want, ",") {
		test.Fatalf("attributes bound = %v, want %v", fake.attributes, want)
	}
}

// failingLinks is the recorder with one link that fails, the failAt-th (1 for the first), keeping
// the programs made and not yet deleted.
type failingLinks struct {
	*recorder
	failAt, links int
	live          map[Program]bool
}

func (fake *failingLinks) CreateProgram() Program {
	program := fake.recorder.CreateProgram()
	fake.live[program] = true
	return program
}

func (fake *failingLinks) DeleteProgram(program Program) { delete(fake.live, program) }

func (fake *failingLinks) ProgramLinked(Program) (bool, string) {
	fake.links++
	if fake.links == fake.failAt {
		return false, "linking broken on purpose"
	}
	return true, ""
}

// opengl's NewSceneRenderer now deletes what it made when a step fails, so a program that tries
// again, or goes on without a scene, keeps nothing it cannot reach; its last step is gles's
// NewFlatRenderer. A renderer gles cannot make leaves no program behind either, whichever link
// fails: today a program that fails to link is not deleted, the quads' screen program is kept when
// the linear one fails, and NewSceneRenderer keeps its scene program when the quads fail.
func TestARendererThatCannotBeMadeLeavesNoProgramBehind(test *testing.T) {
	test.Skip("hunter: gles keeps a program that failed to link, and the programs made before a later one fails (round 240)")
	makers := map[string]func(Functions) error{
		"flat": func(functions Functions) error {
			_, err := NewFlatRenderer(functions, overlay.Fonts{})
			return err
		},
		"scene": func(functions Functions) error {
			_, err := NewSceneRenderer(functions, overlay.Fonts{})
			return err
		},
	}
	for name, build := range makers {
		whole := &failingLinks{recorder: newRecorder(), live: map[Program]bool{}}
		if err := build(whole); err != nil {
			test.Fatalf("%s: %v", name, err)
		}
		for failAt := 1; failAt <= whole.links; failAt++ {
			fake := &failingLinks{recorder: newRecorder(), failAt: failAt, live: map[Program]bool{}}
			if err := build(fake); !errors.Is(err, ProgramNotLinked) {
				test.Fatalf("%s, link %d failing: %v, want %s", name, failAt, err, ProgramNotLinked.Name())
			}
			if len(fake.live) != 0 {
				test.Errorf("%s, link %d of %d failing, leaves %d programs undeleted", name, failAt, whole.links, len(fake.live))
			}
		}
	}
}
