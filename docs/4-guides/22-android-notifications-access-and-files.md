# 📱 Notifications, access and files on Android

This page is for anyone writing an Android program who wants notifications, the phone's services,
a screen reader, emoji or the document chooser. Like typing, these are open to Java only. Package
`android` reaches each through JNI and a small Java class of `platform/android/java`, built into
the application's `classes.dex` ([building](6-android.md#building)). Typing and pointing are in
[typing and pointing on Android](16-android-text-and-access.md).

## Notifications and the phone's services

**Notifications.** `Notify(channel, number, title, text)` puts a notification in the phone's
shade, as other applications' are. It goes on a `Channel` the application's settings list
(`MessagesChannel` is one with an English label). The same number replaces the one shown before,
and touching it opens the program. Android 13 and later show them only once the person allows it:
`NotificationsAllowed` tells, and `AskForNotifications` shows Android's question (the package
names `android.permission.POST_NOTIFICATIONS`). Before Android 8 there are no channels, so
`NotificationsAllowed` says false and `Notify` posts nothing. Tried on a OnePlus 7 Pro (Android 10).

**What a notification is about.** `NotifyAbout(channel, number, title, text, target)` gives a
notification a target in the program's own words (a screen, a thing's id). When it is touched,
`OpenedNotification()` returns it, once, so the program can show that thing. Ask it in every
frame: it reads the activity's intent only when the program has just come to the front. For the
touch to reach a program already open, the package's activity is go-renderer's `Activity`
(`platform/android/java/Activity.java`, a `NativeActivity` that keeps the intent bringing it back),
as go-ui-apk names it. With Android's own `NativeActivity` only the touch that starts the program
carries its target. Each number has its own pending intent, so two notifications never swap
targets.

**Buzzes.** `Feel(feeling)` gives one of the buzzes Android's own views give
(`View.performHapticFeedback` on the window's view):

- `FeelingTick` for something chosen;
- `FeelingConfirm` when something went through;
- `FeelingReject` when something went wrong or needs a look;
- `FeelingLongPress` when a touch becomes a long press (`FeelLongPress()` too).

It follows the person's setting for touch feedback and needs no permission. Confirm and reject
came with Android 11. Before it, a confirm is a context click's buzz (a tick before Android 6),
and a reject the long press's buzz, the strongest the older phones have.

**No black before the first frame.** Android takes its starting screen away as soon as the window
is there, while the program's first frame may still be on its way (the Go runtime starting, fonts
read). The window is cleared to the theme's plain white or black the moment its surface opens. So
the starting screen gives way to a plain background, never to black.

**The phone's services.** `TextScale()` is the person's text size (Settings › Display › Font
size), read with the theme. The input state's clipboard is Android's own `ClipboardManager`, so
text fields copy and paste with other applications. `OpenLink(link)` opens a link in the
application that shows it (an `ACTION_VIEW` intent: a web page, `mailto:`, `tel:`, `geo:`).
`Share(title, text)` offers a text through the system's sheet (`ACTION_SEND` in a chooser).
`Options.Hidden` is called on the drawing thread when the activity pauses. Android may end the
program after that without a word, so it is the moment to keep what must survive. `Options.Shown`
is called when it resumes (at the start too): the moment to play again a sound `Hidden` stopped.

