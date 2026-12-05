package viewer

import (
	"bytes"
	"flag"
	"io"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// Hunter q, round 50: the flags that read a whole number above 0 (1575be3).

// parsedOptions is the options a command line gives, and the error it parsed with.
func parsedOptions(arguments ...string) (Options, error) {
	var options Options
	flags := flag.NewFlagSet("visor", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	options.RegisterFlags(flags)
	return options, flags.Parse(arguments)
}

// A window side GLFW cannot take is refused with the code, like 0: GLFW reads a side as a C int,
// so 2147483648 arrives negative and aborts the visor on GLFW's assertion (width >= 0), and
// 4294967936 arrives as 640, a window of another size than asked, with no word said.
func TestAWindowSideTooLargeForGLFWIsRefusedWithItsCode(test *testing.T) {
	for _, side := range []string{"2147483648", "4294967936"} {
		if _, err := parsedOptions("-width", side); err == nil || !strings.Contains(err.Error(), "viewer.not-positive") {
			test.Errorf("-width %s parsed with %v, want viewer.not-positive", side, err)
		}
	}
}

// The usage message names what a size flag takes, a number, as it did before the flags refused 0:
// "-width value" tells a reader nothing it did not know.
func TestTheUsageMessageNamesASizeFlagsArgument(test *testing.T) {
	var options Options
	flags := flag.NewFlagSet("visor", flag.ContinueOnError)
	var printed bytes.Buffer
	flags.SetOutput(&printed)
	options.RegisterFlags(flags)
	flags.PrintDefaults()
	for _, name := range []string{"width", "height", "benchmark"} {
		if strings.Contains(printed.String(), "-"+name+" value") {
			test.Errorf("the usage message lists -%s as taking a value", name)
		}
	}
}

// What the size flags read before they refused 0 they still read, and what is not given keeps
// its default: a size, a benchmark, a plus sign, and nothing at all.
func TestTheSizeFlagsReadWhatTheyReadBefore(test *testing.T) {
	defaults := DefaultOptions()
	options, err := parsedOptions()
	if err != nil || options.Width != defaults.Width || options.Height != defaults.Height || options.Measure.BenchmarkFrames != 0 {
		test.Fatalf("no flags gave %d×%d, benchmark %d, %v; want the defaults", options.Width, options.Height, options.Measure.BenchmarkFrames, err)
	}
	options, err = parsedOptions("-width", "+800", "-height=600", "-benchmark", "100")
	if err != nil || options.Width != 800 || options.Height != 600 || options.Measure.BenchmarkFrames != 100 {
		test.Errorf("gave %d×%d, benchmark %d, %v; want 800×600, benchmark 100", options.Width, options.Height, options.Measure.BenchmarkFrames, err)
	}
	for _, refused := range []string{"-0", "0", "1.5", "", "99999999999999999999"} {
		if _, err := parsedOptions("-height", refused); err == nil || !strings.Contains(err.Error(), "viewer.not-positive") {
			test.Errorf("-height %q parsed with %v, want viewer.not-positive", refused, err)
		}
	}
}

// A refused flag's code cannot reach a program through flag.FlagSet.Parse: Parse formats what Set
// returns with %v and gives back a new error of those words alone (errors.New, Go 1.26), so no
// flag.Value can keep a code there. What does reach the program is the code's name, at the start
// of the words, which the visor prints under its own code (visor.invalid-flag). This test holds
// both halves, so it fails if the flag package ever keeps the chain and the visor can use it.
func TestARefusedFlagsCodeReachesParsesWordsButNotItsChain(test *testing.T) {
	cases := map[string]*failure.Code{"-width": NotPositive, "-look-at": InvalidPoint}
	for name, code := range cases {
		_, err := parsedOptions(name, "x")
		if err == nil || failure.Is(err, code) || !strings.Contains(err.Error(), code.Name()) {
			test.Errorf("%s x parsed with %v; want the words of %s without its chain", name, err, code.Name())
		}
	}
}
