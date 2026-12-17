# 📱 On Android

**Status:** in development. Package `android` runs a Go Renderer program as an Android
application. Go UI's interfaces, and the 3D scene under them, draw on an Android 16 emulator and
on a Pixel 6 Pro. There is no golang.org/x/mobile: the program is a shared library that Android's
own `NativeActivity` loads. The only Java is five small classes for what Android offers only to
Java (package `platform/android/java`). Go UI's `docs/7-platforms/2-android.md` has the
screenshots, the build and what was tested.

## How it fits together

<p align="center">
  <img alt="Your program runs in a NativeActivity (package android: its window, touches, a drawing thread) and draws through gles, the renderers written once in GLSL ES 1.00 over gles.Functions, shared with the browser canvas" src="../images/platforms.svg" width="880">
</p>

| Layer | What it does |
|---|---|
| Your program | The same code as on the desktop and in a browser |
| Go UI window | `go-ui/window.Run`: an interface, and a scene under it |
| `android` | The activity, its window and touches, a thread that draws (this package) |
| `gles` | `FlatRenderer` and `SceneRenderer`, over `gles.Functions` (shared with browsers) |
| Android | `NativeActivity` loads the program, a shared library built with the NDK |

| Piece | Where |
|---|---|
| The library's entry point and the activity's callbacks, EGL, the screen's density | `platform/android/activity.c` |
| The activity's news, handed to the drawing thread; starting main | `platform/android/activity.go`, `platform/android/callmain` |
| The window's drawing thread: waiting, the frame cap, steps and frames | `platform/android/loop.go` and `platform/android/painting.go`, with the cap and the schedule in `platform/android/internal/framepacing` |
| Touches, a mouse, a pen and a hardware keyboard | `platform/android/input.go` and `platform/android/key_events.go`; fingers as the pointer in `input.TouchPointer`, a mouse and a pen in `platform/android/internal/pointerreading`, keys and their accents in `platform/android/internal/keyreading` |
| The last run's crash report (`LastCrash`) | `platform/android/loop.go`, read by `platform/android/internal/crashreport` |
| OpenGL ES, called directly | `platform/android/gl.go`, `gl_programs.go` and `gl_textures.go` |
| Running without a window, for a headset (OpenXR) | `platform/android/headset.go`, `platform/android/headset.c` |
| The system's bars and theme, and the wallpaper's palettes, through JNI | `platform/android/system.c`, `platform/android/system_reading.go` |
| The clipboard, links, sharing and the text size | `platform/android/services.go`, `services.c` |
| Notifications | `platform/android/notify.go`, `notify.c`, `platform/android/java/Activity.java` |
| Buzzes | `platform/android/feeling.go`, `platform/android/feedback.go` |
| What a screen reader (TalkBack) reads, and what it asks | `platform/android/screenreader.go`, `screenreader.c`, `platform/android/java/ScreenReader.java` |
| The text the on-screen keyboard edits: words, suggestions, the word being composed | `platform/android/keyboard.go`, `platform/android/textinput.go`, `textinput.c`, `platform/android/java/TextInput.java` |
| The emoji no font file has, drawn by Android | `platform/android/emoji.go`, `emoji.c`, `platform/android/internal/emojipicture`, `platform/android/java/EmojiPicture.java` |
| Choosing files | `platform/android/files.go`, `files_chosen.go`, `files.c`, `platform/android/java/FileChooser.java` |
| The rotation sensor | `platform/android/rotation_sensor.go`, `rotation.c`, `platform/android/internal/orientation` |
| Films | `platform/android/video.go`, `video.c`, `platform/android/internal/videoframe` |
| Android's log | `platform/android/log.go` |

**Starting.** Android loads the library and calls `ANativeActivity_onCreate`. Go does not run
`main.main` in a shared library by itself. So the first time, the library finds it by name and
calls it (`callmain`, a few lines of assembly: a package with cgo cannot hold Go assembly). It also
hands Go the application's own folder, which becomes `os.TempDir`. The Go runtime read the
environment when the library loaded, before C could set it. `Run` (a phone's window) and
`RunHeadset` (a headset, below) must be called from `main`.

**One drawing thread.** Android calls the activity's callbacks on its own interface thread. They
are handed to a thread of the program's own, which holds the OpenGL ES context and an Android
looper. The looper wakes it for touches, for the activity's news and for `Wake`. (The input queue
is attached to it, so the looper is prepared to accept a queue with no callback.) It also wakes
when a frame a control asked for (`RequestFrame`) is due. In between it sleeps. When Android takes
a window or an input queue away, its callback waits until the drawing thread has let it go, as
Android requires.

**The window's news can come first.** Android may hand the activity its window before the drawing
thread has its looper: telling it then wakes nothing. The thread wakes its own looper once as it
makes it, so the first wait reads what is already there instead of sleeping on a blank window.

