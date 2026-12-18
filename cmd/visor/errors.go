package main

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the visor prints before a window opens.
var (
	// InvalidFlag is a flag the visor does not know, or a value a flag refused; the flag's own
	// code, if it has one, is in the words that follow (flag.FlagSet.Parse keeps only those).
	InvalidFlag = failure.Define("visor.invalid-flag", "a flag is unknown or its value was refused")
	// UnknownSample is a -sample that is neither island nor night.
	UnknownSample = failure.Define("visor.unknown-sample", "the built-in samples are island and night")
	// NoScene is a command line that names neither a sample nor a scene file to open.
	NoScene = failure.Define("visor.no-scene", "name a scene file, or a sample with -sample")
	// ExtraArguments is a command line with something after its scene: a second scene, a file
	// beside -sample, or a flag after the scene, which Go's flag package reads as one more
	// argument (flags go before the scene). Its words name what was left over.
	ExtraArguments = failure.Define("visor.extra-arguments", "the visor opens one scene, with its flags before it")
	// CaptureIsTheScene is a -capture path that names the scene file shown, itself or through a
	// link: the PNG would be written over the scene.
	CaptureIsTheScene = failure.Define("visor.capture-is-the-scene", "the capture would be written over the scene")
	// ProfileIsTheScene is a -cpu-profile path that names the scene file to open, itself or
	// through a link: the profile would be written over the scene before it is read.
	ProfileIsTheScene = failure.Define("visor.profile-is-the-scene", "the CPU profile would be written over the scene")
	// ProfileIsTheCapture is a -cpu-profile path that is the -capture path: one file would be
	// written twice, and the frame would lose to the profile or the profile to the frame.
	ProfileIsTheCapture = failure.Define("visor.profile-is-the-capture", "the CPU profile and the capture would be one file")
	// SceneNotLoaded is a scene file gltf could not read; its cause says why.
	SceneNotLoaded = failure.Define("visor.scene-not-loaded", "the scene file cannot be loaded")
	// ProfileNotStarted is a -cpu-profile that cannot be written or started.
	ProfileNotStarted = failure.Define("visor.profile-not-started", "the CPU profile cannot be written")
)
