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
