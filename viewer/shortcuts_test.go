package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/window"
)

// These lock in what a person at the keyboard relies on from the viewer's steps, through what a
// step leaves in the scene and the camera, before the viewer's insides change.

const stepSeconds = 1.0 / 60

// openViewer starts a viewer of the scene, as Run would, without a window.
func openViewer(test *testing.T, world *scene.Scene) (*viewer, *window.Application) {
	test.Helper()
	session := newViewer(world, false)
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.FramebufferWidth, app.Input.FramebufferHeight = 800, 500
	stepOnce(test, session, app)
	return session, app
}

func stepOnce(test *testing.T, session *viewer, app *window.Application) {
	test.Helper()
	if err := session.advance(app, stepSeconds); err != nil {
		test.Fatal(err)
	}
	app.Input.Feed().EndFrame()
}

// press presses a key for one step and lets it go.
func press(test *testing.T, session *viewer, app *window.Application, key input.Key) {
	test.Helper()
	app.Input.Feed().SetKey(key, true)
	stepOnce(test, session, app)
	app.Input.Feed().SetKey(key, false)
	stepOnce(test, session, app)
}

func TestFTurnsTheFogOffAndBackToTheScenes(test *testing.T) {
	world := sample.Island()
	near, far := world.Environment.FogNear, world.Environment.FogFar
	session, app := openViewer(test, world)
	press(test, session, app, input.KeyF)
	if world.Environment.FogFar != 0 {
		test.Fatalf("F left the fog at %v", world.Environment.FogFar)
	}
	press(test, session, app, input.KeyF)
	if world.Environment.FogNear != near || world.Environment.FogFar != far {
		test.Fatalf("got fog %v–%v; want the scene's own %v–%v", world.Environment.FogNear, world.Environment.FogFar, near, far)
	}
}

func TestMGoesToTheMapThenIsometricThenBackWithTheFog(test *testing.T) {
	world := sample.Island()
	far := world.Environment.FogFar
	session, app := openViewer(test, world)
	press(test, session, app, input.KeyM)
	if app.Camera.OrthographicHeight == 0 || world.Environment.FogFar != 0 {
		test.Fatalf("the map is drawn in perspective (%v) or under fog (%v)", app.Camera.OrthographicHeight, world.Environment.FogFar)
	}
	straightDown := app.Camera.Position
	press(test, session, app, input.KeyM)
	if app.Camera.OrthographicHeight == 0 || app.Camera.Position == straightDown {
		test.Fatal("a second M did not turn the map isometric")
	}
	press(test, session, app, input.KeyM)
	if app.Camera.OrthographicHeight != 0 || world.Environment.FogFar != far {
		test.Fatalf("a third M left the map (height %v, fog %v)", app.Camera.OrthographicHeight, world.Environment.FogFar)
	}
}

func TestTabWalksAtTrueHeightsAndGivesTheExaggerationBack(test *testing.T) {
	world := sample.Island()
	world.Environment.VerticalScale = 3
	session, app := openViewer(test, world)
	press(test, session, app, input.KeyTab)
	if world.Environment.VerticalScale != 1 {
		test.Fatalf("walking at a vertical scale of %v", world.Environment.VerticalScale)
	}
	press(test, session, app, input.KeyTab)
	if world.Environment.VerticalScale != 3 {
		test.Fatalf("back from walking at %v; want the 3 the scene had", world.Environment.VerticalScale)
	}
}

func TestNPutsTheSunBelowTheHorizonAndBack(test *testing.T) {
	world := sample.Island()
	day := world.Environment.SunDirection
	session, app := openViewer(test, world)
	press(test, session, app, input.KeyN)
	if world.Environment.SunDirection[1] >= 0 {
		test.Fatalf("at night the sun points %v", world.Environment.SunDirection)
	}
	press(test, session, app, input.KeyN)
	for axis := range 3 {
		if math.Abs(float64(world.Environment.SunDirection[axis]-day[axis])) > 1e-4 {
			test.Fatalf("back to day the sun points %v; want %v", world.Environment.SunDirection, day)
		}
	}
}

func TestXAndZKeepTheExaggerationBetweenOneAndEight(test *testing.T) {
	world := sample.Island()
	session, app := openViewer(test, world)
	for _, held := range []struct {
		key  input.Key
		want float32
	}{{input.KeyX, 8}, {input.KeyZ, 1}} {
		app.Input.Feed().SetKey(held.key, true)
		if err := session.advance(app, 60); err != nil {
			test.Fatal(err)
		}
		app.Input.Feed().SetKey(held.key, false)
		app.Input.Feed().EndFrame()
		if world.Environment.VerticalScale != held.want {
			test.Fatalf("a minute of %v gives %v; want %v", held.key, world.Environment.VerticalScale, held.want)
		}
	}
}

func TestAKeyboardTheProgramClaimedTriggersNoShortcut(test *testing.T) {
	world := sample.Island()
	far := world.Environment.FogFar
	session, app := openViewer(test, world)
	session.update = func(_ *scene.Scene, state *input.State, _ float64) { state.ClaimKeyboard() }
	press(test, session, app, input.KeyF)
	if world.Environment.FogFar != far {
		test.Fatal("F typed into the program's text field turned the fog off")
	}
}
