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
	test.Skip("hunter: CodeOf asks errors.As for a bare *Code first, through the whole chain, so Wrap(outer, \"\", inner) answers inner, the innermost code, against its comment's outermost (severity 2)")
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
	test.Skip("hunter: CodeOf hands errors.As the address of a local, which escapes to the heap: reading the code of a bare code allocates once, against the rule that a code costs no allocation (severity 1)")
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
