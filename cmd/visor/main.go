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
	"os/signal"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/loaders"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewer"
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

// run reads the command line's arguments, opens the scene and explores it, and gives the exit
// code. It is apart from main so that its deferred work, the CPU profile's end, is done before the
// program exits.
func run(arguments []string) int {
	flags := flag.NewFlagSet("visor", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // the visor says what was wrong itself, with a code (InvalidFlag)
	flags.Usage = func() {}     // and lists the flags after it, below
	options := viewer.DefaultOptions()
	options.RegisterFlags(flags)
	cpuProfile := flags.String("cpu-profile", "", "write a CPU profile of the session to this file (go tool pprof)")
	sampleName := flags.String("sample", "", "open a built-in scene instead of a file: island or night")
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
		stop, err := startProfile(*cpuProfile)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return failed
		}
		defer stop()
	}
	return show(flags, options, *sampleName)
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
	options.Measure.LoadingTime = time.Since(loadingStarted)
	if err := viewer.Run(world, options, "Visor · "+name, nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return failed
	}
	return 0
}

// printUsage says how the visor is run, and lists its flags, on the standard error.
func printUsage(flags *flag.FlagSet) {
	fmt.Fprintln(os.Stderr, "usage: visor [flags] scene.glb (or -sample island)")
	flags.SetOutput(os.Stderr)
	flags.PrintDefaults()
	flags.SetOutput(io.Discard)
}

// helpFlags are the words with which Go's flag package lists the flags.
var helpFlags = []string{"-h", "-help", "--h", "--help"}

// asksForHelpAfterTheScene reports whether a help flag came after the scene, among the arguments
// Parse left: a person who typed the scene and then asked how to go on wants the flags listed,
// not refused as an extra argument. The first left over is the scene, which after "--" may be a
// file named -h.
func asksForHelpAfterTheScene(leftOver []string) bool {
	if len(leftOver) < 2 {
		return false
	}
	for _, argument := range leftOver[1:] {
		if slices.Contains(helpFlags, argument) {
			return true
		}
	}
	return false
}

// fileNamedLikeAFlag finds the argument Parse refused as a flag it does not define, when it
// names a file that is there, such as -scene.glb: Go reads it as a flag, and only "--" before it
// opens it. It walks the arguments as Parse does, so a flag's value (-capture -shot.png) is never
// taken for the refused one.
func fileNamedLikeAFlag(flags *flag.FlagSet, arguments []string) (string, bool) {
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		if argument == "--" || argument == "-" || !strings.HasPrefix(argument, "-") {
			return "", false // the flags end here
		}
		name, _, hasValue := strings.Cut(strings.TrimLeft(argument, "-"), "=")
		defined := flags.Lookup(name)
		if defined == nil {
			if _, err := os.Stat(argument); err != nil {
				return "", false // no such file: the flag was only mistyped
			}
			return argument, true
		}
		if !hasValue && !isBoolFlag(defined) {
			index++ // the next argument is this flag's value
		}
	}
	return "", false
}

// isBoolFlag reports whether a flag takes no value after it, as Go's flag package tells.
func isBoolFlag(defined *flag.Flag) bool {
	boolean, tells := defined.Value.(interface{ IsBoolFlag() bool })
	return tells && boolean.IsBoolFlag()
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
	world, err := loaders.LoadScene(path)
	if err != nil {
		return nil, "", failure.Wrap(SceneNotLoaded, path, err)
	}
	return world, path, nil
}

// startProfile records where the processor spends its time until the returned function is called,
// or until Ctrl-C (SIGINT) or SIGTERM ends the visor with the interrupted or terminated code: a
// session started from a terminal, or by a script with a timeout, is usually ended that way, and
// what was measured until then is what the profile is for.
func startProfile(path string) (func(), error) {
	file, err := os.Create(path)
	if err != nil {
		return nil, failure.Wrap(ProfileNotStarted, path, err)
	}
	if err := pprof.StartCPUProfile(file); err != nil {
		file.Close() // the profile's own failure is the one worth reporting
		return nil, failure.Wrap(ProfileNotStarted, path, err)
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt, syscall.SIGTERM)
	var once sync.Once
	stop := func() {
		once.Do(func() {
			signal.Stop(interrupts) // no signal is sent to it after this, so it can be closed
			close(interrupts)
			pprof.StopCPUProfile()
			file.Close() // the profile has its bytes; a close failure cannot be reported on any exit
		})
	}
	go func() {
		if received, interruptedNow := <-interrupts; interruptedNow {
			stop()
			os.Exit(exitCodeOf(received))
		}
	}()
	return stop, nil
}

// exitCodeOf is the exit code of a session a signal ended: terminated for SIGTERM, interrupted
// for Ctrl-C.
func exitCodeOf(received os.Signal) int {
	if received == syscall.SIGTERM {
		return terminated
	}
	return interrupted
}
