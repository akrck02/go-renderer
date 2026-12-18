package fontfiles

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/akrck02/go-renderer/failure"
	"golang.org/x/image/font/opentype"
)

// Font is a font file's bytes, read whole, and which font of it is meant: its place in a
// collection (.ttc), 0 for a file of one font.
type Font struct {
	Data  []byte
	Index int
}

// InterfaceFonts are the fonts a system draws its own interface with, and the one it reads code
// in (Mono); a font not found has no Data.
type InterfaceFonts struct {
	Regular, Bold, Mono Font
}

// InterfaceFontsIn are the interface fonts of a system (as runtime.GOOS names it) found by their
// file names in folders; found is false when no known interface font is there. Mono is the first
// monospaced font of the system's found, whether or not the interface's is.
func InterfaceFontsIn(folders []string, system string) (fonts InterfaceFonts, found bool) {
	fonts.Regular, fonts.Bold, found = interfaceFontsIn(folders, systemFaces[system])
	fonts.Mono = Font{Data: monoFontIn(folders, systemMonoFaces[system])}
	return fonts, found
}

// Parse reads the font a file's bytes hold at index: the file's only font, or the one at its index
// in a collection. A font it refuses, a painter cannot draw with.
func Parse(data []byte, index int) (*opentype.Font, error) {
	collection, err := opentype.ParseCollection(data)
	if err != nil {
		return nil, failure.Wrap(notAFont, "", err)
	}
	font, err := collection.Font(index)
	if err != nil {
		return nil, failure.Wrap(notAFont, fmt.Sprintf("no font at %d", index), err)
	}
	return font, nil
}

// systemFace is one interface font a system ships: its regular and bold files, as names to find in
// the font folders.
type systemFace struct {
	regular, bold string
}

// systemFaces are the interface fonts of each system, the most usual first: what a web page's
// system-ui is drawn with there.
var systemFaces = map[string][]systemFace{
	"android": {{"Roboto-Regular.ttf", "Roboto-Bold.ttf"}},
	"darwin":  {{"SFNS.ttf", "SFNS.ttf"}, {"HelveticaNeue.ttc", "HelveticaNeue.ttc"}},
	"ios":     {{"SFUI.ttf", "SFUI.ttf"}},
	"windows": {{"segoeui.ttf", "segoeuib.ttf"}},
	"linux": {
		{"AdwaitaSans-Regular.ttf", "AdwaitaSans-Regular.ttf"},
		{"DejaVuSans.ttf", "DejaVuSans-Bold.ttf"},
		{"NotoSans-Regular.ttf", "NotoSans-Bold.ttf"},
		{"Cantarell-Regular.otf", "Cantarell-Bold.otf"},
	},
}

// systemMonoFaces are the monospaced fonts each system reads code in (its terminal's, its code
// editor's), the most usual first.
var systemMonoFaces = map[string][]string{
	"android": {"DroidSansMono.ttf"},
	"darwin":  {"SFNSMono.ttf"},
	"windows": {"consola.ttf"},
	"linux":   {"AdwaitaMono-Regular.ttf", "DejaVuSansMono.ttf", "NotoSansMono-Regular.ttf"},
}

// monoFontIn reads the first of these monospaced fonts found in folders; nil when there is none.
func monoFontIn(folders []string, names []string) []byte {
	for _, name := range names {
		if found := findFontFile(folders, name); found != nil {
			return found
		}
	}
	return nil
}

// interfaceFontsIn are the regular and bold of the first face whose files are both found.
func interfaceFontsIn(folders []string, faces []systemFace) (regular, bold Font, found bool) {
	for _, face := range faces {
		regular := findFontFile(folders, face.regular)
		bold := regular
		// A variable font holds every weight in one file, often a large one: read it once.
		if face.bold != face.regular {
			bold = findFontFile(folders, face.bold)
		}
		if regular == nil || bold == nil {
			continue
		}
		return Font{Data: regular}, Font{Data: bold}, true
	}
	return Font{}, Font{}, false
}

// readableFontFile reads a font file and gives its bytes when a painter can read the font at index
// in it (see Parse): what overlay.SystemFonts hands out, a painter takes. A file it cannot read, or
// one x/image refuses (some CJK fonts have a table off the four-byte boundary it asks for), gives
// nil. The file is read whole, not mapped: the bytes are handed out as Fonts, read unguarded by
// whoever takes them, and a mapped file written over on disk would end the program the next time
// a glyph of it is read (see ReadMapped).
func readableFontFile(path string, index int) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if _, err := Parse(data, index); err != nil {
		return nil
	}
	return data
}

// findFontFile reads the first file called name under any of folders that a painter can read;
// nil when there is none.
func findFontFile(folders []string, name string) []byte {
	for _, folder := range folders {
		var found []byte
		// A folder that cannot be walked is skipped: the next one may hold the font.
		_ = filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || entry.Name() != name {
				return nil
			}
			found = readableFontFile(path, 0) // a collection's first font, as no index is known
			if found == nil {
				return nil // unreadable: keep looking
			}
			return filepath.SkipAll
		})
		if found != nil {
			return found
		}
	}
	return nil
}
