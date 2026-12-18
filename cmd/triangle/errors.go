package main

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the triangle prints before a window opens, for a command line it refuses.
var (
	// UnknownBackend is a -backend that names none of the backends; its words give the name.
	UnknownBackend = failure.Define("triangle.unknown-backend", "the backends are opengl, software, vulkan, metal and webgpu")
	// ExtraArguments is a command line with something after its flags: the triangle opens no
	// file, and a flag after a word is read as one more word. Its words name what was left over.
	ExtraArguments = failure.Define("triangle.extra-arguments", "the triangle takes only flags")
)
