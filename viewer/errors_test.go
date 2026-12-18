package viewer

import (
	"errors"
	"testing"
)

func TestAPointThatIsNotTwoNumbersIsInvalidPoint(test *testing.T) {
	var point *[2]float32
	for _, text := range []string{"1", "1,2,3", "one,2", "NaN,0", "0,Inf"} {
		if err := (pointFlag{&point}).Set(text); !errors.Is(err, InvalidPoint) {
			test.Errorf("%s: %v, not %s", text, err, InvalidPoint.Name())
		}
	}
}

func TestABackendNotKnownIsUnknownBackend(test *testing.T) {
	var backend Backend
	if err := backend.Set("vulkan"); !errors.Is(err, UnknownBackend) {
		test.Fatalf("%v, not %s", err, UnknownBackend.Name())
	}
}

func TestASideOrFrameCountOfZeroOrLessIsNotPositive(test *testing.T) {
	var number int
	for _, text := range []string{"0", "-0", "-5", "-99999999999999999999"} {
		if err := (positiveFlag{&number, largestWindowSide}).Set(text); !errors.Is(err, NotPositive) {
			test.Errorf("%s: %v, not %s", text, err, NotPositive.Name())
		}
	}
}

// A side or a count not written in digits says so, rather than call 800.0 or 8e2 not positive:
// the number may be right, and only its writing is refused.
func TestASideOrFrameCountNotInDigitsIsNotAWholeNumber(test *testing.T) {
	var number int
	for _, text := range []string{"1.5", "800.0", "8e2", "", "many"} {
		if err := (positiveFlag{&number, largestWindowSide}).Set(text); !errors.Is(err, NotWholeNumber) {
			test.Errorf("%q: %v, not %s", text, err, NotWholeNumber.Name())
		}
	}
}

// A window side wider than the visor asks for is too large, not "not positive": GLFW reads a side as a
// C int, so 2147483648 would arrive negative and abort the visor on GLFW's assertion, 4294967936
// would arrive as 640 with no word said, and X11 ends the visor on 50000.
func TestASideAboveTheLargestIsTooLarge(test *testing.T) {
	var number int
	for _, text := range []string{"16385", "50000", "2147483648", "4294967936", "99999999999999999999", "1e9"} {
		if err := (positiveFlag{&number, largestWindowSide}).Set(text); !errors.Is(err, TooLarge) {
			test.Errorf("%s: %v, not %s", text, err, TooLarge.Name())
		}
	}
}

// A number flag that is not a number, or is infinite, is NotFinite: a sun at an infinite
// elevation or a walker's pitch that is not a number would keep the view moving forever.
func TestANumberFlagThatIsNotFiniteIsNotFinite(test *testing.T) {
	var number float64
	for _, text := range []string{"NaN", "Inf", "-Inf", "1e309", "twelve"} {
		if err := (finiteFlag{&number}).Set(text); !errors.Is(err, NotFinite) {
			test.Errorf("%s: %v, not %s", text, err, NotFinite.Name())
		}
	}
	if err := (finiteFlag{&number}).Set("-12.5"); err != nil || number != -12.5 {
		test.Errorf("-12.5 reads as %v, %v", number, err)
	}
}
