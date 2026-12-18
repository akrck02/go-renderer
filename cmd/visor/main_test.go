package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// printedBy runs the visor in this process and gives what it printed on stderr.
func printedBy(test *testing.T, arguments ...string) string {
	test.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		test.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = writer
	run(arguments)
	os.Stderr = saved
	writer.Close()
	var printed bytes.Buffer
	if _, err := printed.ReadFrom(reader); err != nil {
		test.Fatal(err)
	}
	return printed.String()
}

// errorCode is an error's code as failure.Define names them: a package, a dot, words joined by
// hyphens, then a colon.
var errorCode = regexp.MustCompile(`(^|: )[a-z0-9]+\.[a-z]+(-[a-z]+)*: `)

// Every failure the visor prints before a window opens starts with a code a program or a person
// can search for, as the scene's own load failures do (loaders.…).
func TestEveryFailureBeforeTheWindowIsPrintedWithItsCode(test *testing.T) {
	folder := test.TempDir()
	cases := [][]string{
		{"-sample", "nowhere"},
		{"-cpu-profile", filepath.Join(folder, "missing", "cpu.prof"), "-sample", "island"},
		{filepath.Join(folder, "missing.glb")},
		{"-width", "0"},
		{"-no-such-flag"},
	}
	for _, arguments := range cases {
		printed := printedBy(test, arguments...)
		if !errorCode.MatchString(printed) {
			test.Errorf("visor %v printed %q, without a code", arguments, printed)
		}
	}
}

// A size that is a positive number but too big to be a size is refused, and the refusal says so:
// not-positive, the code for 0 and less, tells someone who typed a large positive number the wrong
// thing to fix.
func TestATooLargeWindowSizeIsNotCalledNotPositive(test *testing.T) {
	for _, size := range []string{"99999999999999999999", "1e9"} {
		if printed := printedBy(test, "-width", size, "-sample", "island"); strings.Contains(printed, "not-positive") {
			test.Errorf("visor -width %s printed %q", size, printed)
		}
	}
}

// A command line that names nothing to open, an unknown sample, a missing file or a flag the visor
// does not know ends with the usage code, before any window opens.
func TestACommandLineWithNothingToOpenEndsWithTheUsageCode(test *testing.T) {
	missing := filepath.Join(test.TempDir(), "missing.glb")
	for _, arguments := range [][]string{{}, {"-sample", "nowhere"}, {missing}, {"-no-such-flag"}} {
		if code := run(arguments); code != usageFailed {
			test.Errorf("visor %v gave exit code %d; want %d", arguments, code, usageFailed)
		}
	}
}

// Go's flag package stops at the first argument that is not a flag, so in "visor scene.glb -walk"
// the -walk is a second scene file. The visor then takes the command line for one that names no
// scene (NoScene) and prints only its usage, which the guide keeps for a missing scene alone: a
// person who named a scene and put a flag after it, or named two scenes, is told nothing of what
// was wrong. Such a command line is refused with a code, and the words name what was left over.
func TestArgumentsAfterTheSceneAreRefusedWithACodeThatNamesThem(test *testing.T) {
	scene := filepath.Join(test.TempDir(), "scene.glb")
	for _, arguments := range [][]string{{scene, "-walk"}, {scene, scene}} {
		printed := printedBy(test, arguments...)
		leftOver := arguments[1]
		if !errorCode.MatchString(printed) || !strings.Contains(printed, leftOver) {
			test.Errorf("visor %v printed, without a code naming %s:\n%.300s", arguments, leftOver, printed)
		}
	}
}

// screenTests names the variable that lets tests open windows, as in window/desktop.
const screenTests = "GO_RENDERER_SCREEN_TESTS"

// longestRun is how long a run that should end by itself may take.
const longestRun = 10 * time.Second

