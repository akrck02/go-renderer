package main

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the visor prints before a window opens.
var (
	// InvalidFlag is a flag the visor does not know, or a value a flag refused; the flag's own
	// code, if it has one, is in the words that follow (flag.FlagSet.Parse keeps only those).
	InvalidFlag = failure.Define("visor.invalid-flag", "a flag is unknown or its value was refused")
	// UnknownSample is a -sample that is neither island nor night.
	UnknownSample = failure.Define("visor.unknown-sample", "the built-in samples are island and night")
	// NoScene is a command line that names neither a sample nor one scene file to open.
	NoScene = failure.Define("visor.no-scene", "name a scene file, or a sample with -sample")
	// SceneNotLoaded is a scene file the loaders could not read; its cause says why.
	SceneNotLoaded = failure.Define("visor.scene-not-loaded", "the scene file cannot be loaded")
	// ProfileNotStarted is a -cpu-profile that cannot be written or started.
	ProfileNotStarted = failure.Define("visor.profile-not-started", "the CPU profile cannot be written")
)
