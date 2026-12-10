package java

import (
	"slices"
	"strings"
	"testing"
)

// A class is loaded by its full name and compiled from the path its source is given at: the name,
// the path and the source's own package and class must agree, and the tool must be given the
// source, or Android finds no class when Go asks for it.
func TestEveryClassIsWhereItsNameSaysAndIsCompiled(test *testing.T) {
	for _, class := range []struct{ name, path, source string }{
		{ScreenReaderClass, ScreenReaderPath, ScreenReader},
		{EmojiPictureClass, EmojiPicturePath, EmojiPicture},
		{FileChooserClass, FileChooserPath, FileChooser},
		{ActivityClass, ActivityPath, Activity},
	} {
		packageName, shortName, _ := cutLast(class.name, ".")
		if class.path != strings.ReplaceAll(class.name, ".", "/")+".java" ||
			!strings.Contains(class.source, "package "+packageName+";") ||
			!strings.Contains(class.source, "class "+shortName+" ") {
			test.Errorf("%s: the class's package, name and path %s disagree", class.name, class.path)
		}
		if !slices.Contains(Sources, Source{Path: class.path, Text: class.source}) {
			test.Errorf("%s: the tool is not given the class to compile", class.name)
		}
	}
}

// cutLast slices text around the last separator.
func cutLast(text, separator string) (before, after string, found bool) {
	index := strings.LastIndex(text, separator)
	if index < 0 {
		return text, "", false
	}
	return text[:index], text[index+len(separator):], true
}