// builtVisor builds the visor into the test's folder, or skips without a screen.
func builtVisor(test *testing.T) string {
	test.Helper()
	if os.Getenv(screenTests) == "" {
		test.Skip("opens a window: run with " + screenTests + "=1 (under xvfb-run)")
	}
	binary := filepath.Join(test.TempDir(), "visor")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		test.Fatalf("building the visor: %v\n%s", err, output)
	}
	return binary
}

// runVisor runs the visor with arguments, and gives its exit code (-1 when it had to be stopped)
// and everything it printed.
func runVisor(test *testing.T, binary string, arguments ...string) (int, string) {
	test.Helper()
	context, cancel := context.WithTimeout(context.Background(), longestRun)
	defer cancel()
	command := exec.CommandContext(context, binary, arguments...)
	var printed bytes.Buffer
	command.Stdout, command.Stderr = &printed, &printed
	err := command.Run()
	if context.Err() != nil {
		return -1, printed.String()
	}
	if exit, found := errors.AsType[*exec.ExitError](err); found {
		return exit.ExitCode(), printed.String()
	}
	if err != nil {
		test.Fatal(err)
	}
	return 0, printed.String()
}

// A window size of 0 or less is a mistake on the command line: the usage code, said in words, not
// a panic from GLFW (0) or a C assertion that aborts (negative).
func TestAWindowSizeOfZeroOrLessEndsWithTheUsageCode(test *testing.T) {
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	for _, size := range [][]string{{"-width", "0", "-height", "0"}, {"-width", "-5"}} {
		code, printed := runVisor(test, binary, append(size, "-sample", "island", "-capture", capture)...)
		if code != usageFailed || strings.Contains(printed, "panic:") || strings.Contains(printed, "Assertion") {
			test.Errorf("visor %v ended with %d and printed:\n%s", size, code, printed)
		}
	}
}

// A benchmark of no frames, or fewer, is a mistake: the usage code, not a session that opens and
// waits for someone to close it.
func TestABenchmarkOfNoFramesEndsWithTheUsageCode(test *testing.T) {
	binary := builtVisor(test)
	for _, frames := range []string{"0", "-3"} {
		if code, printed := runVisor(test, binary, "-sample", "island", "-benchmark", frames); code != usageFailed {
			test.Errorf("visor -benchmark %s ended with %d and printed:\n%s", frames, code, printed)
		}
	}
}

// A capture with a zoom that is not a number ends at once, refused with the usage code and
// viewer.not-finite, as every number flag that is not finite is.
func TestACaptureWithAZoomThatIsNotANumberEnds(test *testing.T) {
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	code, printed := runVisor(test, binary, "-sample", "island", "-zoom", "NaN", "-capture", capture)
	if code != usageFailed || !strings.Contains(printed, "viewer.not-finite") {
		test.Errorf("visor -zoom NaN -capture ended with %d (-1: stopped after %v) and printed:\n%s", code, longestRun, printed)
	}
}

// A capture into a path that is a folder fails as a session, with the frame-not-saved code.
func TestACaptureIntoAFolderFailsWithItsCode(test *testing.T) {
	binary := builtVisor(test)
	folder := test.TempDir()
	code, printed := runVisor(test, binary, "-sample", "island", "-capture", folder)
	if code != failed || !strings.Contains(printed, "opengl.frame-not-saved") {
		test.Errorf("a capture into a folder ended with %d and printed:\n%s", code, printed)
	}
}

// A window wider or taller than X11 allows (its sides are 16-bit, 32,767 at most) is refused with
// a code, as a size of 0 is. When -width and -height took anything up to math.MaxInt32, Xlib's own
// error handler ended the process with "X Error of failed request: BadValue" and exit 1: no code,
// and nothing the visor would do on its way out (a CPU profile) was done.
func TestAWindowTooBigForTheWindowSystemIsRefusedWithACode(test *testing.T) {
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	code, printed := runVisor(test, binary, "-width", "50000", "-height", "50000", "-sample", "island", "-capture", capture)
	if code == 0 || strings.Contains(printed, "X Error") || !errorCode.MatchString(printed) {
		test.Errorf("visor -width 50000 -height 50000 ended with %d and printed:\n%.400s", code, printed)
	}
}

