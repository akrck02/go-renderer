// Command visor opens a glTF 2.0 scene (.glb or .gltf) and lets you explore it (see package viewer
// for the controls).
//
//	go run ./cmd/visor scene.glb
//	go run ./cmd/visor -capture frame.png scene.glb   (renders one frame to a PNG, no visible window)
//	go run ./cmd/visor -benchmark 120 scene.glb        (prints CPU and GPU times per pass)
//	go run ./cmd/visor -sample island                  (a built-in made-up island; also "night")
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/gltf"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewer"
	"github.com/akrck02/go-renderer/water"
	"github.com/akrck02/go-renderer/water/waterfile"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

// Exit codes: failed is a session (or its CPU profile) that failed; usageFailed is a scene that
// could not be opened: bad flags, no scene named, an unknown sample, or a file that does not load;
// interrupted and terminated are a profiled session ended with Ctrl-C (SIGINT) or SIGTERM (kill,
// timeout, a service manager), 128 plus the signal's number, as shells say it.
const (
	failed      = 1
	usageFailed = 2
	interrupted = 130
	terminated  = 143
)

// visorFlags are the visor's flags: the viewer's options, and the visor's own -cpu-profile and
// -sample, which fill the options and the two strings as they are parsed.
func visorFlags() (flags *flag.FlagSet, options *viewer.Options, cpuProfile, sampleName *string) {
	flags = flag.NewFlagSet("visor", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // the visor says what was wrong itself, with a code (InvalidFlag)
	flags.Usage = func() {}     // and lists the flags after it (printUsage)
	defaults := viewer.DefaultOptions()
	options = &defaults
	options.RegisterFlags(flags)
	cpuProfile = flags.String("cpu-profile", "", "write a CPU profile of the session to this file (go tool pprof)")
	sampleName = flags.String("sample", "", "open a built-in scene instead of a file: island or night")
	return flags, options, cpuProfile, sampleName
}

// run reads the command line's arguments, opens the scene and explores it, and gives the exit
// code. It is apart from main so that its deferred work, the CPU profile's end, is done before the
// program exits.
func run(arguments []string) int {
	flags, options, cpuProfile, sampleName := visorFlags()
	err := flags.Parse(arguments)
	if errors.Is(err, flag.ErrHelp) || err == nil && asksForHelpAfterTheScene(flags.Args()) {
		printUsage(flags)
		return 0 // the flags were listed, as asked
	}
	if err != nil {
		// Parse keeps only the words of a flag's error (it formats it with %v), so a code such
		// as viewer.not-positive is in the message but not in err's chain: the visor's own code
		// says that a flag was refused, and the words say which and why.
		fmt.Fprintln(os.Stderr, failure.Wrap(InvalidFlag, "", err))
		if name, found := fileNamedLikeAFlag(flags, arguments); found {
			fmt.Fprintf(os.Stderr, "%s is a file: to open it, put -- before it: visor -- %s\n", name, name)
		}
		printUsage(flags)
		return usageFailed
	}
	if *cpuProfile != "" {
		if err := profileClash(*cpuProfile, flags.Args(), options.Measure.CapturePath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return usageFailed
		}
		stop, err := startProfile(*cpuProfile)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return failed
		}
		defer stop()
	}
	return show(flags, *options, *sampleName)
}

// show opens the scene the flags name (a sample, or a file among the arguments) and shows it
// until the window closes, and gives the visor's exit status.
func show(flags *flag.FlagSet, options viewer.Options, sampleName string) int {
	loadingStarted := time.Now()
	world, name, err := openScene(sampleName, flags.Args())
	if errors.Is(err, NoScene) {
		printUsage(flags)
		return usageFailed
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return usageFailed
	}
	if sampleName == "" && isSameFile(options.Measure.CapturePath, name) {
		fmt.Fprintln(os.Stderr, failure.Wrap(CaptureIsTheScene, name, nil))
		return usageFailed
	}
	options.Measure.LoadingTime = time.Since(loadingStarted)
	if sea := water.SeaIn(world); sea != nil && options.Blocked == nil {
		options.Blocked = sea.Blocks(world) // the walker stays out of the sea
	}
	if err := viewer.Run(world, options, "Visor · "+name, nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return failed
	}
	return 0
}

// profileClash tells what a -cpu-profile path would be written over, before anything is: a file
// the arguments name (ProfileIsTheScene), even one refused later as extra, as the profile starts
// first; or the capture's PNG (ProfileIsTheCapture), which may not be there yet, so the paths
// are compared as well as the files.
func profileClash(profile string, arguments []string, capture string) error {
	for _, argument := range arguments {
		if isSameFile(profile, argument) {
			return failure.Wrap(ProfileIsTheScene, profile, nil)
		}
	}
	if capture != "" && (filepath.Clean(profile) == filepath.Clean(capture) || isSameFile(profile, capture)) {
		return failure.Wrap(ProfileIsTheCapture, profile, nil)
	}
	return nil
}

// isSameFile tells whether two paths name one file that is there, through a link or not.
func isSameFile(first, second string) bool {
	firstFile, errFirst := os.Stat(first)
	secondFile, errSecond := os.Stat(second)
	return errFirst == nil && errSecond == nil && os.SameFile(firstFile, secondFile)
}

// openScene builds the named sample, or loads the file given as the one argument. Anything more
// is refused (ExtraArguments), naming what was left over.
func openScene(sampleName string, arguments []string) (*scene.Scene, string, error) {
	switch {
	case sampleName != "" && len(arguments) > 0:
		return nil, "", failure.Wrap(ExtraArguments, strings.Join(arguments, " "), nil)
	case len(arguments) > 1:
		return nil, "", failure.Wrap(ExtraArguments, strings.Join(arguments[1:], " "), nil)
	case sampleName == "island":
		return sample.Island(), "island", nil
	case sampleName == "night":
		return sample.Night(), "island at night", nil
	case sampleName != "":
		return nil, "", failure.Wrap(UnknownSample, strconv.Quote(sampleName), nil)
	case len(arguments) == 0:
		return nil, "", NoScene
	}
	path := arguments[0]
	world, err := gltf.LoadScene(path, waterfile.NewReader())
	if err != nil {
		return nil, "", failure.Wrap(SceneNotLoaded, path, err)
	}
	return world, path, nil
}
