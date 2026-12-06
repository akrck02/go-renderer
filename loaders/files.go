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

// readAllOf reads a reader's whole content, named by what in errors, up to largestFileBytes, as
// readWholeFile does a file's: one that never ends is refused (FileTooLarge) instead of taking
// the machine's memory. A reader that knows its length (bytes.Reader, strings.Reader: a scene the
// program embeds) is read into a list made at that length, up to trustedLengthBytes, so it is
// read in one piece: io.ReadAll doubled its list as it went, and read a 15 MB scene into 36 MB
// and half again the time. The length is only a first guess: past it the list grows as the
// content comes, so a Len that lies costs no more than trustedLengthBytes, and one below zero is
// refused (FileNotRead).
func readAllOf(reader io.Reader, what string) ([]byte, error) {
	firstGuess := unknownLengthGuess
	if sized, known := reader.(interface{ Len() int }); known {
		length := sized.Len()
		switch {
		case length < 0:
			return nil, failure.Wrap(FileNotRead, what+": its reader says it holds "+strconv.Itoa(length)+" bytes", nil)
		case length > largestFileBytes:
			return nil, failure.Wrap(FileTooLarge, what+" ("+strconv.Itoa(length)+" bytes)", nil)
		}
		firstGuess = min(length, trustedLengthBytes)
	}
	// one more byte than the guess, so the read that finds the end needs no larger list
	content, err := readGrowing(io.LimitReader(reader, largestFileBytes+1), make([]byte, 0, firstGuess+1))
	if err != nil {
		return nil, failure.Wrap(FileNotRead, what, err)
	}
	if len(content) > largestFileBytes {
		return nil, failure.Wrap(FileTooLarge, what+" (more than "+strconv.Itoa(largestFileBytes)+" bytes)", nil)
	}
	return content, nil
}

const (
	// trustedLengthBytes is the most a reader's Len makes the loader set aside before its bytes
	// come: larger content still loads, its list growing as it comes.
	trustedLengthBytes = 64 << 20
	// unknownLengthGuess is the list a reader that does not say its length is first read into,
	// as io.ReadAll starts with.
	unknownLengthGuess = 512
)

// readGrowing appends what reader gives to content until it ends, growing the list only when it
// is full, as io.ReadAll does.
func readGrowing(reader io.Reader, content []byte) ([]byte, error) {
	for {
		if len(content) == cap(content) {
			content = append(content, 0)[:len(content)]
		}
		count, err := reader.Read(content[len(content):cap(content)])
		content = content[:len(content)+count]
		if err == io.EOF {
			return content, nil
		}
		if err != nil {
			return nil, err
		}
	}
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