**Films.** `OpenVideo(path)` decodes a film's pictures with the phone's own decoders (the NDK's
`MediaCodec`: MP4 and WebM, H.264, H.265, VP8, VP9, AV1). It goes a step at a time from the
goroutine that draws: `Advance(until, pixels)` decodes up to a moment and copies the picture due
by then. The pictures come out in the decoder's own buffers, laid out as its output format says.
That is the three planes one after another (I420, from software decoders such as the emulator's),
or the luma then the chroma interleaved (NV12, from most hardware decoders). Rows are padded to
the decoder's liking. The package turns them into colours, in video's limited range, with the
high-definition standard's weights from 720 lines up. An `AImageReader` would look simpler. But on
a OnePlus 7 Pro the decoder then writes its pictures compressed in its maker's own layout, which
no processor reads: green noise. The sound is not played yet.

**The back gesture.** Android's back (the gesture from a side, or the button) is the program's.
The window records it (`input.Feed.PressBack`), and the part of the program the person is in answers it
(`State.TakeBack`, Go UI's `Context.Back`): a dialog closes, a screen goes back to the one before.
A back nobody answers sends the program to the background (`moveTaskToBack`), as a phone's own
applications do at their first screen; it comes back as it was. When the on-screen keyboard is up,
the back puts it away first, as everywhere on Android.

## Screen readers

A screen reader (TalkBack, or any accessibility service) reads what a view holds through the
view's `AccessibilityNodeProvider`, an abstract Java class. JNI can call Java, but cannot make a
subclass, and a proxy only stands in for interfaces. So the package carries one class,
`ScreenReader.java`, embedded in package `platform/android/java` for the tool that compiles it.

```text
the program's interface   the nodes of a frame: what each is, where, its state (go-ui makes them)
android (Go)              ShowAccessibleNodes: sent only when they change, in screen pixels, text as UTF-16
screenreader.c            the Java arrays, and the class's native methods
ScreenReader.java         a virtual view per node, answering TalkBack; its focus and actions back to Go
```

- **Installing.** Each time Android makes the activity (a rotation too), `ANativeActivity_onCreate`
  loads the class through the activity's class loader. It puts a provider on the view
  NativeActivity shows. It listens for accessibility turning on and off: `ScreenReaderOn` tells,
  and while it is off the program makes no nodes at all.
- **A finger exploring the screen.** While TalkBack is on, Android turns a finger into hover events,
  which reach the input queue like touches. They go to Java, which finds the smallest node under the
  finger and tells TalkBack it came onto it; TalkBack reads it and puts its focus there.
- **What TalkBack asks.** A double tap is a click on the node it is on, and a double tap held a
  long click. A swipe with two fingers, or the volume keys on a slider, is a scroll. Text the
  screen reader types, pastes or dictates into a field replaces its text (`ReaderSetText`, with the
  action's `Text`). Java passes them on (`TakeReaderActions`) and wakes the drawing thread; the
  interface does them in the next frame. Where TalkBack's focus is (`ScreenReaderFocus`) comes the
  same way, for the program to ring it: the window is a native surface, where Android draws no
  ring of its own.
- **Text as UTF-16.** JNI's own UTF-8 is not quite UTF-8: an emoji in a label sent that way stops a
  program. Labels cross as Java keeps them, and so does a field's new text on its way back.

## Emoji

The overlay reads colour emoji from the phone's font files when it can: the PNG pictures of a
`CBDT` font, which Android 13 and 14 still keep in `NotoColorEmojiLegacy.ttf`. A newer phone, or
one whose maker ships its own emoji font, may only have emoji drawn from vector outlines (COLRv1),
which Go does not read. There Android itself draws them.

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
if !opened {
	log.Println("no file chooser to open") // hide the button that asked for it
}
```

`chosen` is called once when the person is done, never on Android's main thread, so it takes the
program's own lock; an empty list means they cancelled. The first argument is the largest file the
program takes, in bytes. A bigger one comes back with its name and size but unread (`Read` false).
So a video picked by mistake never fills the phone's memory, and the program can say why it left
it out. A file too big whose app does not tell its size says `UnknownSize`; an unread file with a
size within the limit could not be read. `ChooseFiles` returns false when the chooser cannot open:
one is open already, or the package was made without the class (`CanChooseFiles`).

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
the activity. So the bytes are read straight away, on a thread of their own, never on Android's
main thread, where a big file would freeze the app. A size the other app tells wrong is checked
against what it gives.

Tried on the Android 14 emulator: one file, two at once (one over the limit, which came back
unread), and a cancel.

![Android's document chooser over a Go Renderer app](../images/android-file-chooser.png)

---

[← Typing and pointing on Android](16-android-text-and-access.md) · [All the
documentation](../1-overview.md)
