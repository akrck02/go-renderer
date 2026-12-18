package viewer

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/viewpoint/camera"
)

// TestTheViewerGuideListsEveryFlag keeps the guide's table of options true: each flag the viewer
// registers has a row of its own there, and the table names no flag that does not exist.
func TestTheViewerGuideListsEveryFlag(test *testing.T) {
	guide, err := os.ReadFile("../docs/4-guides/2-viewer.md")
	if err != nil {
		test.Fatal(err)
	}
	flags := flag.NewFlagSet("visor", flag.ContinueOnError)
	options := DefaultOptions()
	options.RegisterFlags(flags)
	flags.String("cpu-profile", "", "") // cmd/visor's own two
	flags.String("sample", "", "")
	flags.VisitAll(func(each *flag.Flag) {
		if !strings.Contains(string(guide), "| `-"+each.Name+"`") && !strings.Contains(string(guide), "| `-"+each.Name+" ") {
			test.Errorf("the guide's table has no row for -%s", each.Name)
		}
	})
	for line := range strings.SplitSeq(string(guide), "\n") {
		if !strings.HasPrefix(line, "| `-") {
			continue
		}
		name := strings.FieldsFunc(strings.TrimPrefix(line, "| `-"), func(character rune) bool { return character == ' ' || character == '`' })[0]
		if flags.Lookup(name) == nil {
			test.Errorf("the guide's table lists -%s, which is no flag", name)
		}
	}
}

// The viewer's guide is where a user learns which window sides the visor takes. Each side its
// table names as the largest (-width W, -height H: "from 1 to N") must be one the flags take, so
// a user who asks for the documented largest window is not refused as too large.
func TestTheGuidesLargestWindowSideIsOneTheFlagsTake(test *testing.T) {
	guide, err := os.ReadFile("../docs/4-guides/2-viewer.md")
	if err != nil {
		test.Fatal(err)
	}
	row := regexp.MustCompile("(?m)^\\| `-(width|height) [A-Z]` \\|.*from 1 to ([0-9,]+)")
	matches := row.FindAllStringSubmatch(string(guide), -1)
	if len(matches) == 0 {
		test.Skip("the guide names no largest window side")
	}
	for _, match := range matches {
		flagName, largest := match[1], strings.ReplaceAll(match[2], ",", "")
		if _, err := parsedOptions("-"+flagName, largest); err != nil {
			test.Errorf("the guide says -%s goes up to %s, but the flags refuse it: %v", flagName, match[2], err)
		}
	}
}

// A starting pitch past the walker's limit is kept to it, so the help and the guide both say how
// far up it goes, and say the same limit the walker keeps (camera.WalkPitchLimitRadians).
func TestThePitchsHelpAndTheGuideGiveTheWalkersLimit(test *testing.T) {
	guide, err := os.ReadFile("../docs/4-guides/2-viewer.md")
	if err != nil {
		test.Fatal(err)
	}
	flags := flag.NewFlagSet("visor", flag.ContinueOnError)
	options := DefaultOptions()
	options.RegisterFlags(flags)
	limit := strconv.Itoa(int(math.Round(camera.WalkPitchLimitRadians * 180 / math.Pi)))
	if usage := flags.Lookup("pitch").Usage; !strings.HasSuffix(usage, "at most "+limit) {
		test.Errorf("the -pitch help %q does not end with its limit of %s degrees", usage, limit)
	}
	if !regexp.MustCompile("(?m)^\\| `-pitch D` \\|.*at most about " + limit + " \\|").Match(guide) {
		test.Errorf("the guide's -pitch row does not give its limit of %s degrees", limit)
	}
}

// visorCommand is a command line the docs give for the visor or a lesson's program, which read
// the viewer's flags: what follows "go run ./cmd/visor" or "go run .", up to a comment, the end of
// a backtick span or of the line. A bare "visor -capture" in a sentence names a flag, not a
// command to copy, and is left out.
var visorCommand = regexp.MustCompile("(?:go run \\./cmd/visor|go run \\.)((?: [^`#\n]*)?)")