**Frames.** Like the desktop and the browser, it draws only when something happens. A frame that
would look like the one shown is not drawn, except on a new surface (back from the background),
which is empty until painted. After a rotation, EGL's surface keeps the old size until a frame has
been shown, so the window paints at once and once more at the new size. It runs at most
`Options.MaxFramesPerSecond` frames a second, 60 by default, whether they are painted or not. A
phone refreshes at 90 or 120 Hz, and a finger dragging a 3D view sends touch events far more often.

The update steps follow the clock, as on the desktop and in the browser. A program that draws
continuously runs as many fixed steps as the time since the last frame requires. So a game keeps
its pace at 30, 60 or 120 frames a second, and a frame that comes before a step is due shows
nothing new. The loop runs each frame with `window.Clock.Frame`, as the desktop and the browser
do. A frame whose size changed borrows a step from the next ones' time when none is due. So what
Update lays out is made for the size it is painted at: a frame behind its window is painted
whether a step ran or not. A window dragged in split screen changes size frame after frame, and
borrows until a quarter of a second is owed. A program that draws on demand follows the same
clock. Its frame borrows a step when none is due, since input or the program asked for it. A
frame that finds that step still owed asks for another when the next step is due.

A tap is told from a drag by `input.State.Clicked`, which lets a finger wander `TapDistancePixels`
(8 layout pixels). When the context is new (the first frame, or back from the background), the
drawing function is told, and makes its renderers again. The context is OpenGL ES 3 when the phone
has it, else 2. `gles` keeps to what OpenGL ES 2 (and WebGL2) accepts, and fits its uploads to
what the context says it takes. That is `OpenGL.Limits`: its largest texture side, and 32-bit indices
on ES 3 or with `GL_OES_element_index_uint`. See [when the device
is small](15-when-the-device-is-small.md).

**The bars and the cutout.** `CurrentInsets` gives what the status bar, the gesture or navigation
bar and a camera's cutout cover, on every side. A phone on its side has its cutout at the left or
the right. A package whose theme sets `windowLayoutInDisplayCutoutMode` to `shortEdges` paints
beside the cutout too, and keeps its controls clear of it with those insets.

**The wallpaper's colours.** On Android 12 and later the phone makes five palettes from its
wallpaper (`system_accent1_0` … `system_neutral2_1000`, the colours its own applications use).
`SystemPalettes` returns them as last read: with the theme, when the activity comes back or its
configuration changes, which is when they change. An older phone has none, and says so.

**When it ends.** When the application sets `Stop`, or a step fails, the drawing thread lets go
of the surface, the input queue and Java. It finishes the activity, and `Run` returns. It keeps answering
the activity's news after that, so Android's callbacks never wait on a thread that is gone. A frame
that fails to draw does not end it: the window stays, and `Graphics` says why it is empty.

**When it crashes.** A phone shows a person nothing when an application closes. A frame that
panics takes the application off the screen, with no message, and the screen behind comes back.
The Go runtime writes a crash's report (with the failing goroutine's stack) to the application's
folder. `LastCrash` gives it to the next run, from `main`'s first line on, so a program can say
what went wrong as it opens. It is handed out once, so the run after that gets it only if the
next one crashed too. `Graphics` names the phone's OpenGL ES and GPU.

What the program writes to its standard output and error (a `log.Fatal`, a panic) goes to
Android's log a line at a time, under the tag `Go` (`adb logcat -s Go`). There is a line when the
runtime starts, one when it starts `main` and one when the first frame reaches the screen. Their
timestamps say how long a start takes. Android's own "Displayed" line comes earlier, with the
window's first, empty frame.

**Why no x/mobile.** `golang.org/x/mobile` sends each OpenGL call to another thread through a
channel. A CPU profile on a Pixel 6 Pro found that crossing was about two thirds of what a frame
cost. With direct calls, dragging Go UI's sample island takes 41 % of a core instead of 82 %.

## Building

```bash
CC=$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android29-clang \
CGO_ENABLED=1 GOOS=android GOARCH=arm64 \
go build -buildmode=c-shared -trimpath -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384" -o libprogram.so .
```

`-s -w` leave out the symbol table and the debugger's information (DWARF). For Go UI for
Android's gallery that is 5.1 of the library's 13.4 MB, and 4.2 of its 7.5 MB once compressed for
a download. A panic's report and `LastCrash` still name every function and line: the Go runtime
keeps its own table for that. Leave them out of the command only to step through the program
with a debugger.

