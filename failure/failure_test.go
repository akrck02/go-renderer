package failure

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
)

var (
	missing = Define("example.missing", "the thing is not there")
	broken  = Define("example.broken", "the thing is broken")
)

func TestACodeIsAnErrorOnItsOwn(test *testing.T) {
	var err error = missing
	if !Is(err, missing) || Is(err, broken) || CodeOf(err) != missing {
		test.Fatal("a bare code is not its own code")
	}
	if err.Error() != "example.missing: the thing is not there" {
		test.Fatalf("message: %q", err.Error())
	}
}

func TestAWrappedErrorKeepsItsCodeAndItsCause(test *testing.T) {
	err := Wrap(missing, "models/island.glb", fs.ErrNotExist)
	if !Is(err, missing) || !errors.Is(err, missing) || !errors.Is(err, fs.ErrNotExist) || Is(err, broken) {
		test.Fatal("the wrapped error lost its code or its cause")
	}
	if CodeOf(err) != missing {
		test.Fatal("CodeOf missed the code")
	}
	outer := Wrap(broken, "while loading", err)
	if CodeOf(outer) != broken || !Is(outer, missing) {
		test.Fatal("the outer code must win, and the inner still be found")
	}
	if CodeOf(errors.New("plain")) != nil {
		test.Fatal("a plain error has a code")
	}
}

func TestReturningACodeAllocatesNothing(test *testing.T) {
	find := func() error { return missing }
	allocations := testing.AllocsPerRun(1000, func() {
		if !Is(find(), missing) {
			test.Fatal("not found")
		}
	})
	if allocations != 0 {
		test.Fatalf("returning and checking a code allocates %v times", allocations)
	}
}

// errors.Join keeps its errors side by side: CodeOf finds the first that has a code, as errors.As
// did before CodeOf walked the chain itself.
func TestCodeOfFindsACodeInsideAJoin(test *testing.T) {
	joined := errors.Join(errors.New("no code here"), Wrap(innerCode, "", nil))
	if code := CodeOf(joined); code != innerCode {
		test.Fatalf("CodeOf gave %v; want the joined error's code", code)
	}
}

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

// Wrap given no code, by mistake, still makes an error that can be printed and checked.
func TestAWrapWithoutACodeGivesNoCode(test *testing.T) {
	err := Wrap(nil, "scene.glb", missing)
	if CodeOf(err) != noCode || !errors.Is(err, missing) || err.Error() != "failure.no-code: scene.glb: example.missing: the thing is not there" {
		test.Fatalf("a Wrap without a code: code %v, text %q", CodeOf(err), err.Error())
	}
}
