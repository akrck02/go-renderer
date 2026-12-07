package loaders

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A path that names a folder is no file to read: it is refused as NotAFile, before it is opened.
func TestAFolderAsTheSceneIsNotAFile(test *testing.T) {
	if _, err := LoadScene(test.TempDir()); !errors.Is(err, NotAFile) {
		test.Fatalf("a folder as the scene: %v, not %s", err, NotAFile.Name())
	}
}

// sizedFile is what a stat says of a regular file of a size, which the test need not write.
type sizedFile struct{ size int64 }

func (file sizedFile) Name() string       { return "large.glb" }
func (file sizedFile) Size() int64        { return file.size }
func (file sizedFile) Mode() fs.FileMode  { return 0o644 }
func (file sizedFile) ModTime() time.Time { return time.Time{} }
func (file sizedFile) IsDir() bool        { return false }
func (file sizedFile) Sys() any           { return nil }

// A file larger than a 32-bit program holds is refused as FileTooLarge before it is read; one
// byte less is read.
func TestAFileLargerThanTheLoaderReadsIsFileTooLarge(test *testing.T) {
	if err := checkRegularFile(sizedFile{largestFileBytes + 1}, nil, "large.glb"); !errors.Is(err, FileTooLarge) {
		test.Errorf("a file of %d bytes: %v, not %s", int64(largestFileBytes)+1, err, FileTooLarge.Name())
	}
	if err := checkRegularFile(sizedFile{largestFileBytes}, nil, "large.glb"); err != nil {
		test.Errorf("a file of %d bytes is refused: %v", largestFileBytes, err)
	}
}

// A regular file is read whole, as before.
func TestARegularFileIsReadWhole(test *testing.T) {
	path := filepath.Join(test.TempDir(), "buffer.bin")
	if err := os.WriteFile(path, []byte{1, 2, 3}, 0o600); err != nil {
		test.Fatal(err)
	}
	if content, err := readWholeFile(path, "a buffer"); err != nil || len(content) != 3 {
		test.Fatalf("read %v, %v; want its 3 bytes", content, err)
	}
}

// breaksHalfway gives the first half of a scene's bytes, then fails, as a download cut off does.
type breaksHalfway struct {
	content []byte
	read    int
}

// cutOff is the error breaksHalfway fails with.
var cutOff = errors.New("the connection was cut")

func (reader *breaksHalfway) Read(into []byte) (int, error) {
	half := len(reader.content) / 2
	if reader.read >= half {
		return 0, cutOff
	}
	count := copy(into, reader.content[reader.read:half])
	reader.read += count
	return count, nil
}

// A reader that breaks halfway is a file not read, with its cause kept for the program to see,
// not half a scene taken for a broken one (InvalidGLTF).
func TestAReaderThatBreaksHalfwayIsFileNotReadWithItsCause(test *testing.T) {
	document, data := sharedMeshTwice()
	path := writeGLB(test, document, data)
	content := readFileForTest(test, path)
	_, err := ReadScene(&breaksHalfway{content: content})
	if !errors.Is(err, FileNotRead) || !errors.Is(err, cutOff) {
		test.Errorf("a reader that broke halfway gave %v, want %s with its cause", err, FileNotRead.Name())
	}
}

// saysNegativeLength is a reader whose Len says less than nothing: a type with a Len of its own
// meaning, or a broken one.
type saysNegativeLength struct{ io.Reader }

func (saysNegativeLength) Len() int { return -1 }

// A Len that is no length is refused with a code, as a Len past the largest file is, not with a
// panic from making a list of that length.
func TestAReaderWhoseLenIsNegativeIsRefusedWithACode(test *testing.T) {
	var err error
	panicked := func() (message string) {
		defer func() {
			if recovered := recover(); recovered != nil {
				message = fmt.Sprint(recovered)
			}
		}()
		_, err = ReadScene(saysNegativeLength{bytes.NewReader(nil)})
		return ""
	}()
	if panicked != "" || err == nil {
		test.Errorf("a negative Len gave %v and panicked with %q", err, panicked)
	}
}

