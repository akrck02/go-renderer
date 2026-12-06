# 📱 On Android

**Status:** in development. Package `android` runs a Go Renderer program as an Android application:
Go UI's interfaces, and the 3D scene under them, draw on an Android 16 emulator and on a Pixel 6
Pro. There is no golang.org/x/mobile: the program is a shared library that Android's own
`NativeActivity` loads, and the only Java is five small classes for what Android offers only to
Java (package `android/java`). Go UI's `docs/android.md` has the screenshots, the build and what
was tested.

## How it fits together

<p align="center">
  <img alt="Your program runs in a NativeActivity (package android: its window, touches, a drawing thread) and draws through gles, the renderers written once in GLSL ES 1.00 over gles.Functions, shared with the browser canvas" src="../images/platforms.svg" width="880">
</p>

| Layer | What it does |
|---|---|
| Your program | The same code as on the desktop and in a browser |
| Go UI window | `window.Run`: an interface, and a scene under it |
| `android` | The activity, its window and touches, a thread that draws (this package) |
| `gles` | `FlatRenderer` and `SceneRenderer`, over `gles.Functions` (shared with browsers) |
| Android | `NativeActivity` loads the program, a shared library built with the NDK |

| Piece | Where |
|---|---|
| The library's entry point and the activity's callbacks, EGL, the screen's density | `android/activity.c` |
| The activity's news, handed to the drawing thread; starting main | `android/activity.go`, `android/callmain` |
| The window's drawing thread: waiting, the frame cap, steps and frames | `android/loop.go` |
| Touches and a hardware keyboard | `android/input.go`; fingers as the pointer in `input.TouchPointer` |
| OpenGL ES, called directly | `android/gl.go` |
| Running without a window, for a headset (OpenXR) | `android/headset.go`, `android/headset.c` |
| The system's bars and theme, and the wallpaper's palettes, through JNI | `android/system.c`, `android/palettes.go` |
| The clipboard, links, sharing and the text size | `android/services.go`, `services.c` |
| Notifications | `android/notify.go`, `notify.c`, `android/java/Activity.java` |
| Buzzes | `android/feeling.go`, `android/feedback.go` |
| What a screen reader (TalkBack) reads, and what it asks | `android/screenreader.go`, `screenreader.c`, `android/java/ScreenReader.java` |
| The text the on-screen keyboard edits: words, suggestions, the word being composed | `android/keyboard.go`, `android/textinput.go`, `textinput.c`, `android/java/TextInput.java` |
| The emoji no font file has, drawn by Android | `android/emoji.go`, `emoji_picture.go`, `emoji.c`, `android/java/EmojiPicture.java` |
| Choosing files | `android/files.go`, `files_chosen.go`, `files.c`, `android/java/FileChooser.java` |
| The rotation sensor | `android/rotation_sensor.go`, `rotation.go`, `rotation.c` |
| Films | `android/video.go`, `video.c`, `android/yuv.go` |
| Android's log | `android/log.go` |

**Starting.** Android loads the library and calls `ANativeActivity_onCreate`. Go does not run
`main.main` in a shared library by itself, so the first time the library finds it by name and calls
it (`callmain`, a few lines of assembly: a package with cgo cannot hold Go assembly). It also hands Go
the application's own folder, which becomes `os.TempDir`: the Go runtime read the environment when
the library loaded, before C could set it. `Run` (a phone's window) and `RunHeadset` (a headset,
below) must be called from `main`.

**One drawing thread.** Android calls the activity's callbacks on its own interface thread; they are
handed to a thread of the program's own, which holds the OpenGL ES context and an Android looper. The
looper wakes it for touches (the input queue is attached to it, so the looper is prepared to accept a
queue with no callback), for the activity's news and for `Wake`; it also wakes when a frame a
control asked for (`RequestFrame`) is due. In between it sleeps. When Android takes a window or an
input queue away, its callback waits until the drawing thread has let it go, as Android requires.

**The window's news can come first.** Android may hand the activity its window before the drawing
thread has its looper: telling it then wakes nothing. The thread wakes its own looper once as it
makes it, so the first wait reads what is already there instead of sleeping on a blank window.