A program that draws with the phone's fonts (Roboto, in `/system/fonts`) can add `-tags
ownfonts`. It leaves the built-in Go fonts out and keeps Lucide's icons: 0.6 MB less for Go UI's
library. `-tags "ownfonts ownicons"` leaves Lucide out too, 1.5 MB in all. That is for a program
that gives its icon font in `overlay.Fonts.Icons` (see *A program's own fonts* in the overlay
guide).

On a Mac the NDK's folder is `prebuilt/darwin-x86_64`. A package then holds
`lib/arm64-v8a/libprogram.so` and a manifest whose activity is `android.app.NativeActivity`, with
`android.app.lib_name` set to `program`. go-renderer's `Activity` takes its place to know which
notification opened the program
([notifications](22-android-notifications-access-and-files.md#notifications-and-the-phones-services)).

For a screen reader, the keyboard's text, the phone's own emoji, choosing files and notifications,
the package also holds `classes.dex`. It is compiled from every file of `platform/android/java`
(`java.Sources`; `javac`, then the build tools' `d8`), and the manifest says
`android:hasCode="true"`. Without it, the program runs without them. Go UI for Android's
`go-ui-apk` does it all with the Android SDK's tools. The 16 KB alignment is what phones with 16
KB memory pages (Android 15 and later) need.

## Typing, notifications, screen readers, emoji and files

What a phone offers only to Java has two pages of its own. The keyboard's text, mice, touchpads
and pens are in [typing and pointing on Android](16-android-text-and-access.md). Notifications,
TalkBack, the phone's own emoji and its document chooser are in [notifications, access and files
on Android](22-android-notifications-access-and-files.md).

## Turning the phone

`StartRotation` starts the phone's rotation sensor and `Rotation` reads how the screen is turned,
as a camera's orientation. A camera turned by it looks out of the back of the phone, the room's up
its y, so the screen becomes a window into the scene. `StopRotation` stops it again: the sensor
draws power, so a program starts it only while it looks through the phone.

- **The game rotation vector.** It leaves the compass out, so a magnet does not swing the view; the
  heading it starts with is arbitrary, and a program keeps its own from there. A phone without it
  falls back to the rotation vector, and `StartRotation` says false on one with neither.
- **Its own thread.** A thread waits on the sensor's queue and keeps the latest reading, about 125
  a second; `Rotation` takes it whenever a frame draws. The sensor does not wake the window, so a
  program that follows it asks for frames while it does.
- **The screen's way up.** The sensor turns the phone's own axes. The window reads how far the
  display is turned (`Display.getRotation`) each time the configuration changes. `Rotation` turns
  the axes with it, so the view stays upright on the phone's side too.

## Without a window

A headset does not show the activity's window. An OpenXR runtime takes each eye's picture from
images of its own (its *swapchains*) and puts them before the eyes itself. `RunHeadset` is `Run` for
that case; [Drawing for a headset](14-headsets.md#openxr-in-go-for-meta-quest) points to the OpenXR session that uses it.

| | `Run` | `RunHeadset` |
|---|---|---|
| Draws into | the activity's window | the runtime's images; the window is never drawn on |
| OpenGL ES | 3, else 2, on the window's surface | 3 only, current on a 16×16 pbuffer (no surface at all if the driver has no pbuffer) |
| Waits | on its looper until something happens | never: `frame` paces itself, with the runtime's `xrWaitFrame` |
| Frames | when something changed, capped | `frame` is called again and again until it returns false |
| Touches and keys | the input state | dropped: the controls come through OpenXR |

- **What `frame` gets.** `Headset` carries what the runtime asks for when a session is made on
  OpenGL ES: the Java VM, the activity (a global reference), and the EGL display, configuration and
  context the drawing thread holds. They are numbers (`uintptr`), not Go pointers. A global
  reference is an encoded index and an EGL display is often just 1, which Go's garbage collector
  must never mistake for an address. The package that speaks to the runtime (Go for Meta Quest's
  `openxr`) turns them back into C handles. It keeps them only while `frame` runs on this thread.
- **The activity's news is still read**, without sleeping, at the top of each turn. Android still
  hands the activity a window and an input queue, and waits until they are let go before taking
  them away. The queue's events are finished at once: touches dropped, keys left to Android (the
  volume). Back is not left to it, as it would otherwise close the activity behind the program.
- **Paused and resumed.** `Hidden` is called when the activity is paused (the headset taken off,
  the system's menu over the program). `Shown` is called when it is resumed, the first time too.
  `frame` keeps being called while paused. The runtime then says the session is not running, and
  the session's `BeginFrame` waits a short moment instead of a frame.
- **The end.** When `frame` returns false, the context is let go, and the thread ends as the
  window's does. The activity is finished, `RunHeadset` returns, and the activity's later news is
  still answered. A driver that gives no OpenGL ES 3 context ends it the same way, with
  `android.headset-context-not-made`.

## Not yet

- Emoji sequences joined by U+200D (a family, a skin tone) show as their parts.
- Keyboards for Chinese and Japanese, which compose the same way, are not tried yet.
- A long press is not recognised; only its buzz is there (`FeelLongPress`).
- Instanced drawing with OpenGL ES 3, and the full scene renderer (shadows, sky, waves) on phones.

---

[← All the documentation](../1-overview.md)
