// Package failure gives every error Go Renderer returns a code: a stable name, as
// "loaders.file-not-read", that a program can check and a person can search for.
//
// A code is declared once, as a package-level variable, and is itself an error:
//
//	var FileNotRead = failure.Define("loaders.file-not-read", "a file of the scene could not be read")
//
// Returning the code alone allocates nothing and comparing it is comparing two pointers, as
// cheap as Go's own sentinel errors. When the error needs its details (which file, what went
// wrong underneath), Wrap makes one error with them; that happens while loading or building,
// never in a frame.
//
// Callers check an error by its code, wrapped or not:
//
//	if failure.Is(err, gltf.FileNotRead) { … }
//
// errors.Is works the same way, since an error made by Wrap answers to its code.
package failure

import (
	"cmp"
	"errors"
)

// Code is a kind of error: its stable name and what it means. Declare codes with Define.
type Code struct {
	name    string
	meaning string
}

// Define declares a code. The name is the package's name, a dot and the error in a few words
// joined by dashes; the meaning says what went wrong, for a person.
func Define(name, meaning string) *Code {
	return &Code{name: name, meaning: meaning}
}

// Name is the code's stable name, as "loaders.file-not-read".
func (code *Code) Name() string { return code.name }

// Error is the code's name and meaning: a code is an error on its own.
func (code *Code) Error() string { return code.name + ": " + code.meaning }

// Error is a coded error with its details: what the code means here, and the error underneath.
type Error struct {
	Code    *Code
	Details string // what is particular to this error: a file, a name
	Cause   error  // the error underneath, if any
}

// Wrap makes an error of a code with its details and the error underneath (nil if none). Given no
// code, by mistake, it gives noCode rather than an error whose Error panics.
func Wrap(code *Code, details string, cause error) error {
	return &Error{Code: cmp.Or(code, noCode), Details: details, Cause: cause}
}

// noCode is the code of an error wrapped with none.
var noCode = Define("failure.no-code", "an error was made without its code")

// Error is the code's name, the details, and the error underneath.
func (failed *Error) Error() string {
	message := failed.Code.name
	if failed.Details != "" {
		message += ": " + failed.Details
	}
	if failed.Cause != nil {
		message += ": " + failed.Cause.Error()
	}
	return message
}

// Unwrap is the error underneath, so errors.Is and errors.As reach it.
func (failed *Error) Unwrap() error { return failed.Cause }

// Is tells whether the error has a code: errors.Is(err, code) asks it.
func (failed *Error) Is(target error) bool {
	code, isCode := target.(*Code)
	return isCode && failed.Code == code
}

// Is tells whether an error, or any error it wraps, has a code.
func Is(err error, code *Code) bool { return errors.Is(err, code) }

// CodeOf is the code of an error, the outermost one that has one; nil for an error without a
// code (one from outside Go Renderer).
//
// It walks the chain itself, outermost first, rather than asking errors.As once for each kind of
// coded error (which would find a bare code deep down before an outer Error), and without a
// pointer to a local, which would cost an allocation.
func CodeOf(err error) *Code {
	for err != nil {
		switch coded := err.(type) {
		case *Code:
			return coded
		case *Error:
			return coded.Code
		case interface{ Unwrap() []error }: // errors.Join: the first of its errors that has a code
			for _, each := range coded.Unwrap() {
				if code := CodeOf(each); code != nil {
					return code
				}
			}
			return nil
		}
		err = errors.Unwrap(err)
	}
	return nil
}