// writeDocument writes a .glb holding only a JSON document, at path.
func writeDocument(test *testing.T, path string, document map[string]any) {
	test.Helper()
	text, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	for len(text)%4 != 0 {
		text = append(text, ' ')
	}
	container := binary.LittleEndian.AppendUint32(nil, 0x46546C67) // "glTF"
	container = binary.LittleEndian.AppendUint32(container, 2)
	container = binary.LittleEndian.AppendUint32(container, uint32(20+len(text)))
	container = binary.LittleEndian.AppendUint32(container, uint32(len(text)))
	container = binary.LittleEndian.AppendUint32(container, 0x4E4F534A) // "JSON"
	if err := os.WriteFile(path, append(container, text...), 0o644); err != nil {
		test.Fatal(err)
	}
}

// Scenes with nothing to draw (only a camera, only a light, no scene at all) still open and are
// captured, and a path with spaces and letters outside ASCII is read as it is.
func TestScenesWithNothingToDrawAreCaptured(test *testing.T) {
	binary := builtVisor(test)
	folder := filepath.Join(test.TempDir(), "ñandú ☀")
	if err := os.Mkdir(folder, 0o755); err != nil {
		test.Fatal(err)
	}
	documents := map[string]map[string]any{
		"only a camera.glb": {"asset": map[string]any{"version": "2.0"}, "scene": 0, "scenes": []any{map[string]any{"nodes": []int{0}}},
			"cameras": []any{map[string]any{"type": "perspective", "perspective": map[string]any{"yfov": 1, "znear": 0.1}}},
			"nodes":   []any{map[string]any{"camera": 0, "translation": []float32{0, 2, 5}}}},
		"only a light.glb": {"asset": map[string]any{"version": "2.0"}, "extensionsUsed": []string{"KHR_lights_punctual"},
			"extensions": map[string]any{"KHR_lights_punctual": map[string]any{"lights": []any{map[string]any{"type": "point"}}}},
			"scene":      0, "scenes": []any{map[string]any{"nodes": []int{0}}},
			"nodes": []any{map[string]any{"extensions": map[string]any{"KHR_lights_punctual": map[string]any{"light": 0}}}}},
		"nothing.glb": {"asset": map[string]any{"version": "2.0"}},
	}
	for name, document := range documents {
		path := filepath.Join(folder, name)
		writeDocument(test, path, document)
		capture := filepath.Join(folder, name+".png")
		if code, printed := runVisor(test, binary, "-capture", capture, path); code != 0 {
			test.Errorf("visor -capture %q ended with %d and printed:\n%s", name, code, printed)
		}
		if _, err := os.Stat(capture); err != nil {
			test.Errorf("no capture of %q: %v", name, err)
		}
	}
}

// A folder named as the scene is not a file: the usage code, with the loader's.
func TestAFolderAsTheSceneEndsWithTheUsageCodeAndNotAFile(test *testing.T) {
	binary := builtVisor(test)
	for _, arguments := range [][]string{{test.TempDir()}, {"-benchmark", "5", test.TempDir()}} {
		code, printed := runVisor(test, binary, arguments...)
		if code != usageFailed || !strings.Contains(printed, "loaders.not-a-file") {
			test.Errorf("visor %v ended with %d and printed:\n%s", arguments, code, printed)
		}
	}
}

// A -look-at that is not two numbers is refused with the usage code and viewer.invalid-point, as
// the guide says. "NaN,0" is read as a point, the view never settles, and the capture is a black picture.
func TestALookAtThatIsNotANumberIsRefused(test *testing.T) {
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	code, printed := runVisor(test, binary, "-sample", "island", "-walk", "-look-at", "NaN,0", "-capture", capture)
	if code != usageFailed || !strings.Contains(printed, "viewer.invalid-point") {
		test.Errorf("visor -look-at NaN,0 ended with %d and printed:\n%s", code, printed)
	}
}

