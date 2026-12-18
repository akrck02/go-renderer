package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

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
