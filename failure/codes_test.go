package failure

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
)

var (
	outerCode = Define("failure.outer-test", "an outer error, for tests")
	innerCode = Define("failure.inner-test", "an inner error, for tests")
)

// An error of one code made because of another code's is of the outer code first: CodeOf says
// what the function that returned it failed at, not what failed underneath.
func TestCodeOfIsTheOutermostCodeWhenTheCauseIsABareCode(test *testing.T) {
	err := Wrap(outerCode, "reading", innerCode)
	if code := CodeOf(err); code != outerCode {
		test.Fatalf("CodeOf gave %v; want the outer code", code)
	}
}

// A wrapped error answers to its own code and to every code and error beneath it, through
// fmt.Errorf's %w too.
func TestAWrappedErrorReachesEveryCauseBeneathIt(test *testing.T) {
	err := fmt.Errorf("loading: %w", Wrap(outerCode, "scene.glb", Wrap(innerCode, "", fs.ErrNotExist)))
	for _, target := range []error{outerCode, innerCode, fs.ErrNotExist} {
		if !errors.Is(err, target) {
			test.Errorf("the error does not reach %v", target)
		}
	}
	var failed *Error
	if !errors.As(err, &failed) || failed.Code != outerCode {
		test.Fatalf("errors.As found %v; want the outer *Error", failed)
	}
	if CodeOf(err) != outerCode {
		test.Fatalf("CodeOf gave %v; want the outer code", CodeOf(err))
	}
	if Is(err, Define("failure.inner-test", "the same name, another code")) {
		test.Fatal("a code is matched by its name, not by its identity")
	}
}

// Reading the code of a bare code allocates nothing, as returning and checking it does not.
func TestReadingTheCodeOfACodeAllocatesNothing(test *testing.T) {
	allocations := testing.AllocsPerRun(100, func() {
		if CodeOf(returnsCode()) != outerCode {
			test.Fatal("the code was not read")
		}
	})
	if allocations != 0 {
		test.Fatalf("reading a code allocated %v times", allocations)
	}
}

//go:noinline
func returnsCode() error { return outerCode }

// No error has no code, nor has one from outside; a Wrap without a cause is its code alone and
// says nothing after its details.
func TestCodeOfNothingAndOfAWrapWithoutACause(test *testing.T) {
	if CodeOf(nil) != nil || CodeOf(errors.New("plain")) != nil {
		test.Fatal("an error without a code gave one")
	}
	err := Wrap(outerCode, "scene.glb", nil)
	if CodeOf(err) != outerCode || errors.Unwrap(err) != nil || err.Error() != "failure.outer-test: scene.glb" {
		test.Fatalf("a Wrap without a cause: code %v, cause %v, text %q", CodeOf(err), errors.Unwrap(err), err.Error())
	}
}

// A code is found through fmt.Errorf with several %w and through a join inside a join.
func TestCodeOfLooksThroughEveryKindOfWrapping(test *testing.T) {
	several := fmt.Errorf("%w and %w", errors.New("plain"), Wrap(innerCode, "", nil))
	nested := errors.Join(errors.New("plain"), errors.Join(fs.ErrNotExist, fmt.Errorf("deep: %w", outerCode)))
	if CodeOf(several) != innerCode || CodeOf(nested) != outerCode {
		test.Fatalf("CodeOf gave %v through several %%w and %v through nested joins", CodeOf(several), CodeOf(nested))
	}
}

// Reading the code of a wrapped error allocates nothing either.
func TestReadingTheCodeOfAWrappedErrorAllocatesNothing(test *testing.T) {
	err := fmt.Errorf("loading: %w", Wrap(outerCode, "scene.glb", fs.ErrNotExist))
	if allocations := testing.AllocsPerRun(100, func() { _ = CodeOf(err) }); allocations != 0 {
		test.Fatalf("reading a wrapped error's code allocated %v times", allocations)
	}
}