// A capture ends soon whatever numbers the sun and the walker start at. With an infinite sun
// elevation, or a pitch that is not a number, the view never comes to rest, and
// window.Settle counted each frame asked for at once as one millisecond of its two
// seconds: 2,000 frames, 85 seconds under xvfb, before the picture was taken.
func TestACaptureWithNumbersThatNeverSettleEndsSoon(test *testing.T) {
	binary := builtVisor(test)
	capture := filepath.Join(test.TempDir(), "frame.png")
	for _, numbers := range [][]string{{"-sun-elevation", "Inf"}, {"-walk", "-pitch", "NaN"}} {
		arguments := append(append([]string{"-sample", "island"}, numbers...), "-capture", capture)
		if code, printed := runVisor(test, binary, arguments...); code == -1 {
			test.Errorf("visor %v was still drawing after %v:\n%s", numbers, longestRun, printed)
		}
	}
}

// TestMetalDrawsTheSceneLikeOpenGL captures the sample island through both backends, by day and by
// night, and compares them. They draw the same plan with translated shaders, so nearly every pixel
// matches or differs by rounding (1/255); a few may differ where two surfaces lie in the same plane
// and depth precision decides which shows (Metal's depth is 32-bit float, OpenGL's 24-bit). It opens
// hidden windows, so it needs macOS with a display; -short skips it.
func TestMetalDrawsTheSceneLikeOpenGL(test *testing.T) {
	if runtime.GOOS != "darwin" || testing.Short() {
		test.Skip("needs macOS and a display")
	}
	directory := test.TempDir()
	program := filepath.Join(directory, "visor")
	if output, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		test.Fatalf("building the visor: %v\n%s", err, output)
	}
	for _, sample := range []string{"island", "night"} {
		metal := capture(test, program, directory, "metal", sample)
		opengl := capture(test, program, directory, "opengl", sample)
		beyondRounding := countBeyondRounding(test, metal, opengl)
		if limit := len(metal.Pix) / 4 / 1000; beyondRounding > limit {
			test.Errorf("%s: %d pixels differ by more than rounding, more than 0.1 %%", sample, beyondRounding)
		}
	}
}

func capture(test *testing.T, program, directory, backend, sample string) *image.NRGBA {
	test.Helper()
	path := filepath.Join(directory, backend+"-"+sample+".png")
	command := exec.Command(program, "-backend", backend, "-sample", sample, "-time", "12.5", "-width", "640", "-height", "400", "-capture", path)
	if output, err := command.CombinedOutput(); err != nil {
		test.Fatalf("capturing through %s: %v\n%s", backend, err, output)
	}
	return decodedCapture(test, path)
}

// decodedCapture reads the PNG a capture wrote at path.
func decodedCapture(test *testing.T, path string) *image.NRGBA {
	test.Helper()
	file, err := os.Open(path)
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close()
	picture, err := png.Decode(file)
	if err != nil {
		test.Fatal(err)
	}
	converted := image.NewNRGBA(picture.Bounds())
	draw.Draw(converted, converted.Bounds(), picture, picture.Bounds().Min, draw.Src)
	return converted
}

// countBeyondRounding counts the pixels where a colour channel differs by more than 1/255.
func countBeyondRounding(test *testing.T, first, second *image.NRGBA) int {
	test.Helper()
	if first.Bounds() != second.Bounds() {
		test.Fatalf("sizes differ: %v and %v", first.Bounds(), second.Bounds())
	}
	count := 0
	for index := 0; index < len(first.Pix); index += 4 {
		for channel := range 3 {
			difference := int(first.Pix[index+channel]) - int(second.Pix[index+channel])
			if difference > 1 || difference < -1 {
				count++
				break
			}
		}
	}
	return count
}