// readFileForTest reads a file a test wrote.
func readFileForTest(test *testing.T, path string) []byte {
	test.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	return content
}

// gridGLB is a .glb of one mesh, a grid of side × side vertices in two triangles a square:
// a scene large enough that how it is read shows in what it takes.
func gridGLB(test *testing.T, side int) []byte {
	test.Helper()
	var data bytes.Buffer
	for row := range side {
		for column := range side {
			binary.Write(&data, binary.LittleEndian, [3]float32{float32(column), 0, float32(row)})
		}
	}
	positionBytes := data.Len()
	for row := range side - 1 {
		for column := range side - 1 {
			corner := uint32(row*side + column)
			binary.Write(&data, binary.LittleEndian, [6]uint32{corner, corner + 1, corner + uint32(side) + 1,
				corner, corner + uint32(side) + 1, corner + uint32(side)})
		}
	}
	document := map[string]any{
		"asset": map[string]any{"version": "2.0"}, "scene": 0, "scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":   []any{map[string]any{"mesh": 0}},
		"meshes":  []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "indices": 1}}}},
		"buffers": []any{map[string]any{"byteLength": data.Len()}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteLength": positionBytes},
			map[string]any{"buffer": 0, "byteOffset": positionBytes, "byteLength": data.Len() - positionBytes},
		},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": side * side, "type": "VEC3",
				"min": []float32{0, 0, 0}, "max": []float32{float32(side - 1), 0, float32(side - 1)}},
			map[string]any{"bufferView": 1, "componentType": 5125, "count": 6 * (side - 1) * (side - 1), "type": "SCALAR"},
		},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(jsonData, data.Bytes())
}

// bytesAllocatedBy is how many bytes work allocates in all, collected or not.
func bytesAllocatedBy(work func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	work()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// A scene a program embeds is read from its bytes (ReadScene) with no more memory than the same
// scene from a file: at its length, in one piece. Read in a list that doubled as it went, a
// 15 MB scene took 20 MB more, which a web page's memory keeps once it has grown.
func TestASceneReadFromItsBytesTakesNoMoreThanFromAFile(test *testing.T) {
	content := gridGLB(test, 256)
	path := filepath.Join(test.TempDir(), "grid.glb")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		test.Fatal(err)
	}
	var failed error
	fromFile := bytesAllocatedBy(func() { _, failed = LoadScene(path) })
	if failed != nil {
		test.Fatal(failed)
	}
	fromBytes := bytesAllocatedBy(func() { _, failed = ReadScene(bytes.NewReader(content)) })
	if failed != nil {
		test.Fatal(failed)
	}
	if slack := uint64(len(content) / 4); fromBytes > fromFile+slack {
		test.Errorf("reading %d bytes took %d bytes from a reader and %d from a file", len(content), fromBytes, fromFile)
	}
}

// claimsToBeLong is a reader that says it holds more than it does.
type claimsToBeLong struct{ length int }

func (reader claimsToBeLong) Len() int { return reader.length }
func (reader claimsToBeLong) Read([]byte) (int, error) {
	return 0, errors.New("read although too long")
}

// A reader that says it holds more than the loader reads is refused before anything is read or
// allocated for it.
func TestAReaderLongerThanTheLargestFileIsRefusedUnread(test *testing.T) {
	if strconv.IntSize == 32 {
		test.Skip("a 32-bit int cannot say a length past the largest file")
	}
	extra := 1 // a variable, so the sum is not a constant that a 32-bit build refuses
	_, err := ReadScene(claimsToBeLong{length: largestFileBytes + extra})
	if !errors.Is(err, FileTooLarge) {
		test.Errorf("a reader of %d bytes: %v, not %s", largestFileBytes+extra, err, FileTooLarge.Name())
	}
}

