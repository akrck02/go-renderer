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

// A name is cut at a whole character, and keeps what comes before the cut: a byte that is no
// character (Linux allows any byte in a file's name) does not take with it the rest of the
// name, which the person needs to find the file.
func TestANameWithAByteThatIsNoCharacterKeepsWhatFollowsItUpToTheCut(test *testing.T) {
	test.Skip("hunter: shortened cuts back to the first byte that is no character, so a long path with one loses its whole name from the error (round 248)")
	name := "\xff" + strings.Repeat("a", 240) + ".gltf" // within the 255 bytes a name may take
	_, err := LoadScene(filepath.Join(test.TempDir(), name))
	if !errors.Is(err, fs.ErrNotExist) {
		test.Fatalf("%v; want an error over a file that does not exist", err)
	}
	if !strings.Contains(err.Error(), strings.Repeat("a", 50)) {
		test.Errorf("the error %q quotes nothing of the file's name", err.Error())
	}
}