// The night sample is the island after dark, not the island again: its sun is below the horizon.
func TestTheNightSampleIsTheIslandAfterDark(test *testing.T) {
	night, name, err := openScene("night", nil)
	if err != nil {
		test.Fatal(err)
	}
	if night.Environment.SunDirection[1] >= 0 || name != "island at night" {
		test.Errorf("the night sample %q has its sun at %v", name, night.Environment.SunDirection)
	}
}

// A second scene file is the one refused: the words name what was left over, not the scene opened.
func TestASecondSceneIsNamedAndTheFirstIsNot(test *testing.T) {
	_, _, err := openScene("", []string{"first.glb", "second.glb"})
	if !errors.Is(err, ExtraArguments) || !strings.Contains(err.Error(), "second.glb") || strings.Contains(err.Error(), "first.glb") {
		test.Errorf("two scenes give %v, want ExtraArguments naming only second.glb", err)
	}
}

// A capture into a place that cannot be written (a folder that does not exist, a file that may
// only be read) fails as a session with the frame-not-saved code, and leaves what was there as it
// was.
func TestACaptureThatCannotBeWrittenFailsWithItsCodeAndKeepsWhatWasThere(test *testing.T) {
	binary := builtVisor(test)
	folder := test.TempDir()
	readOnly := filepath.Join(folder, "read-only.png")
	if err := os.WriteFile(readOnly, []byte("kept"), 0o444); err != nil {
		test.Fatal(err)
	}
	for _, path := range []string{filepath.Join(folder, "missing", "frame.png"), readOnly} {
		code, printed := runVisor(test, binary, "-sample", "island", "-capture", path)
		if code != failed || !strings.Contains(printed, "opengl.frame-not-saved") {
			test.Errorf("a capture into %s ended with %d and printed:\n%s", path, code, printed)
		}
	}
	if kept, err := os.ReadFile(readOnly); err != nil || string(kept) != "kept" {
		test.Errorf("the read-only file now holds %q (%v)", kept, err)
	}
}

// A capture is exactly the size asked for, odd sizes and a single pixel too: rows whose bytes are
// not a multiple of 4 come back unshifted.
func TestACaptureIsTheSizeAskedForEvenWhenItIsOdd(test *testing.T) {
	binary := builtVisor(test)
	folder := test.TempDir()
	for _, size := range [][2]int{{1, 1}, {333, 77}, {3, 1000}} {
		width, height := strconv.Itoa(size[0]), strconv.Itoa(size[1])
		path := filepath.Join(folder, width+"x"+height+".png")
		if code, printed := runVisor(test, binary, "-sample", "island", "-width", width, "-height", height, "-capture", path); code != 0 {
			test.Fatalf("visor -width %s -height %s ended with %d and printed:\n%s", width, height, code, printed)
		}
		if bounds := decodedCapture(test, path).Bounds(); bounds.Dx() != size[0] || bounds.Dy() != size[1] {
			test.Errorf("a capture asked at %sx%s is %v", width, height, bounds)
		}
	}
}

// triangleBytes is a buffer of one triangle's three positions.
func triangleBytes() []byte {
	var data []byte
	for _, value := range []float32{-1, -1, 0, 1, -1, 0, 0, 1, 0} {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(value))
	}
	return data
}

// writeTriangle writes a .gltf text document of one triangle whose buffer is at uri.
func writeTriangle(test *testing.T, path, uri string) {
	test.Helper()
	document := map[string]any{"asset": map[string]any{"version": "2.0"}, "scene": 0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{-1, -1, 0}, "max": []float32{1, 1, 0}}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": 36}},
		"buffers":     []any{map[string]any{"uri": uri, "byteLength": 36}},
	}
	text, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(path, text, 0o644); err != nil {
		test.Fatal(err)
	}
}