**Frames.** Like the desktop and the browser, it draws only when something happens, and a frame that
would look like the one shown is not drawn, except on a new surface (back from the background),
which is empty until painted. After a rotation, EGL's surface keeps the old size until a frame has
been shown, so the window paints at once and once more at the new size. It runs at most
`Options.MaxFramesPerSecond` frames a second, 60 by default, whether they are painted or not: a
phone refreshes at 90 or 120 Hz, and a finger dragging a 3D view sends touch events far more often.
The update steps follow the clock, as on the desktop and in the browser: a program that draws
continuously runs as many fixed steps as the time since the last frame requires, so a game keeps
its pace at 30, 60 or 120 frames a second, and a frame that comes before a step is due shows
nothing new. The loop steps with `frameloop.StepFrame`, as the desktop and the browser do. A frame
whose size changed borrows a step from the next ones' time when none is due, so what Update lays
out is made for the size it is painted at: a frame behind its window is painted whether a step ran
or not, and a window dragged in split screen, which changes size frame after frame, borrows until a
quarter of a second is owed. A program that draws on demand follows the same clock: its frame
borrows a step when none is due, since input or the program asked for it, and a frame that finds
that step still owed asks for another when the next step is due. A tap is told from a drag by
`input.State.Clicked`, which lets a finger wander `TapDistancePixels` (8 layout pixels). When the context is new (the first
frame, or back from the background), the drawing function is told, and makes its renderers again.
The context is OpenGL ES 3 when the phone has it, else 2; `gles` keeps to what OpenGL ES 2 (and
WebGL2) accepts, and fits its uploads to what the context says it takes (`GL.Limits`: its largest
texture side, and 32-bit indices on ES 3 or with `GL_OES_element_index_uint`); see [when the
device is small](15-when-the-device-is-small.md).

**The bars and the cutout.** `CurrentInsets` gives what the status bar, the gesture or navigation
bar and a camera's cutout cover, on every side: a phone on its side has its cutout at the left or the
right. A package whose theme sets `windowLayoutInDisplayCutoutMode` to `shortEdges` paints beside the
cutout too, and keeps its controls clear of it with those insets.

**The wallpaper's colours.** On Android 12 and later the phone makes five palettes from its
wallpaper (`system_accent1_0` … `system_neutral2_1000`, the colours its own applications use).
`SystemPalettes` returns them as last read: with the theme, when the activity comes back or its
configuration changes, which is when they change. An older phone has none, and says so.

**When it ends.** When the application sets `Stop`, or a step fails, the drawing thread lets go of
the surface, the input queue and Java, finishes the activity, and `Run` returns. It keeps answering
the activity's news after that, so Android's callbacks never wait on a thread that is gone. A frame
that fails to draw does not end it: the window stays, and `Graphics` says why it is empty.

**When it crashes.** A phone shows a person nothing when an application closes. The Go runtime
writes a crash's report (with the failing goroutine's stack) to the application's folder;
`LastCrash` gives it to the next run, and `Graphics` names the phone's OpenGL ES and GPU. What the
program writes to its standard output and error (a `log.Fatal`, a panic) goes to Android's log a
line at a time, under the tag `Go` (`adb logcat -s Go`), with a line when the runtime starts and one
when it starts `main`.

**Why no x/mobile.** `golang.org/x/mobile` sends each OpenGL call to another thread through a
channel. A CPU profile on a Pixel 6 Pro found that crossing was about two thirds of what a frame
cost; with direct calls, dragging Go UI's sample island takes 41 % of a core instead of 82 %.

## Building

```bash
CC=$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android29-clang \
CGO_ENABLED=1 GOOS=android GOARCH=arm64 \
go build -buildmode=c-shared -ldflags=-extldflags=-Wl,-z,max-page-size=16384 -o libprogram.so .
```

