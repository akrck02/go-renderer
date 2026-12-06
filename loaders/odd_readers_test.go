package loaders

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
)

// Hunter q, round 112: readers given to ReadScene that misbehave: one that breaks halfway, one
// whose Len is no length.

// breaksHalfway gives the first half of a scene's bytes, then fails, as a download cut off does.
type breaksHalfway struct {
	content []byte
	read    int
}

// cutOff is the error breaksHalfway fails with.
var cutOff = errors.New("the connection was cut")

func (reader *breaksHalfway) Read(into []byte) (int, error) {
	half := len(reader.content) / 2
	if reader.read >= half {
		return 0, cutOff
	}
	count := copy(into, reader.content[reader.read:half])
	reader.read += count
	return count, nil
}

// A reader that breaks halfway is a file not read, with its cause kept for the program to see,
// not half a scene taken for a broken one (InvalidGLTF).
func TestAReaderThatBreaksHalfwayIsFileNotReadWithItsCause(test *testing.T) {
	document, data := sharedMeshTwice()
	path := writeGLB(test, document, data)
	content := readFileForTest(test, path)
	_, err := ReadScene(&breaksHalfway{content: content})
	if !errors.Is(err, FileNotRead) || !errors.Is(err, cutOff) {
		test.Errorf("a reader that broke halfway gave %v, want %s with its cause", err, FileNotRead.Name())
	}
}

// saysNegativeLength is a reader whose Len says less than nothing: a type with a Len of its own
// meaning, or a broken one.
type saysNegativeLength struct{ io.Reader }

func (saysNegativeLength) Len() int { return -1 }

// A Len that is no length is refused with a code, as a Len past the largest file is, not with a
// panic from making a list of that length.
func TestAReaderWhoseLenIsNegativeIsRefusedWithACode(test *testing.T) {
	test.Skip("hunter: readAllOf makes a list of whatever Len says, so a Len below zero panics with makeslice: len out of range (severity 1, regression c391961)")
	var err error
	panicked := func() (message string) {
		defer func() {
			if recovered := recover(); recovered != nil {
				message = fmt.Sprint(recovered)
			}
		}()
		_, err = ReadScene(saysNegativeLength{bytes.NewReader(nil)})
		return ""
	}()
	if panicked != "" || err == nil {
		test.Errorf("a negative Len gave %v and panicked with %q", err, panicked)
	}
}

// readFileForTest reads a file a test wrote.
func readFileForTest(test *testing.T, path string) []byte {
	test.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	return content
}
