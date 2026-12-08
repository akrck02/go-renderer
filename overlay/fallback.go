package overlay

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/akrck02/go-renderer/overlay/internal/fontfiles"
)

// A character the program's fonts lack is drawn with one of the system's fonts (see
// overlay/internal/fontfiles, which finds and reads them).

// DefaultFontFolders are where the system's fonts are looked for by default, for characters the
// program's fonts lack: Android's own, or the usual folders of the desktop's system.
func DefaultFontFolders() []string {
	home, _ := os.UserHomeDir() // without a home folder, only the system's folders are searched
	switch runtime.GOOS {
	case "android":
		return []string{"/system/fonts", "/product/fonts"}
	case "darwin":
		return []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library", "Fonts")}
	case "windows":
		return []string{filepath.Join(os.Getenv("WINDIR"), "Fonts")}
	}
	return []string{"/usr/share/fonts", "/usr/local/share/fonts", filepath.Join(home, ".local", "share", "fonts"), filepath.Join(home, ".fonts")}
}

// systemFontSets keeps, for every list of folders, the system's fonts and colour emoji found in
// them, shared by every painter and measurer that looks there: a big font is read and parsed once.
var systemFontSets = struct {
	mutex sync.Mutex
	sets  map[string]systemFontSet
}{sets: map[string]systemFontSet{}}

type systemFontSet struct {
	fonts *fontfiles.Fallbacks
	emoji *emojiFont
}

// systemFontsIn returns the system's fonts and colour emoji in these folders, read when first used.
func systemFontsIn(folders []string) (*fontfiles.Fallbacks, *emojiFont) {
	key := strings.Join(folders, "\x00")
	systemFontSets.mutex.Lock()
	defer systemFontSets.mutex.Unlock()
	set, found := systemFontSets.sets[key]
	if !found {
		set = systemFontSet{fonts: fontfiles.NewFallbacks(folders), emoji: newEmojiFont(emojiSourceFor(folders))}
		systemFontSets.sets[key] = set
	}
	return set.fonts, set.emoji
}