On a Mac the NDK's folder is `prebuilt/darwin-x86_64`. A package then holds
`lib/arm64-v8a/libprogram.so` and a manifest whose activity is `android.app.NativeActivity` (or
go-renderer's `Activity`, see *What a notification is about*), with `android.app.lib_name` set to
`program`. For a screen reader, the keyboard's text, the phone's own emoji, choosing files and
notifications it also holds `classes.dex`, compiled from every file of `android/java`
(`java.Sources`; `javac`, then the build tools' `d8`), and says `android:hasCode="true"`; without
it, the program runs without them. Go UI for Android's `go-ui-apk` does it all with the Android
SDK's tools. The 16 KB alignment is what phones with 16 KB memory pages (Android 15 and later) need.

## Typing and notifications

**The on-screen keyboard.** `ShowKeyboard(typing)` brings the keyboard up while a text field is typed
in and puts it away after (Go UI's window calls it with `Context.Typing`). NativeActivity's own call
for it does nothing on recent Androids, so the window's `InputMethodManager` is asked through JNI,
with the NDK's call as a fallback. A finger coming down while typing asks again, for a person who
put the keyboard away and touched the field to have it back. Every key, from either keyboard, is
given the character Android's own `KeyEvent.getUnicodeChar` says it types: any layout's letters,
accented ones, digits and symbols. A package whose activity has `windowSoftInputMode="adjustResize"`
keeps what is typed in sight: the window keeps its size, and Android tells how much of its bottom
the keyboard covers through `onContentRectChanged`, when the insets are read again.

**What the keyboard edits.** A phone's keyboard does not type key by key: it edits the focused
view's text through an `InputConnection`. It suggests words from the text around the caret, keeps
the word it is still making underlined (*composing*: a prediction, a Chinese or Japanese reading)
until it commits it or a suggestion replaces it, and deletes around the caret. NativeActivity's view
offers no connection, so the package carries a small view of its own, `TextInput.java`: a pixel in
the corner, drawing nothing, focused while a field is typed in. It keeps a copy of the field's text
for the keyboard and tells Go the whole state after each edit.

```text
the program's field                       TextInput.java (a copy of the text)        the keyboard
  EditText(field, text, kind)     ──────►  set: the text, the caret, the composing  ──► suggests from it
  TakeTextEdit(field)             ◄──────  edited: the whole text after each edit   ◄── commits, composes, deletes
```

Both sides edit at once (a hardware key goes to Go; a word goes to Java), so each of the keyboard's
edits is numbered: Go's text says which edit it comes after, and a text from before the latest one
is dropped, as the keyboard has typed since. An edit of a field no longer typed in is dropped too.
Positions cross as UTF-16 units, as Java counts them, and become characters in Go: an emoji is one
character and two units. The field's `TextKind` chooses the keys: a `Password` gets a password's
keyboard, with no suggestions; a `LineOfText` has *Done* where Enter is, which reaches Go as the
Enter key; `LinesOfText` (a text area) has a new-line key instead, whose line break arrives in the
text like any character (`TYPE_TEXT_FLAG_MULTI_LINE`). A package without the class types key by
key. Tried on the Android 14 emulator with Android's own keyboard: composing, a suggestion replacing
the word, a hardware key and the keyboard's backspace editing the same text, a password with no
suggestions, and a text area's new line. A keyboard that sends Enter as a key event instead (some
do) is not tried yet.

**A finger lifted leaves nothing under it.** After the frame where a finger is lifted
(`input.TouchPointer`), the pointer goes off the window (`State.PointerLeaves`): with a mouse, the
control under the pointer is lit, and a touch screen would otherwise keep the last control touched
lit.

**Notifications.** `Notify(channel, id, title, text)` puts a notification in the phone's shade, as
other applications' are, on a `Channel` the application's settings list (`MessagesChannel` is one
with an English label); the same id replaces the one shown before, and touching it opens the
program. Android 13 and later show them only once the person allows it: `NotificationsAllowed`
tells, and `AskForNotifications` shows Android's question (the package names
`android.permission.POST_NOTIFICATIONS`). Tried on a OnePlus 7 Pro (Android 10).

**What a notification is about.** `NotifyAbout(channel, id, title, text, target)` gives a notification a
target in the program's own words (a screen, a thing's id); when it is touched, `OpenedNotification()`
returns it, once, so the program can show that thing. Ask it in every frame: it reads the activity's
intent only when the program has just come to the front. For the touch to reach a program already
open, the package's activity is go-renderer's `Activity` (`android/java/Activity.java`, a
`NativeActivity` that keeps the intent bringing it back), as go-ui-apk names it; with Android's own
`NativeActivity` only the touch that starts the program carries its target. Each id has its own
pending intent, so two notifications never swap targets.

