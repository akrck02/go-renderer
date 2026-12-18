# 📱 Typing and pointing on Android

Some of what a phone offers is open to Java only: the text the on-screen keyboard edits,
notifications, what a screen reader reads, the emoji no font file has, and the document chooser.
Package `android` reaches each through JNI and a small Java class of `platform/android/java`. The
class is built into the application's `classes.dex` ([building](6-android.md#building)); without
it, the program runs without them. How the package fits together is in [on Android](6-android.md).

This page covers typing, and the mice, touchpads and pens a phone or tablet may have.
Notifications, the phone's services, screen readers, emoji and choosing files are in
[notifications, access and files on Android](22-android-notifications-access-and-files.md).

## Typing

**The on-screen keyboard.** `ShowKeyboard(typing)` brings the keyboard up while a text field is
typed in and puts it away after (Go UI's window calls it with `Context.Typing`). NativeActivity's
own call for it does nothing on recent Androids. So the window's `InputMethodManager` is asked
through JNI, with the NDK's call as a fallback. A finger coming down while typing asks again, for a
person who put the keyboard away and touched the field to have it back. A package whose activity
has `windowSoftInputMode="adjustResize"` keeps what is typed in sight. The window keeps its size,
and Android tells how much of its bottom the keyboard covers through `onContentRectChanged`, when
the insets are read again.

**Keys and letters.** Every key, from either keyboard, is given the character Android's own
`KeyEvent.getUnicodeChar` says it types: any layout's letters, accented ones, digits and symbols.
A key pressed with Control (without Alt) or Meta held types nothing, as on a desktop: it is a
shortcut. So Go UI's fields copy, paste and undo with a hardware keyboard's Ctrl+C, Ctrl+V and
Ctrl+Z, where Android would give the letter. A whole shortcut that arrives between two frames (as
`adb shell input keycombination` sends it) still reads as one: its modifier stays held until that
step ends. Control, Alt and Meta are keys of their own (`KeyControl`, `KeyAlt`, `KeySuper`). So
are Page Up and Down, F1 to F12, the brackets, comma, period, plus and minus, as GLFW and the
browser give them.

Android's key codes name a US keyboard's places. So plus and minus are read by what the key
writes on the keyboard's layout with no modifier held, as the desktop reads them. A camera zooms
with a Spanish keyboard's own + and - keys, not with the ¡ and ' that sit where a US keyboard has
them. That was tried on the emulator with Android's Spanish layout. The key event asked about carries the
keyboard's device id. So Android answers with the layout that keyboard was given in the settings
(German, French, English (US) International). Without it, Android answers with its virtual
keyboard's map, a US one.

A hardware keyboard's dead key (´ then e for «é») waits for the next letter, as in Android's own
fields. Enter or Tab write the accent before themselves, and Backspace takes it back without
deleting anything else. Android names a dead key by an accent of its own table
(`KeyCharacterMap`'s `sAccentToCombining`, copied whole into `androidAccents`). That accent may be
plain punctuation. US International's dead apostrophe comes as `'` and means an acute, so `'` then
`e` is «é», and `'` then a space writes the `'` itself. Before a letter the accent cannot go on,
the `'` stays too: `n`, `'`, `t` is «n't», and Shift with `'` then `T` is «"T», as Android's
Contacts app writes them. Tried on the Android 14 emulator with keyboards made through Linux's
`uinput`: one given that layout's apostrophe key, and one pressing Ctrl+C, Ctrl+A, F5 and Page
Down.

**What the keyboard edits.** A phone's keyboard does not type key by key: it edits the focused
view's text through an `InputConnection`. It suggests words from the text around the caret. It
keeps the word it is still making underlined (*composing*: a prediction, a Chinese or Japanese
reading) until it commits it or a suggestion replaces it. And it deletes around the caret.
NativeActivity's view offers no connection, so the package carries a small view of its own,
`TextInput.java`. It is a pixel in the corner, drawing nothing, focused while a field is typed in.
It keeps a copy of the field's text for the keyboard and tells Go the whole state after each edit.

```text
the program's field                       TextInput.java (a copy of the text)        the keyboard
  EditText(field, text, kind)     ──────►  set: the text, the caret, the composing  ──► suggests from it
  TakeTextEdit(field)             ◄──────  edited: the whole text after each edit   ◄── commits, composes, deletes
```

Both sides edit at once (a hardware key goes to Go; a word goes to Java), so each of the
keyboard's edits is numbered. Go's text says which edit it comes after, and a text from before the
latest one is dropped, as the keyboard has typed since. An edit of a field no longer typed in is
dropped too. Positions cross as UTF-16 units, as Java counts them, and become characters in Go: an
emoji is one character and two units.

The field's `TextKind` chooses the keys:

- a `Password` gets a password's keyboard, with no suggestions;
- a `LineOfText` has *Done* where Enter is, which reaches Go as the Enter key;
- `LinesOfText` (a text area) has a new-line key instead, whose line break arrives in the text
  like any character (`TYPE_TEXT_FLAG_MULTI_LINE`).

A package without the class types key by key. It was tried on the Android 14 emulator with
Android's own keyboard. The tries were composing, a suggestion replacing the word, and a hardware
key and the keyboard's backspace editing the same text. Then a password with no suggestions, and a
text area's new line. A keyboard that
sends Enter as a key event instead (some do) is not tried yet.

## Fingers, mice, touchpads and pens

**A finger lifted leaves nothing under it.** After the frame where a finger is lifted
(`input.TouchPointer`), the pointer goes off the window, as a mouse's does when it leaves it. With
a mouse, the control under the pointer is lit, and a touch screen would otherwise keep the last
control touched lit.

**A mouse is a mouse.** A Chromebook, Samsung DeX, or a Bluetooth mouse on a tablet sends events
whose source is the mouse (`AINPUT_SOURCE_MOUSE`). They go their own way
(`platform/android/internal/pointerreading`):

- hovering moves the cursor, so the control under it is lit as on a desktop;
- each button is its own (the right one is `MouseRight`, not a finger). It is followed from the
  buttons Android says are held in every event, since a second button pressed while one is held
  arrives only as a move;
- the wheel scrolls, `ScrollDelta` up and `ScrollDeltaX` to the left, as GLFW and the browser give
  them.

A mouse leaves no finger in `Touches`, and its hover never goes to the screen reader, whose hover
is a finger's. Android lets one device press at a time. A finger touching while the mouse holds a
button cancels the mouse's press, and the finger's own events never reach the program. So the
press ends without a click (`Feed.CancelButton`). Tried on the Android 14 emulator with a mouse
made through Linux's `uinput`: hovering, the wheel both ways and tilted, a click, a drag, a right
click, and a finger's tap during a drag.

**A touchpad's gestures.** A touchpad is a mouse to Android. Since Android 13 its two-finger swipe
and pinch come as fingers of the mouse's events that move with the gesture, pressing nothing
(`MouseReader.InGesture` tells them by a finger tool with no button held). It decides when the
stream begins and keeps to it. A clickpad pressed partway under a pinch holds a button midway, but
the gesture's end still lifts its fingers. A swipe scrolls what is under the cursor, which stays
where it was. Android gives the distance to scroll (`AXIS_GESTURE_SCROLL_X_DISTANCE`,
`_Y_DISTANCE`, summed over the events batched in one). It is counted as the browser counts a
touchpad, 100 layout pixels to a line (`input.PixelsPerScrollLine`), the content following the
fingers. A pinch's two fingers become two touches, so `input.TwoFingers` follows it as a pinch on
the screen. Tried on the emulator with a touchpad made through `uinput`: swipes down, up and to the
right, a pinch apart, and the pad's own click. Three-finger swipes are the system's.

**A pen is a precise mouse.** A stylus (a Samsung S Pen, a Chromebook's pen) is told by its
pointer's tool type (`AMOTION_EVENT_TOOL_TYPE_STYLUS` or `_ERASER`), not by the event's source. A
screen that takes a pen marks its fingers' events with `AINPUT_SOURCE_STYLUS` too, and they stay
fingers, with their pinch. A pen hovering above the screen moves the cursor, as a mouse does. Its
touch presses the left button, and a touch with its side button held the right one, as Android's
views open a context menu for it. The button is chosen when the pen touches and kept until it
lifts. A pen leaves no finger in `Touches`, so it never starts a pinch, and its hover does not go
to the screen reader. Tried on the emulator with a pen made through `uinput`: hovering, a tap, and
a tap with the side button; and two fingers pinching on a screen made to take a pen too.

A pen and a hand can touch that screen together, as pointers of the same events. What a touch
begins with, pen or finger, is kept until every pointer lifts. When the pen begins, it alone is
the pointer. Lifting it lets its button go though a finger stays, and touching again presses it at
once. When a finger begins, the pen is one more finger. Switching halfway would leave a button
held, or a touch down for good. Tried there with a pen then a finger, and a finger then a pen.

---

[← On Android](6-android.md) · [Notifications, access and files
→](22-android-notifications-access-and-files.md) · [All the documentation](../1-overview.md)
