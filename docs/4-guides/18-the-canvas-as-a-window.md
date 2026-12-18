# 🖼️ The canvas as a window

In a web page there is no window to open, so package `browser` makes a canvas behave like one. It
gives a program the same sizes, input and loop as the desktop. This page goes through each part,
and through the few places where a browser cannot do what the desktop does. How to build and run
a program for a page is in [in a web browser](5-web.md).

- **Size and density.** The canvas fills its place in the page. Its drawing buffer is that size
  times `devicePixelRatio`, so text is rasterised at its real pixel size. As on the desktop, the
  cursor is in layout pixels (`WindowWidth`) and drawing in device pixels (`FramebufferWidth`).
- **Input.** Pointer events (mouse, pen and touch alike), the wheel and the keyboard fill an
  `input.State`. A finger is also the pointer, as on Android (`input.TouchPointer`). Every finger
  on the screen is listed in `State.Touches`, for gestures.
- **Keys.** Keys follow their place on the keyboard (`KeyboardEvent.code`), as GLFW's do. The
  exceptions are + and -, which follow the character they write, as on the desktop. So they zoom on
  any layout. The places where the US layout has = and - are + and - only where they write them.
  A page learns what a key writes without Shift from the layout, where the browser tells it
  (`navigator.keyboard`, in Chromium). Otherwise it learns from a press without Shift. Elsewhere a
  key first pressed with Shift is read by its place, which can differ from the desktop. The Spanish
  + key reads as ] and its ' key as -, until each is pressed once without Shift.
- **Typed characters** come from `KeyboardEvent.key`, every character of it: a conjunct key
  (क्ष) types all three. Control or Command makes a shortcut that types nothing. But Control with Alt is AltGr, as browsers on Windows report it, and types its
  "@" or "€". The canvas takes the focus when pressed, and lets go of held keys when it loses it.
  On a Mac a key let go while Command is held sends no keyup. So letting go of Command also lets go
  of the keys pressed while it was held.
- **Mouse buttons.** A button pressed or let go while another is held arrives only in the event's
  `buttons`, which the canvas follows. So a right click inside a left drag works as on the
  desktop. A drag that began outside the canvas presses nothing.
- **The wheel.** Browsers count a turn of the wheel in different units: most in pixels, Firefox in
  lines of text. A wheel event may also come in whole pages. A program should not care which, so
  every unit becomes the input's notches, as GLFW reports them. A notch is 100 pixels
  (`input.PixelsPerScrollLine`), or three lines. A page is one screen, the window's `innerHeight`,
  whatever element the pointer is over, as the UI Events standard defines it. If the window does
  not say, it is the canvas's height, and 600 pixels if neither has a size yet.
- **Locking the pointer.** `State.LockCursor(true)` locks the pointer to the canvas through the
  Pointer Lock API, as the desktop's `CursorLock` disables GLFW's cursor. The pointer disappears,
  and its movement (`movementX`, `movementY`) moves the cursor on past the canvas's edges. So a
  camera turned by the mouse reads the same `CursorDeltaX`. Two things differ from the desktop.
  A browser locks the pointer only while the page answers a press or a key. So a lock asked for in
  an update comes at the next click. And Escape always ends it, after which `CursorLocked()` turns
  false, as `Fullscreen()` does when the person leaves the whole screen. A browser may refuse the
  lock (a sandboxed frame, a request right after Escape). Then it is told once on `log/slog`'s
  default logger as `browser.cursor-lock-refused`, and the pointer stays free.
- **Clipboard.** Copied text is kept by the page and offered to the system clipboard. Pasting takes
  what the browser's paste event brings. Reading the system clipboard at any other time needs a
  permission, so it is not done.
- **The loop.** `browser.Run` is `desktop.Run`'s twin: the same fixed-step clock (in `window`,
  shared by both), the same drawing on demand. It asks for an animation frame only when something
  happens (an event, a size change, `RequestFrame`, `browser.Wake`). So a page left alone draws no
  frames at all. Each frame runs with `window.Clock.Frame`, so a program's pace follows the clock
  whatever the screen's rate. When the mouse leaves the canvas with no button held, the pointer
  goes off it, so nothing stays hovered. A drag, which the canvas captured, goes on.
- **Inside a page's own application.** A program can be one screen of a larger web application,
  drawing in a canvas the page gives it (`go-ui/window.Options.Canvas`). When the page takes that
  screen away, it asks the program to stop (`browser.Stop`). `Run` returns after one more frame.
  Every listener the canvas added (the document's paste among them) and its size observer come off
  the page. So nothing calls into a program that has exited. Opening the screen again starts the
  program again.
- **A context the browser takes away.** A browser may take the WebGL context back: a GPU reset, a
  phone that put the tab aside, too many contexts on one page. It gives it back only to a page that
  asks, and the canvas asks. Every shader, buffer and texture made before is gone by then. So
  `WebGL.OnRestored` sets what makes the program's renderers again; the island and the emoji page
  remake theirs. A program that sets nothing has its page reloaded instead: it draws again, but
  starts over. A renderer may be made while the context is lost (lost again during the remake, or
  already lost when the page opened). It fails with `gles.shader-not-compiled`, saying the context
  is lost. The next time the context comes back, `OnRestored` runs again. Until then, an old
  renderer the program kept draws nothing, without failing.

---

[← In a web browser](5-web.md) · [All the documentation](../1-overview.md)
