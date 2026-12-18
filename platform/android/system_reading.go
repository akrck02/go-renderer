//go:build android

package android

/*
#include <stdlib.h>
#include "activity.h"

// edges is what the system's bars cover of each edge, in screen pixels, and whether the window's
// own insets were known. current_insets answers it by value, so Go passes C no address of its own
// variables, which cgo would move to the heap at every frame while the keyboard is up.
typedef struct { int top, bottom, left, right, known; } edges;

static edges current_insets(JNIEnv *env) {
	edges read = {0};
	read.known = window_insets(env, &read.top, &read.bottom, &read.left, &read.right);
	return read;
}
*/
import "C"

import (
	"sync/atomic"
	"unsafe"

	"github.com/akrck02/go-renderer/draw2d"
)

// Insets are what the system's bars cover of each edge, in layout pixels.
type Insets struct{ Top, Bottom, Left, Right float32 }

// CurrentInsets returns what the system's bars cover, as last read.
func CurrentInsets() Insets {
	if read := insets.Load(); read != nil {
		return *read
	}
	return Insets{}
}

// SystemPrefersDark tells whether the phone is in its dark theme, as last read.
func SystemPrefersDark() bool { return systemDark.Load() }

// readSystem reads the screen's density, the phone's theme and the colours of its wallpaper.
func (current *activityWindow) readSystem() {
	density := float32(C.screen_density())
	current.reader.scale = 1
	if density > 0 {
		current.reader.scale = density / baselineDensity
	}
	if current.javaEnvironment != nil {
		systemDark.Store(C.night_mode(current.javaEnvironment) != 0)
		textScale.Store(float32(C.font_scale(current.javaEnvironment)))
		readPalettes(current.javaEnvironment)
		displayQuarterTurns.Store(int32(C.display_quarter_turns(current.javaEnvironment)))
	}
	current.insetsOK = false
}

// baselineDensity is the screen density, in dots per inch, at which a layout pixel is a screen
// pixel: layout pixels are Android's dp, 1/160 inch (DisplayMetrics.DENSITY_DEFAULT).
const baselineDensity = 160

// readInsets reads what the system's bars cover until the window's own insets are known; before the
// window is shown Android only knows the bars' standard heights.
func (current *activityWindow) readInsets() {
	// while typing, the on-screen keyboard comes and goes over the bottom of the window
	if (current.insetsOK && !keyboardShown) || current.javaEnvironment == nil {
		return
	}
	read := C.current_insets(current.javaEnvironment)
	if read.known != 0 {
		current.insetsOK = true
	} else {
		read.top, read.bottom = C.int(barHeight(current.javaEnvironment, "status_bar_height")), C.int(barHeight(current.javaEnvironment, "navigation_bar_height"))
	}
	scale := current.reader.scale
	now := Insets{Top: float32(read.top) / scale, Bottom: float32(read.bottom) / scale, Left: float32(read.left) / scale, Right: float32(read.right) / scale}
	if CurrentInsets() != now {
		changed := now // a new value only when they changed: they are read every frame while typing
		insets.Store(&changed)
	}
}

// barHeight is one of the system's bars' standard height, in screen pixels, by its resource
// name.
func barHeight(javaEnvironment *C.JNIEnv, name string) int {
	text := C.CString(name)
	defer C.free(unsafe.Pointer(text))
	return int(C.bar_height(javaEnvironment, text))
}

// paletteTones are the shades of each of Android's system palettes, by the numbers in their names:
// 0 is white, 1000 black, 500 the palette's middle.
var paletteTones = [13]int{0, 10, 50, 100, 200, 300, 400, 500, 600, 700, 800, 900, 1000}

// Palettes are the colours Android 12 and later make from the wallpaper (Material You). There are
// three accent palettes and two neutral ones, each in 13 shades from white (0) to black (1000).
// Android names them system_accent1_0, …_10, …_50, …_100 and on by hundreds. An application that takes its
// colours from them matches the phone, as the system's own do.
type Palettes struct {
	Accent1, Accent2, Accent3, Neutral1, Neutral2 [13]draw2d.Color
}

var systemPalettes atomic.Pointer[Palettes]

// SystemPalettes returns the phone's palettes as last read, and false on a phone without them
// (before Android 12) or before the window has read them. They are read again when the activity
// comes back or its configuration changes, which is when the wallpaper's colours change.
func SystemPalettes() (Palettes, bool) {
	palettes := systemPalettes.Load()
	if palettes == nil {
		return Palettes{}, false
	}
	return *palettes, true
}

// readPalettes asks Android for its palettes through JNI.
func readPalettes(javaEnvironment *C.JNIEnv) {
	names := []string{"accent1", "accent2", "accent3", "neutral1", "neutral2"}
	cNames := make([]*C.char, len(names))
	for index, name := range names {
		cNames[index] = C.CString(name)
		defer C.free(unsafe.Pointer(cNames[index]))
	}
	var tones [len(paletteTones)]C.int
	for index, tone := range paletteTones {
		tones[index] = C.int(tone)
	}
	pinnedNames := (**C.char)(C.malloc(C.size_t(len(names)) * C.size_t(unsafe.Sizeof(uintptr(0)))))
	defer C.free(unsafe.Pointer(pinnedNames))
	copy(unsafe.Slice(pinnedNames, len(names)), cNames)
	var colours [5 * len(paletteTones)]C.uint
	if C.system_colours(javaEnvironment, pinnedNames, C.int(len(names)), &tones[0], C.int(len(paletteTones)), &colours[0]) == 0 {
		systemPalettes.Store(nil)
		return
	}
	var palettes Palettes
	for palette, shades := range []*[13]draw2d.Color{&palettes.Accent1, &palettes.Accent2, &palettes.Accent3, &palettes.Neutral1, &palettes.Neutral2} {
		for tone := range paletteTones {
			shades[tone] = fromARGB(uint32(colours[palette*len(paletteTones)+tone]))
		}
	}
	systemPalettes.Store(&palettes)
}

// fromARGB turns Android's packed colour into the renderer's.
func fromARGB(packed uint32) draw2d.Color {
	channel := func(shift uint) float32 { return float32((packed>>shift)&0xff) / 255 }
	return draw2d.Color{channel(16), channel(8), channel(0), channel(24)}
}
