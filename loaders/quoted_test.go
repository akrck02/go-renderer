package loaders

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// An error that quotes a long name is cut at a whole character, and still unwraps to the error
// underneath: a program asking whether a scene's file was missing gets its answer, however long
// the file's name.
func TestAnErrorQuotingALongNameIsCutAndStillUnwraps(test *testing.T) {
	name := strings.Repeat("ñ", 100) + ".gltf" // two bytes a character, so a cut may fall inside one
	_, err := LoadScene(filepath.Join(test.TempDir(), name))
	if !errors.Is(err, FileNotRead) || !errors.Is(err, fs.ErrNotExist) {
		test.Fatalf("%v; want %s over a file that does not exist", err, FileNotRead.Name())
	}
	if message := err.Error(); len(message) > 4*largestQuotedBytes || !utf8.ValidString(message) {
		test.Errorf("an error of %d bytes, valid UTF-8 %v; want a few words cut at a whole character",
			len(message), utf8.ValidString(message))
	}
}
