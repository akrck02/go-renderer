# 📱 Text, notifications and access on Android

Some of what a phone offers is open to Java only: the text the on-screen keyboard edits,
notifications, what a screen reader reads, the emoji no font file has, and the document chooser.
Package `android` reaches each through JNI and a small Java class of `platform/android/java`, built into
the application's `classes.dex` ([building](6-android.md#building)); without it, the program runs
without them. How the package fits together is in [on Android](6-android.md).

## Typing and notifications

**The on-screen keyboard.** `ShowKeyboard(typing)` brings the keyboard up while a text field is
typed in and puts it away after (Go UI's window calls it with `Context.Typing`). NativeActivity's
own call for it does nothing on recent Androids, so the window's `InputMethodManager` is asked
through JNI, with the NDK's call as a fallback. A finger coming down while typing asks again, for a
person who put the keyboard away and touched the field to have it back. A package whose activity has
`windowSoftInputMode="adjustResize"` keeps what is typed in sight: the window keeps its size, and
Android tells how much of its bottom the keyboard covers through `onContentRectChanged`, when the
insets are read again.

**Keys and letters.** Every key, from either keyboard, is given the character Android's own
`KeyEvent.getUnicodeChar` says it types: any layout's letters, accented ones, digits and symbols. A
key pressed with Control (without Alt) or Meta held types nothing, as on a desktop: it is a
shortcut, so Go UI's fields copy, paste and undo with a hardware keyboard's Ctrl+C, Ctrl+V and
Ctrl+Z, where Android would give the letter. A whole shortcut that arrives between two frames (as
`adb shell input keycombination` sends it) still reads as one: its modifier stays held until that
step ends. Control, Alt and Meta are keys of their own
(`KeyControl`, `KeyAlt`, `KeySuper`), and so are Page Up and Down, F1 to F12, the brackets, comma,
period, plus and minus, as GLFW and the browser give them. Android's key codes name a US
keyboard's places, so plus and minus are read by what the key writes on the keyboard's layout
with no modifier held, as the desktop reads them: a camera zooms with a Spanish keyboard's own +
and - keys, not with the ¡ and ' that sit where a US keyboard has them (tried on the emulator with
Android's Spanish layout). The key event asked about carries the
keyboard's device id, so Android answers with the layout that keyboard was given in the settings
(German, French, English (US) International); without it, Android answers with its virtual
keyboard's map, a US one. A hardware keyboard's dead key (´ then e for «é») waits for the next
letter, as in Android's own fields: Enter or Tab write the accent before themselves, and Backspace
takes it back without deleting anything else. Android names a dead key by an accent of its own table
(`KeyCharacterMap`'s `sAccentToCombining`, copied whole into `androidAccents`), which may be plain
punctuation: US International's dead apostrophe comes as `'` and means an acute, so `'` then `e` is
«é», and `'` then a space writes the `'` itself. Before a letter the accent cannot go on, the `'`
stays too: `n`, `'`, `t` is «n't», and Shift with `'` then `T` is «"T», as Android's Contacts app
writes them. Tried on the Android 14 emulator with keyboards made through Linux's `uinput`: one
given that layout's apostrophe key, and one pressing Ctrl+C, Ctrl+A, F5 and Page Down.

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
(`input.TouchPointer`), the pointer goes off the window, as a mouse's does when it leaves it: with a
mouse, the control under the pointer is lit, and a touch screen would otherwise keep the last
control touched lit.

**A mouse is a mouse.** A Chromebook, Samsung DeX, or a Bluetooth mouse on a tablet sends events
whose source is the mouse (`AINPUT_SOURCE_MOUSE`), and they go their own way
(`platform/android/internal/pointerreading`): hovering moves the cursor, so the control under it is lit as on a desktop; each button is its own
(the right one is `MouseRight`, not a finger), followed from the buttons Android says are held in
every event, since a second button pressed while one is held arrives only as a move; and the wheel
scrolls, `ScrollDelta` up and `ScrollDeltaX` to the left, as GLFW and the browser give them. A mouse
leaves no finger in `Touches`, and its hover never goes to the screen reader, whose hover is a
finger's. Android lets one device press at a time: a finger touching while the mouse holds a
button cancels the mouse's press, and the finger's own events never reach the program, so the
press ends without a click (`Feed.CancelButton`). Tried on the Android 14 emulator with a mouse made
through Linux's `uinput`: hovering, the wheel both ways and tilted, a click, a drag, a right click,
and a finger's tap during a drag.

**A touchpad's gestures.** A touchpad is a mouse to Android, and since Android 13 its two-finger
swipe and pinch come as fingers of the mouse's events that move with the gesture, pressing nothing
(`MouseReader.InGesture` tells them by a finger tool with no button held). It decides when the
stream begins and keeps to it: a clickpad pressed partway under a pinch holds a button midway, but
the gesture's end still lifts its fingers. A swipe scrolls what is
under the cursor, which stays where it was: Android gives the distance to scroll
(`AXIS_GESTURE_SCROLL_X_DISTANCE`, `_Y_DISTANCE`, summed over the events batched in one), counted
as the browser counts a touchpad, 100 layout pixels to a line (`input.PixelsPerScrollLine`), the
content following the fingers.
A pinch's two fingers become two touches, so `input.TwoFingers` follows it as a pinch on the
screen. Tried on the emulator with a touchpad made through `uinput`: swipes down, up and to the
right, a pinch apart, and the pad's own click. Three-finger swipes are the system's.

**A pen is a precise mouse.** A stylus (a Samsung S Pen, a Chromebook's pen), told by its pointer's
tool type (`AMOTION_EVENT_TOOL_TYPE_STYLUS` or `_ERASER`), not by the event's source: a screen that
takes a pen marks its fingers' events with `AINPUT_SOURCE_STYLUS` too, and they stay fingers, with
their pinch. A pen hovering above the screen moves the cursor, as a mouse does; its touch presses
the left button, and a touch with its side button held the right one, as Android's views open a
context menu for it. The button is chosen when the pen touches and kept until it lifts. A pen leaves
no finger in `Touches`, so it never starts a pinch, and its hover does not go to the screen reader.
Tried on the emulator with a pen made through `uinput`: hovering, a tap, and a tap with the side
button; and two fingers pinching on a screen made to take a pen too. A pen and a hand can touch that
screen together, as pointers of the same events: what a touch begins with, pen or finger, is kept
until every pointer lifts. When the pen begins, it alone is the pointer, and lifting it lets its
button go though a finger stays, and touching again presses it at once; when a finger begins, the
pen is one more finger. Switching halfway
would leave a button held, or a touch down for good. Tried there with a pen then a finger, and a
finger then a pen.

**Notifications.** `Notify(channel, number, title, text)` puts a notification in the phone's shade, as
other applications' are, on a `Channel` the application's settings list (`MessagesChannel` is one
with an English label); the same number replaces the one shown before, and touching it opens the
program. Android 13 and later show them only once the person allows it: `NotificationsAllowed`
tells, and `AskForNotifications` shows Android's question (the package names
`android.permission.POST_NOTIFICATIONS`). Tried on a OnePlus 7 Pro (Android 10).

**What a notification is about.** `NotifyAbout(channel, number, title, text, target)` gives a notification a
target in the program's own words (a screen, a thing's id); when it is touched, `OpenedNotification()`
returns it, once, so the program can show that thing. Ask it in every frame: it reads the activity's
intent only when the program has just come to the front. For the touch to reach a program already
open, the package's activity is go-renderer's `Activity` (`platform/android/java/Activity.java`, a
`NativeActivity` that keeps the intent bringing it back), as go-ui-apk names it; with Android's own
`NativeActivity` only the touch that starts the program carries its target. Each number has its own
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
`ScreenReader.java`, embedded in package `platform/android/java` for the tool that compiles it.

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

---

[← On Android](6-android.md) · [All the documentation](../1-overview.md)