// Every command line the docs give for the visor, or for a lesson's program, parses with the
// flags they take, values and all: a flag renamed or a value it now refuses (-zoom 0.35, -look-at
// 20,15) is a command a reader copies and sees fail. The guide's table is checked above; the
// command lines are spread through Get started, the tutorial and the guides.
func TestEveryVisorCommandTheDocsGiveParses(test *testing.T) {
	pages, err := filepath.Glob("../docs/[234]-*/*.md")
	if err != nil {
		test.Fatal(err)
	}
	pages = append(pages, "../docs/2-get-started.md", "../README.md")
	commands := 0
	for _, page := range pages {
		content, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for _, command := range visorCommand.FindAllStringSubmatch(string(content), -1) {
			commands++
			flags := flag.NewFlagSet("visor", flag.ContinueOnError)
			flags.SetOutput(io.Discard)
			options := DefaultOptions()
			options.RegisterFlags(flags)
			flags.String("cpu-profile", "", "") // cmd/visor's own two
			flags.String("sample", "", "")
			if err := flags.Parse(strings.Fields(command[1])); err != nil && !errors.Is(err, flag.ErrHelp) {
				test.Errorf("%s gives %q, which the flags refuse: %v", page, strings.TrimSpace(command[0]), err)
			}
		}
	}
	if commands < leastVisorCommands {
		test.Fatalf("the docs give %d visor command lines, want at least %d: has the scan stopped finding them?", commands, leastVisorCommands)
	}
}

// leastVisorCommands is how many visor command lines the docs gave when the test was written,
// less a margin: far fewer means the scan broke, not that the docs changed.
const leastVisorCommands = 20

// parsedOptions is the options a command line gives, and the error it parsed with.
func parsedOptions(arguments ...string) (Options, error) {
	var options Options
	flags := flag.NewFlagSet("visor", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	options.RegisterFlags(flags)
	return options, flags.Parse(arguments)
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
// its default: a size, a benchmark, a plus sign, the largest side, and nothing at all.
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
	if options, err := parsedOptions("-width", "16384"); err != nil || options.Width != 16384 {
		test.Errorf("-width 16384, the largest side, gave %d, %v; want 16384", options.Width, err)
	}
}

// A size written with spaces around it, as a quoted shell variable gives it ("-width ' 800'"), is
// read as the other number flags read theirs: -zoom ' 2' is 2, so -width ' 800' must not be
// refused as a width that is not positive.
func TestASizeWithSpacesAroundItIsReadAsTheOtherNumbersAre(test *testing.T) {
	if options, err := parsedOptions("-zoom", " 2"); err != nil || options.Start.Zoom != 2 {
		test.Fatalf("-zoom ' 2' gave %v, %v; want 2, as the guide's number flags read", options.Start.Zoom, err)
	}
	if options, err := parsedOptions("-width", " 800", "-benchmark", "100 "); err != nil || options.Width != 800 || options.Measure.BenchmarkFrames != 100 {
		test.Errorf("-width ' 800' -benchmark '100 ' gave %d and %d, %v; want 800 and 100", options.Width, options.Measure.BenchmarkFrames, err)
	}
}

// A refused flag's code cannot reach a program through flag.FlagSet.Parse: Parse formats what Set
// returns with %v and gives back a new error of those words alone (errors.New, Go 1.26), so no
// flag.Value can keep a code there. What does reach the program is the code's name, at the start
// of the words, which the visor prints under its own code (visor.invalid-flag). This test holds
// both halves, so it fails if the flag package ever keeps the chain and the visor can use it.
func TestARefusedFlagsCodeReachesParsesWordsButNotItsChain(test *testing.T) {
	for _, each := range []struct {
		flag, value string
		code        *failure.Code
	}{{"-width", "0", NotPositive}, {"-width", "x", NotWholeNumber}, {"-width", "16385", TooLarge}, {"-look-at", "x", InvalidPoint}} {
		_, err := parsedOptions(each.flag, each.value)
		if err == nil || failure.Is(err, each.code) || !strings.Contains(err.Error(), each.code.Name()) {
			test.Errorf("%s %s parsed with %v; want the words of %s without its chain", each.flag, each.value, err, each.code.Name())
		}
	}
}
