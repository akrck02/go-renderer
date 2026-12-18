package overlay

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/overlay/internal/colourfont"
	"github.com/akrck02/go-renderer/overlay/internal/fontfiles"
	scaling "golang.org/x/image/draw"
)

// newFontFileEmoji reads the colour emoji fonts in these folders, when the first emoji is drawn.
func newFontFileEmoji(folders []string) *fontFileEmoji {
	return &fontFileEmoji{folders: slices.Clone(folders)}
}

// fontFileEmoji is the system's colour emoji fonts in some folders, read the first time an emoji
// is drawn.
type fontFileEmoji struct {
	folders  []string
	files    []emojiFile                // every colour font file found, the plainest first
	decoded  map[decodedKey]image.Image // each font's pictures decoded, by the font and character
	searched bool
}

// decodedKey names an emoji's picture decoded from one font: the first font with the emoji can
// change (a file read once cp has written it whole comes before the one for flags), and a picture
// is only drawn with its own font's metrics.
type decodedKey struct {
	font      *colourfont.Font
	character rune
}

// emojiFile is a colour emoji font file, and its font once it could be read. One that could not
// (cp was still writing it, or it is no font) is tried again once its size or time changes.
type emojiFile struct {
	path     string
	font     *colourfont.Font // nil until it could be read
	size     int64            // the file's size and time when it was last tried
	modified time.Time
}

// emoji decodes an emoji's picture from the first colour font that has it, at a size in pixels.
func (files *fontFileEmoji) emoji(character rune, size int) (*emojiGlyph, emojiAnswer) {
	files.find()
	return files.make(character, size)
}

// find looks for the system's colour emoji fonts the first time, and reads those not read yet.
// Android 13 and later draw their own emoji from vector outlines (COLRv1), which are not read
// here; they keep the pictures too, in NotoColorEmojiLegacy, for programs like this one.
func (files *fontFileEmoji) find() {
	if !files.searched {
		files.searched, files.decoded = true, map[decodedKey]image.Image{}
		for _, path := range colourEmojiFiles(files.folders) {
			files.files = append(files.files, emojiFile{path: path})
		}
	}
	for index := range files.files {
		if files.files[index].font == nil {
			files.files[index].read()
		}
	}
}

// read reads the file's font, unless the file is as it was when it last could not be: a file
// that stays unreadable costs a look at its size and time, not a read.
func (file *emojiFile) read() {
	information, err := os.Stat(file.path)
	if err != nil || (information.Size() == file.size && information.ModTime().Equal(file.modified)) {
		return // gone, or unchanged since it last failed: tried again once it changes
	}
	file.size, file.modified = information.Size(), information.ModTime()
	data, release, err := fontfiles.MapFile(file.path) // kept for as long as the program draws once read
	if err != nil {
		return // an emoji file that cannot be opened is passed over, as one that is gone; tried again once it changes
	}
	if !fontfiles.ReadMapped(func() { file.font, err = colourfont.Parse(data) }) || err != nil {
		// colourfont.invalid, or the file cut short under the read: its emoji come from the next
		// file, or are drawn as text, which is the fallback, not a fault to tell
		file.font = nil
		release()
	}
}

// unread tells whether a colour font file found could not be read yet: an emoji none of the others
// has may be in it.
func (files *fontFileEmoji) unread() bool {
	return slices.ContainsFunc(files.files, func(file emojiFile) bool { return file.font == nil })
}

// colourEmojiFiles are the font files named as colour emoji, the whole set first, the one for
// flags alone last.
func colourEmojiFiles(folders []string) []string {
	var found []string
	for _, folder := range folders {
		// A folder that cannot be walked is skipped: another may hold the emoji.
		_ = filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return nil // an entry that cannot be read is skipped, and the walk goes on
			}
			name := fontfiles.PlainName(path)
			if !entry.IsDir() && fontfiles.HasFontExtension(path) && strings.Contains(name, "emoji") && (strings.Contains(name, "color") || strings.Contains(name, "colour")) {
				found = append(found, path)
			}
			return nil
		})
	}
	slices.SortStableFunc(found, func(first, second string) int {
		return emojiFilePenalty(fontfiles.PlainName(first)) - emojiFilePenalty(fontfiles.PlainName(second))
	})
	return found
}

func emojiFilePenalty(name string) int {
	penalty := 0
	if strings.Contains(name, "flags") {
		penalty++
	}
	return penalty
}

// make decodes an emoji's PNG, once, from the first font that has it, and scales it to a size.
// The fonts are mapped: they are read through fontfiles.ReadMapped, and an emoji whose file was
// cut shorter on disk is not drawn, for now (emojiUnread).
func (files *fontFileEmoji) make(character rune, size int) (*emojiGlyph, emojiAnswer) {
	var picture colourfont.Picture
	var decoded image.Image
	if !fontfiles.ReadMapped(func() { picture, decoded = files.pictureOf(character) }) {
		return nil, emojiUnread
	}
	if decoded == nil && files.unread() {
		return nil, emojiUnread
	}
	if decoded == nil || picture.Width > largestGlyphInEms || picture.Height > largestGlyphInEms {
		return nil, emojiMissing // no picture, or a broken font's, which would scale to gigabytes
	}
	pixels := float32(size)
	width, height := max(int(picture.Width*pixels+0.5), 1), max(int(picture.Height*pixels+0.5), 1)
	scaled := image.NewNRGBA(image.Rect(0, 0, width, height))
	scaling.CatmullRom.Scale(scaled, scaled.Bounds(), decoded, decoded.Bounds(), scaling.Src, nil)
	return &emojiGlyph{picture: draw2d.NewImage(scaled), left: picture.Left * pixels, top: picture.Top * pixels,
		advance: picture.Advance * pixels, pixelWidth: width, pixelHeight: height}, emojiFound
}

// pictureOf is an emoji's picture in the first font that has it, and its PNG, decoded the first
// time it is asked for; no PNG when no font has the emoji or its PNG cannot be decoded.
func (files *fontFileEmoji) pictureOf(character rune) (colourfont.Picture, image.Image) {
	for _, file := range files.files {
		if file.font == nil {
			continue
		}
		picture, found := file.font.Picture(character)
		if !found {
			continue
		}
		key := decodedKey{file.font, character}
		if decoded, known := files.decoded[key]; known {
			return picture, decoded
		}
		decoded, err := picture.Decode()
		if err != nil {
			return picture, nil
		}
		files.decoded[key] = decoded
		return picture, decoded
	}
	return colourfont.Picture{}, nil
}
