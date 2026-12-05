package main

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the visor prints before a window opens.
var (
	// UnknownSample is a -sample that is neither island nor night.
	UnknownSample = failure.Define("visor.unknown-sample", "the built-in samples are island and night")
	// ProfileNotStarted is a -cpu-profile that cannot be written or started.
	ProfileNotStarted = failure.Define("visor.profile-not-started", "the CPU profile cannot be written")
)
