package viewer

import (
	"math"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint/camera"
	"github.com/akrck02/go-renderer/window"
)

// These lock in what a person at the keyboard relies on from the viewer's steps, through what a
// step leaves in the scene and the camera, before the viewer's insides change.

const stepSeconds = 1.0 / 60

// openViewer starts a viewer of the scene, as Run would, without a window.
func openViewer(test *testing.T, world *scene.Scene) (*viewer, *window.Application) {
	test.Helper()
	session := newViewer(world)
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

// A program may exaggerate the ground beyond what X and Z reach (a flat plain at 10, a mountain
// at 0.5); the keys must not take that away while nobody presses them, and pressing one only
// moves the scale its own way.
func TestAnExaggerationTheProgramSetIsKeptUntilXOrZMoveIt(test *testing.T) {
	for _, set := range []struct {
		scale float32
		away  input.Key // the key that would push it further out of the keys' range
		key   input.Key // the key that moves it back toward that range
		want  float32   // after a minute of that key
	}{{0.5, input.KeyZ, input.KeyX, 8}, {10, input.KeyX, input.KeyZ, 1}} {
		world := sample.Island()
		world.Environment.VerticalScale = set.scale
		session, app := openViewer(test, world)
		if err := session.advance(app, 1); err != nil {
			test.Fatal(err)
		}
		if world.Environment.VerticalScale != set.scale {
			test.Fatalf("a second with no key turned the program's %v into %v", set.scale, world.Environment.VerticalScale)
		}
		app.Input.Feed().SetKey(set.away, true)
		if err := session.advance(app, 1); err != nil {
			test.Fatal(err)
		}
		app.Input.Feed().SetKey(set.away, false)
		app.Input.Feed().EndFrame()
		if world.Environment.VerticalScale != set.scale {
			test.Fatalf("%v pressed at the program's %v gave %v; want it left there", set.away, set.scale, world.Environment.VerticalScale)
		}
		app.Input.Feed().SetKey(set.key, true)
		if err := session.advance(app, 60); err != nil {
			test.Fatal(err)
		}
		if world.Environment.VerticalScale != set.want {
			test.Fatalf("a minute of %v from %v gives %v; want %v", set.key, set.scale, world.Environment.VerticalScale, set.want)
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

// A new walking speed is told on screen, where the person walking reads it, not printed.
func TestANewWalkingSpeedIsShownAsANotice(test *testing.T) {
	session := &viewer{world: &scene.Scene{}, sceneSize: 100, cameras: cameraModes{walk: &camera.Walk{Speed: 1, RunFactor: 4},
		walkLimits: walkingSpeedLimits(100, 1), sceneSize: 100}} // as newViewer sets them
	state := input.NewState()
	state.Feed().SetKey(input.KeyRightBracket, true)
	session.adjustWalkingSpeed(state)
	notices := session.world.Overlay.Notices
	if len(notices) != 1 || !strings.Contains(notices[0].Text, "1.5") {
		test.Fatalf("notices %+v, want one with the new speed", notices)
	}
}

func TestOTurnsTheShadowsOffAndBackOn(test *testing.T) {
	session, app := openViewer(test, sample.Island())
	shown := session.shadowsEnabled
	press(test, session, app, input.KeyO)
	if session.shadowsEnabled == shown {
		test.Fatalf("O left the shadows shown: %v", shown)
	}
	press(test, session, app, input.KeyO)
	if session.shadowsEnabled != shown {
		test.Fatalf("a second O left the shadows shown: %v; want %v", session.shadowsEnabled, shown)
	}
}

// ] walks faster and [ slower, each press by half again, and never past the speeds that suit
// the scene's size: a walker held at ] does not shoot off the island.
func TestTheBracketsWalkFasterAndSlowerWithinTheScenesLimits(test *testing.T) {
	session, app := openViewer(test, sample.Island())
	walk, limits := session.cameras.walk, session.cameras.walkLimits
	start := walk.Speed
	press(test, session, app, input.KeyLeftBracket)
	if walk.Speed >= start {
		test.Fatalf("[ walks at %v, from %v; want slower", walk.Speed, start)
	}
	for _, held := range []struct {
		key   input.Key
		limit float32
	}{{input.KeyRightBracket, limits[1]}, {input.KeyLeftBracket, limits[0]}} {
		for range 40 {
			press(test, session, app, held.key)
		}
		if walk.Speed != held.limit {
			test.Errorf("%v pressed 40 times walks at %v; want the limit %v", held.key, walk.Speed, held.limit)
		}
	}
}

// Z and X change the exaggeration only from above: a walker stands on the true ground, which
// Tab gave back, and the keys must not lift it off.
func TestXAndZLeaveTheGroundAloneWhileWalking(test *testing.T) {
	world := sample.Island()
	session, app := openViewer(test, world)
	press(test, session, app, input.KeyTab)
	walking := world.Environment.VerticalScale
	app.Input.Feed().SetKey(input.KeyX, true)
	if err := session.advance(app, 1); err != nil {
		test.Fatal(err)
	}
	app.Input.Feed().SetKey(input.KeyX, false)
	app.Input.Feed().EndFrame()
	if world.Environment.VerticalScale != walking {
		test.Errorf("X while walking changed the exaggeration from %v to %v", walking, world.Environment.VerticalScale)
	}
}
