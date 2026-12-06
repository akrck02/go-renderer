package loaders

import (
	"io"
	"math"
	"os"
	"strconv"

	"github.com/akrck02/go-renderer/failure"
)

// largestFileBytes is the largest file the loader reads: the longest slice a 32-bit program (the
// browser's WebAssembly, the 3DS) can hold. A scene, buffer or picture larger than that is not one
// a renderer could show anyway.
const largestFileBytes = math.MaxInt32

// readWholeFile reads a file of the scene, named by what in errors. Only a regular file is read:
// a device such as /dev/zero never ends, and os.ReadFile read it until the process ran out of
// memory; a pipe blocks its opening until something writes to it. The file is read up to the
// size it had when opened, so one that grows meanwhile is not followed.
func readWholeFile(path, what string) ([]byte, error) {
	information, err := os.Stat(path)
	if err := checkRegularFile(information, err, what); err != nil { // before opening, which blocks on a pipe
		return nil, err
	}
	opened, err := os.Open(path)
	if err != nil {
		return nil, failure.Wrap(FileNotRead, what, err)
	}
	defer opened.Close() // only read: closing has nothing to report
	information, err = opened.Stat()
	if err := checkRegularFile(information, err, what); err != nil { // the path may have changed since
		return nil, err
	}
	content := make([]byte, information.Size())
	if _, err := io.ReadFull(opened, content); err != nil {
		return nil, failure.Wrap(FileNotRead, what, err)
	}
	return content, nil
}

// checkRegularFile refuses what a stat of a file named what found, unless it is a regular file
// the loader may read.
func checkRegularFile(information os.FileInfo, err error, what string) error {
	switch {
	case err != nil:
		return failure.Wrap(FileNotRead, what, err)
	case !information.Mode().IsRegular():
		return failure.Wrap(NotAFile, what+" is "+kindOf(information.Mode()), nil)
	case information.Size() > largestFileBytes:
		return failure.Wrap(FileTooLarge, what+" ("+strconv.FormatInt(information.Size(), 10)+" bytes)", nil)
	}
	return nil
}

// kindOf names what is not a regular file, for an error.
func kindOf(mode os.FileMode) string {
	switch {
	case mode.IsDir():
		return "a folder"
	case mode&os.ModeNamedPipe != 0:
		return "a pipe"
	case mode&os.ModeDevice != 0:
		return "a device"
	case mode&os.ModeSocket != 0:
		return "a socket"
	}
	return "not a regular file"
}