// A .gltf's external buffer is found from the document's folder, not from where the visor runs:
// in a folder below it, with a space written as %20, or in the folder above. Each is drawn as the
// same triangle carried inside the document.
func TestABufferBesideTheDocumentIsFoundFromTheDocumentsFolder(test *testing.T) {
	binary := builtVisor(test)
	top := test.TempDir()
	folder := filepath.Join(top, "scene")
	if err := os.MkdirAll(filepath.Join(folder, "data"), 0o755); err != nil {
		test.Fatal(err)
	}
	for _, path := range []string{filepath.Join(folder, "data", "triangle.bin"), filepath.Join(folder, "my triangle.bin"), filepath.Join(top, "above.bin")} {
		if err := os.WriteFile(path, triangleBytes(), 0o644); err != nil {
			test.Fatal(err)
		}
	}
	uris := map[string]string{
		"inline":  "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(triangleBytes()),
		"below":   "data/triangle.bin",
		"encoded": "my%20triangle.bin",
		"above":   "../above.bin",
	}
	captures := map[string]*image.NRGBA{}
	for name, uri := range uris {
		scene, capture := filepath.Join(folder, name+".gltf"), filepath.Join(top, name+".png")
		writeTriangle(test, scene, uri)
		if code, printed := runVisor(test, binary, "-width", "160", "-height", "120", "-capture", capture, scene); code != 0 {
			test.Fatalf("visor %s (buffer %q) ended with %d and printed:\n%s", name, uri, code, printed)
		}
		captures[name] = decodedCapture(test, capture)
	}
	for name, picture := range captures {
		if differing := countBeyondRounding(test, captures["inline"], picture); differing != 0 {
			test.Errorf("the triangle with its buffer %s differs from the inline one in %d pixels", name, differing)
		}
	}
}

// A capture path that names the scene being shown would write the PNG over it: "visor -capture
// scene.gltf scene.gltf", a slip of the shell's history, would lose the scene. The capture is
// refused with a code before anything is written, and the scene stays as it was.
func TestACaptureThatNamesTheSceneLeavesTheSceneAsItWas(test *testing.T) {
	binary := builtVisor(test)
	scene := filepath.Join(test.TempDir(), "scene.gltf")
	writeTriangle(test, scene, "data:application/octet-stream;base64,"+base64.StdEncoding.EncodeToString(triangleBytes()))
	before, err := os.ReadFile(scene)
	if err != nil {
		test.Fatal(err)
	}
	code, printed := runVisor(test, binary, "-capture", scene, scene)
	after, err := os.ReadFile(scene)
	if err != nil {
		test.Fatal(err)
	}
	if code == 0 || !strings.Contains(printed, CaptureIsTheScene.Name()) || !bytes.Equal(before, after) {
		test.Errorf("visor -capture onto its own scene ended with %d, printed %q, and the scene now starts %q", code, printed, after[:min(len(after), 8)])
	}
}

// A link to the scene names the scene too: the PNG written through it would overwrite the scene.
// A capture path that is not there yet, the usual one, names no file.
func TestALinkToTheSceneIsTheSameFile(test *testing.T) {
	folder := test.TempDir()
	scene, link := filepath.Join(folder, "scene.gltf"), filepath.Join(folder, "link.gltf")
	if err := os.WriteFile(scene, []byte("{}"), 0o644); err != nil {
		test.Fatal(err)
	}
	if err := os.Symlink(scene, link); err != nil {
		test.Skip("this system makes no links:", err)
	}
	if !isSameFile(link, scene) || isSameFile(filepath.Join(folder, "frame.png"), scene) {
		test.Error("a link to the scene is not the scene, or a new capture is")
	}
}

