//go:build nintendo3ds

package nintendo3ds

/*
#cgo CFLAGS: -Wno-ignored-attributes
#include <3ds.h>
#include <citro3d.h>

// The same transfer to the screen as the top screen's (nintendo3ds.go).
#define BOTTOM_TRANSFER_FLAGS \
	(GX_TRANSFER_FLIP_VERT(0) | GX_TRANSFER_OUT_TILED(0) | GX_TRANSFER_RAW_COPY(0) | \
	GX_TRANSFER_IN_FORMAT(GX_TRANSFER_FMT_RGBA8) | GX_TRANSFER_OUT_FORMAT(GX_TRANSFER_FMT_RGB8) | \
	GX_TRANSFER_SCALING(GX_TRANSFER_SCALE_NO))

// openBottomScreen makes a picture for the bottom screen, a 240 × 320 portrait panel on its side
// like the top one, with depth, so it can show a scene as well as an interface.
static C3D_RenderTarget* openBottomScreen(void) {
	C3D_DEPTHTYPE depth;
	depth.__i = GPU_RB_DEPTH24_STENCIL8;
	C3D_RenderTarget* target = C3D_RenderTargetCreate(240, 320, GPU_RB_RGBA8, depth);
	if (target != NULL) C3D_RenderTargetSetOutput(target, GFX_BOTTOM, GFX_LEFT, BOTTOM_TRANSFER_FLAGS);
	return target;
}

static void drawOn(C3D_RenderTarget* target) {
	C3D_FrameDrawOn(target);
}

static void clearBottom(C3D_RenderTarget* target, u32 clearColour) {
	C3D_RenderTargetClear(target, C3D_CLEAR_ALL, clearColour, 0);
	C3D_FrameDrawOn(target);
}
*/
import "C"

import "github.com/akrck02/go-renderer/failure"

// The bottom screen's size, which interfaces are laid out for. It is also the touch screen.
const (
	SecondScreenWidth  = 320
	SecondScreenHeight = 240
)

// SecondScreen is the bottom screen, drawn by citro3d (instead of the text console of
// OpenSecondScreenConsole).
type SecondScreen struct {
	target *C.C3D_RenderTarget
}

// OpenSecondScreen prepares the bottom screen for drawing, after Open.
func OpenSecondScreen() (*SecondScreen, error) {
	target := C.openBottomScreen()
	if target == nil {
		return nil, failure.Wrap(ScreenNotOpened, "the bottom screen", nil)
	}
	return &SecondScreen{target: target}, nil
}

// Surface is a screen the GPU draws a frame on: the top one or the bottom one.
type Surface interface {
	clear(colour uint32) // clears it for one picture and makes the next draws go to it
	resume()             // makes the next draws go to it again, after a pass drew elsewhere
	size() (width, height int)
}

func (screen *SecondScreen) clear(colour uint32) { C.clearBottom(screen.target, C.u32(colour)) }
func (screen *SecondScreen) resume()             { C.drawOn(screen.target) }
func (screen *SecondScreen) size() (int, int)    { return SecondScreenWidth, SecondScreenHeight }
func (screen *Screen) clear(colour uint32)       { screen.Clear(colour) }
func (screen *Screen) size() (int, int)          { return ScreenWidth, ScreenHeight }