**Buzzes.** `Feel(feeling)` gives one of the buzzes Android's own views give
(`View.performHapticFeedback` on the window's view): `FeelingTick` for something chosen,
`FeelingConfirm` when something went through, `FeelingReject` when something went wrong or needs a
look, `FeelingLongPress` when a touch becomes a long press (`FeelLongPress()` too). It follows the
person's setting for touch feedback and needs no permission. Confirm and reject came with Android 11:
before it, a confirm is a context click's buzz (a tick before Android 6) and a reject the long
press's buzz, the strongest the older phones have.

**No black before the first frame.** Android takes its starting screen away as soon as the window
is there, while the program's first frame may still be on its way (the Go runtime starting, fonts
read). The window is cleared to the theme's plain white or black the moment its surface opens, so
the starting screen gives way to a plain background, never to black.

**The phone's services.** `TextScale()` is the person's text size (Settings › Display › Font
size), read with the theme. The input state's clipboard is Android's own `ClipboardManager`, so text
fields copy and paste with other applications. `OpenLink(link)` opens a link in the application
that shows it (an `ACTION_VIEW` intent: a web page, `mailto:`, `tel:`, `geo:`), and `Share(title,
text)` offers a text through the system's sheet (`ACTION_SEND` in a chooser). `Options.Hidden` is
called on the drawing thread when the activity pauses: Android may end the program after that
without a word, so it is the moment to keep what must survive. `Options.Shown` is called when it
resumes (at the start too): the moment to play again a sound `Hidden` stopped.