// A CPU profile is written to a file of its own: not over the scene to open, itself or through a
// link, and not over the PNG -capture writes, which is not there yet, so its path is compared too.
func TestAProfileThatWouldOverwriteTheSceneOrTheCaptureIsRefused(test *testing.T) {
	folder := test.TempDir()
	scene, link := filepath.Join(folder, "scene.gltf"), filepath.Join(folder, "link.gltf")
	if err := os.WriteFile(scene, []byte("{}"), 0o600); err != nil {
		test.Fatal(err)
	}
	if err := os.Symlink(scene, link); err != nil {
		test.Fatal(err)
	}
	capture := filepath.Join(folder, "frame.png")
	for _, each := range []struct {
		profile string
		want    error
	}{
		{scene, ProfileIsTheScene},
		{link, ProfileIsTheScene},
		{capture, ProfileIsTheCapture},
		{filepath.Join(folder, ".", "frame.png"), ProfileIsTheCapture},
		{filepath.Join(folder, "cpu.out"), nil},
	} {
		err := profileClash(each.profile, []string{scene}, capture)
		if each.want == nil && err != nil || each.want != nil && !errors.Is(err, each.want) {
			test.Errorf("-cpu-profile %s: %v, want %v", each.profile, err, each.want)
		}
	}
}

// TestTheViewerGuideListsEveryFlag keeps the guide's table of options true: each flag the visor
// takes (the viewer's and its own, from visorFlags) has a row of its own there, and the table names no flag that does not exist.
func TestTheViewerGuideListsEveryFlag(test *testing.T) {
	guide, err := os.ReadFile("../../docs/4-guides/2-viewer.md")
	if err != nil {
		test.Fatal(err)
	}
	flags, _, _, _ := visorFlags()
	flags.VisitAll(func(each *flag.Flag) {
		if !strings.Contains(string(guide), "| `-"+each.Name+"`") && !strings.Contains(string(guide), "| `-"+each.Name+" ") {
			test.Errorf("the guide's table has no row for -%s", each.Name)
		}
	})
	for line := range strings.SplitSeq(string(guide), "\n") {
		if !strings.HasPrefix(line, "| `-") {
			continue
		}
		name := strings.FieldsFunc(strings.TrimPrefix(line, "| `-"), func(character rune) bool { return character == ' ' || character == '`' })[0]
		if flags.Lookup(name) == nil {
			test.Errorf("the guide's table lists -%s, which is no flag", name)
		}
	}
}

// visorCommand is a command line the docs give for the visor or a lesson's program, which read
// the viewer's flags: what follows "go run ./cmd/visor" or "go run .", up to a comment, the end of
// a backtick span or of the line. A bare "visor -capture" in a sentence names a flag, not a
// command to copy, and is left out.
var visorCommand = regexp.MustCompile("(?:go run \\./cmd/visor|go run \\.)((?: [^`#\n]*)?)")

// Every command line the docs give for the visor, or for a lesson's program, parses with the
// flags they take, values and all: a flag renamed or a value it now refuses (-zoom 0.35, -look-at
// 20,15) is a command a reader copies and sees fail. The guide's table is checked above; the
// command lines are spread through Get started, the tutorial and the guides.
func TestEveryVisorCommandTheDocsGiveParses(test *testing.T) {
	pages, err := filepath.Glob("../../docs/[234]-*/*.md")
	if err != nil {
		test.Fatal(err)
	}
	pages = append(pages, "../../docs/2-get-started.md", "../../README.md")
	commands := 0
	for _, page := range pages {
		content, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for _, command := range visorCommand.FindAllStringSubmatch(string(content), -1) {
			commands++
			flags, _, _, _ := visorFlags()
			if err := flags.Parse(strings.Fields(command[1])); err != nil && !errors.Is(err, flag.ErrHelp) {
				test.Errorf("%s gives %q, which the flags refuse: %v", page, strings.TrimSpace(command[0]), err)
			}
		}
	}
	if commands < leastVisorCommands {
		test.Fatalf("the docs give %d visor command lines, want at least %d: has the scan stopped finding them?", commands, leastVisorCommands)
	}
}

// leastVisorCommands is how many visor command lines the docs gave when the test was written,
// less a margin: far fewer means the scan broke, not that the docs changed.
const leastVisorCommands = 20
