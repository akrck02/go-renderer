# platform/android/java

```go
import "github.com/akrck02/go-renderer/platform/android/java"
```

> Built only with `GOOS=android`.

Package java holds the Java a go-renderer program for Android carries,
as source, for the tool that packages it. That tool compiles the source against
the platform's android.jar and puts the classes in the package's classes.dex.
Everything else runs in Go and C; this is the part Android only offers to Java:
  - a screen reader's view of the window (ScreenReader.java);
  - a view the on-screen keyboard types in (TextInput.java);
  - the phone's own emoji (EmojiPicture.java);
  - its file chooser (FileChooser.java);
  - the activity keeping the intent of a touched notification (Activity.java).

### Constants and variables

```go
const (
	ScreenReaderClass = "io.github.akrck02.gorenderer.ScreenReader"
	ScreenReaderPath  = "io/github/akrck02/gorenderer/ScreenReader.java"
)
```

ScreenReaderClass is the class's full name, as a class loader finds it, and ScreenReaderPath is where its source goes for javac, under the folder it compiles from.

```go
const (
	EmojiPictureClass = "io.github.akrck02.gorenderer.EmojiPicture"
	EmojiPicturePath  = "io/github/akrck02/gorenderer/EmojiPicture.java"
)
```

EmojiPictureClass is the class's full name, as a class loader finds it, and EmojiPicturePath is where its source goes for javac.

```go
const (
	FileChooserClass = "io.github.akrck02.gorenderer.FileChooser"
	FileChooserPath  = "io/github/akrck02/gorenderer/FileChooser.java"
)
```

FileChooserClass is the class's full name, as a class loader finds it, and FileChooserPath is where its source goes for javac.

```go
const (
	ActivityClass = "io.github.akrck02.gorenderer.Activity"
	ActivityPath  = "io/github/akrck02/gorenderer/Activity.java"
)
```

ActivityClass is the activity's full name, for the manifest, and ActivityPath where its source goes for javac.

```go
const TextInputPath = "io/github/akrck02/gorenderer/TextInput.java"
```

TextInputPath is where TextInput's source goes for javac.

```go
var Activity string
```

Activity is Activity.java: Android's NativeActivity keeping the intent that brings it back to the front, so a touched notification's target reaches a program already open.

```go
var EmojiPicture string
```

EmojiPicture is EmojiPicture.java: an emoji drawn with the phone's own emoji font.

```go
var FileChooser string
```

FileChooser is FileChooser.java: Android's document chooser, opened for Go, which hands back the files the person chose.

```go
var ScreenReader string
```

ScreenReader is ScreenReader.java: what TalkBack reads of the window.

```go
var Sources = []Source{{ScreenReaderPath, ScreenReader}, {TextInputPath, TextInput}, {EmojiPicturePath, EmojiPicture},
```

```go
var TextInput string
```

TextInput is TextInput.java: the view the on-screen keyboard types in, standing in for a field the program draws.

### Source

Source is one Java file a program carries: where it goes for javac, and what it holds.

```go
type Source struct {
	Path, Text string
}
```

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