**Films.** `OpenVideo(path)` decodes a film's pictures with the phone's own decoders (the NDK's
`MediaCodec`: MP4 and WebM, H.264, H.265, VP8, VP9, AV1), a step at a time from the goroutine that
draws: `Advance(until, pixels)` decodes up to a moment and copies the picture due by then. The
pictures come out in the decoder's own buffers, laid out as its output format says: the three
planes one after another (I420, from software decoders such as the emulator's) or the luma then the
chroma interleaved (NV12, from most hardware decoders), with rows padded to the decoder's liking.
The package turns them into colours, in video's limited range, with the high-definition
standard's weights from 720 lines up. An `AImageReader` would look simpler, but on a OnePlus 7 Pro
the decoder then writes its pictures compressed in its maker's own layout, which no processor
reads: green noise. The sound is not played yet.

**The back gesture.** Android's back (the gesture from a side, or the button) is the program's:
the window records it (`State.PressBack`), and the part of the program the person is in answers it
(`State.TakeBack`, Go UI's `Context.Back`): a dialog closes, a screen goes back to the one before.
A back nobody answers sends the program to the background (`moveTaskToBack`), as a phone's own
applications do at their first screen; it comes back as it was. When the on-screen keyboard is up,
the back puts it away first, as everywhere on Android.

## Screen readers

A screen reader (TalkBack, or any accessibility service) reads what a view holds through the
view's `AccessibilityNodeProvider`, an abstract Java class: JNI can call Java, but cannot make a
subclass, and a proxy only stands in for interfaces. So the package carries one class,
`ScreenReader.java`, embedded in package `android/java` for the tool that compiles it.

```text
the program's interface   the nodes of a frame: what each is, where, its state (go-ui makes them)
android (Go)              ShowAccessibleNodes: sent only when they change, in screen pixels, text as UTF-16
screenreader.c            the Java arrays, and the class's native methods
ScreenReader.java         a virtual view per node, answering TalkBack; its focus and actions back to Go
```

- **Installing.** Each time Android makes the activity (a rotation too), `ANativeActivity_onCreate`
  loads the class through the activity's class loader and puts a provider on the view NativeActivity
  shows. It listens for accessibility turning on and off: `ScreenReaderOn` tells, and while it is
  off the program makes no nodes at all.
- **A finger exploring the screen.** While TalkBack is on, Android turns a finger into hover events,
  which reach the input queue like touches. They go to Java, which finds the smallest node under the
  finger and tells TalkBack it came onto it; TalkBack reads it and puts its focus there.
- **What TalkBack asks.** A double tap is a click on the node it is on, a double tap held a long
  click, a swipe with two fingers or the volume keys on a slider a scroll, and text the screen reader
  types, pastes or dictates into a field replaces its text (`ReaderSetText`, with the action's
  `Text`). Java passes them on (`TakeReaderActions`) and wakes the drawing thread; the interface
  does them in the next frame. Where TalkBack's focus is (`ScreenReaderFocus`) comes the same way,
  for the program to ring it: the window is a native surface, where Android draws no ring of its own.
- **Text as UTF-16.** JNI's own UTF-8 is not quite UTF-8: an emoji in a label sent that way stops a
  program. Labels cross as Java keeps them, and so does a field's new text on its way back.

## Emoji

The overlay reads colour emoji from the phone's font files when it can: the PNG pictures of a
`CBDT` font, which Android 13 and 14 still keep in `NotoColorEmojiLegacy.ttf`. A newer phone, or one
whose maker ships its own emoji font, may only have emoji drawn from vector outlines (COLRv1), which
Go does not read. There Android itself draws them.

```text
the overlay               an emoji no font file has: asks the drawer set with UseSystemEmoji
android (Go)              sets the drawer before main; reads the answer into a picture
emoji.c                   attaches the drawing thread to Java and calls the class
EmojiPicture.java         Paint and Canvas draw the character into a Bitmap, with its measures
```

- **Once per emoji and size.** The overlay keeps each picture, so a frame showing emoji already
  made calls no Java and allocates nothing.
- **A letter is not an emoji.** Android draws a character in a plain font when no emoji font has
  it. So the class draws it twice, in red and in blue: a colour emoji keeps its own colours, a
  letter takes the paint's, and then there is no picture and the text keeps its question mark.
- **Straight colours.** `Bitmap.getPixels` gives the pixels not premultiplied, as Go keeps them.
- **Older packages.** A package made without the class draws only what the font files have, and
  says so once in the log.

Tried on the Android 14 emulator, with `NotoColorEmojiLegacy.ttf` in place (left to the font file)
and moved out of `/system/fonts` (drawn by Android).

![Emoji read from the font file, on Android 14](../images/android-emoji-font-file.png)

![The same emoji drawn by Android, with no CBDT font](../images/android-emoji-drawn-by-android.png)

## Choosing files

A person picks files, a photo or a document, through Android's own document chooser:

```go
opened := android.ChooseFiles(16<<20, func(chosen []android.ChosenFile) {
	for _, file := range chosen {
		log.Println(file.Name, file.Size, file.Read) // notes.txt 23 true
	}
})
```

`chosen` is called once when the person is done, never on Android's main thread, so it takes the
program's own lock; an empty list means they cancelled. The first argument is the largest file the
program takes, in bytes: a bigger one comes back with its name and size but unread (`Read` false),
so a video picked by mistake never fills the phone's memory, and the program can say why it left it
out. A file too big whose app does not tell its size says `UnknownSize`; an unread file with a size
within the limit could not be read. `ChooseFiles` returns false when the chooser cannot open: one is
open already, or the package was made without the class (`CanChooseFiles`).

```text
android (Go)              keeps the one open chooser, gathers what Java hands over
files.c                   opens the class over the activity; passes each file on to Go
FileChooser.java          a fragment: ACTION_OPEN_DOCUMENT, then reads each document
```

**Why a fragment.** Android gives what was chosen to the activity's `onActivityResult`, and
`NativeActivity` does not pass that on to native code. A fragment with no view, added for one
choice, gets its own `onActivityResult`; then it leaves. The other way, a second activity in the
manifest, would mean changing every app's manifest. `android.app.Fragment` is deprecated in favour
of a support library Go Renderer does not carry, but still works on every Android it runs on.

**Read at once, off the main thread.** The permission to read a chosen document lasts as long as
the activity, so the bytes are read straight away, on a thread of their own, never on Android's
main thread, where a big file would freeze the app. A size the other app tells wrong is checked
against what it gives.

Tried on the Android 14 emulator: one file, two at once (one over the limit, which came back
unread), and a cancel.

![Android's document chooser over a Go Renderer app](../images/android-file-chooser.png)

## Turning the phone

`StartRotation` starts the phone's rotation sensor and `Rotation` reads how the screen is turned,
as a camera's orientation: a camera turned by it looks out of the back of the phone, the room's up
its y, so the screen becomes a window into the scene. `StopRotation` stops it again: the sensor
draws power, so a program starts it only while it looks through the phone.

- **The game rotation vector.** It leaves the compass out, so a magnet does not swing the view; the
  heading it starts with is arbitrary, and a program keeps its own from there. A phone without it
  falls back to the rotation vector, and `StartRotation` says false on one with neither.
- **Its own thread.** A thread waits on the sensor's queue and keeps the latest reading, about 125
  a second; `Rotation` takes it whenever a frame draws. The sensor does not wake the window, so a
  program that follows it asks for frames while it does.
- **The screen's way up.** The sensor turns the phone's own axes; the window reads how far the
  display is turned (`Display.getRotation`) each time the configuration changes, and `Rotation`
  turns the axes with it, so the view stays upright on the phone's side too.

## Without a window

A headset does not show the activity's window: an OpenXR runtime takes each eye's picture from
images of its own (its *swapchains*) and puts them before the eyes itself. `RunHeadset` is `Run` for
that case; [Drawing for a headset](14-headsets.md#opening-a-session) shows it with an OpenXR session.

| | `Run` | `RunHeadset` |
|---|---|---|
| Draws into | the activity's window | the runtime's images; the window is never drawn on |
| OpenGL ES | 3, else 2, on the window's surface | 3 only, current on a 16×16 pbuffer (no surface at all if the driver has no pbuffer) |
| Waits | on its looper until something happens | never: `frame` paces itself, with the runtime's `xrWaitFrame` |
| Frames | when something changed, capped | `frame` is called again and again until it returns false |
| Touches and keys | the input state | dropped: the controls come through OpenXR |

- **What `frame` gets.** `Headset` carries what the runtime asks for when a session is made on
  OpenGL ES: the Java VM, the activity (a global reference), and the EGL display, configuration and
  context the drawing thread holds. They are numbers (`uintptr`), not Go pointers: a global
  reference is an encoded index and an EGL display is often just 1, which Go's garbage collector
  must never mistake for an address. The package that speaks to the runtime (`openxr`) turns them
  back into C handles, and keeps them only while `frame` runs on this thread.
- **The activity's news is still read**, without sleeping, at the top of each turn: Android still
  hands the activity a window and an input queue and waits until they are let go before taking them
  away. The queue's events are finished at once: touches dropped, keys left to Android (the volume)
  but back, which would otherwise close the activity behind the program.
- **Paused and resumed.** `Hidden` is called when the activity is paused (the headset taken off, the
  system's menu over the program), `Shown` when it is resumed, the first time too. `frame` keeps being
  called while paused: the runtime then says the session is not running, and `openxr`'s `BeginFrame`
  waits a short moment instead of a frame.
- **The end.** When `frame` returns false, the context is let go, and the thread ends as the
  window's does: the activity is finished, `RunHeadset` returns, and the activity's later news is
  still answered. A driver that gives no OpenGL ES 3 context ends it the same way, with
  `android.headset-context-not-made`.

## Not yet

- Emoji sequences joined by U+200D (a family, a skin tone) show as their parts.
- Keyboards for Chinese and Japanese, which compose the same way, are not tried yet.
- A long press is not recognised; only its buzz is there (`FeelLongPress`).
- Instanced drawing with OpenGL ES 3, and the full scene renderer (shadows, sky, waves) on phones.

---

[← All the documentation](../1-overview.md)