// saysItIsLong is a reader whose Len claims far more than it holds.
type saysItIsLong struct {
	*bytes.Reader
	claimed int
}

func (reader saysItIsLong) Len() int { return reader.claimed }

// A Len is only a first guess: a reader that claims a gigabyte and holds a scene of a few hundred
// bytes sets aside no more than trustedLengthBytes for it, and the scene loads.
func TestAReaderThatClaimsMoreThanItHoldsCostsNoMoreThanTheTrustedLength(test *testing.T) {
	document, data := sharedMeshTwice()
	content := readFileForTest(test, writeGLB(test, document, data))
	var err error
	allocated := bytesAllocatedBy(func() {
		_, err = ReadScene(saysItIsLong{Reader: bytes.NewReader(content), claimed: 1 << 30})
	})
	if err != nil {
		test.Fatal(err)
	}
	if allocated > 2*trustedLengthBytes {
		test.Errorf("a reader claiming a gigabyte made the loader allocate %d bytes", allocated)
	}
}

// endlessFileChild names, in the environment of this test binary run again, the file a child
// process opens with LoadScene; its answer goes to its standard output.
const endlessFileChild = "GO_RENDERER_ENDLESS_FILE_CHILD"

// childMemoryKilobytes is the address space the child may use: far more than a scene needs, far
// less than the machine, so a loader that reads for ever fails in the child, not the machine.
const childMemoryKilobytes = 2_000_000

// childLongest is how long the child may take to answer.
const childLongest = 20 * time.Second

// TestEndlessFileChild is the child's side: it opens the file and says how that ended.
func TestEndlessFileChild(test *testing.T) {
	path := os.Getenv(endlessFileChild)
	if path == "" {
		test.Skip("run only as the child of TestAFileThatNeverEndsIsRefusedWithoutEatingMemory")
	}
	_, err := LoadScene(path)
	fmt.Printf("loaded: %v\n", err)
}

// loadInChild opens a path with LoadScene in a child process with little memory and a deadline,
// and gives what it printed and how it ended.
func loadInChild(test *testing.T, path string) (string, error) {
	test.Helper()
	deadline, cancel := context.WithTimeout(context.Background(), childLongest)
	defer cancel()
	command := exec.CommandContext(deadline, "sh", "-c", fmt.Sprintf("ulimit -v %d; exec \"$0\" -test.run '^TestEndlessFileChild$'", childMemoryKilobytes), os.Args[0])
	command.Env = append(os.Environ(), endlessFileChild+"="+path)
	printed, err := command.CombinedOutput()
	if deadline.Err() != nil {
		return string(printed), errors.New("still reading after " + childLongest.String())
	}
	return string(printed), err
}

// A scene path that names an endless file (/dev/zero, a device or a pipe), or a .gltf whose buffer
// names one, is refused with a code. os.ReadFile reads it until memory runs out: the visor given
// /dev/zero dies with "fatal error: out of memory", or takes the machine's memory first.
func TestAFileThatNeverEndsIsRefusedWithoutEatingMemory(test *testing.T) {
	if _, err := os.Stat("/dev/zero"); err != nil {
		test.Skip("no /dev/zero here")
	}
	folder := test.TempDir()
	document := filepath.Join(folder, "endless-buffer.gltf")
	upToRoot := strings.Repeat("../", 64)
	content := `{"asset":{"version":"2.0"},"buffers":[{"uri":"` + upToRoot + `dev/zero","byteLength":4}]}`
	if err := os.WriteFile(document, []byte(content), 0o644); err != nil {
		test.Fatal(err)
	}
	for name, path := range map[string]string{"the scene": "/dev/zero", "a buffer": document} {
		printed, err := loadInChild(test, path)
		if err != nil || !strings.Contains(printed, "loaded: loaders.") {
			test.Errorf("/dev/zero as %s: the child ended with %v and printed:\n%.600s", name, err, printed)
		}
	}
}
