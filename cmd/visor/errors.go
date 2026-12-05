package main

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the visor prints before a window opens.
var (
	// InvalidFlag is a flag the visor does not know, or a value a flag refused; the flag's own
	// code, if it has one, is in the words that follow (flag.FlagSet.Parse keeps only those).
	InvalidFlag = failure.Define("visor.invalid-flag", "a flag is unknown or its value was refused")
	// UnknownSample is a -sample that is neither island nor night.
	UnknownSample = failure.Define("visor.unknown-sample", "the built-in samples are island and night")
	// ProfileNotStarted is a -cpu-profile that cannot be written or started.
	ProfileNotStarted = failure.Define("visor.profile-not-started", "the CPU profile cannot be written")
)
