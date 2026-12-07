package loaders

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

func TestAMissingFileIsFileNotRead(test *testing.T) {
	_, err := LoadScene(filepath.Join(test.TempDir(), "missing.glb"))
	if !errors.Is(err, FileNotRead) || !errors.Is(err, os.ErrNotExist) {
		test.Fatalf("%v, not %s over the missing file", err, FileNotRead.Name())
	}
}

func TestBrokenFilesAreInvalidGLTF(test *testing.T) {
	cutShort := make([]byte, 20)
	binary.LittleEndian.PutUint32(cutShort, glbMagic)
	binary.LittleEndian.PutUint32(cutShort[12:], 100) // a chunk longer than the file
	broken := map[string][]byte{
		"not a .glb":      []byte("hello"),
		"a chunk cut off": cutShort,
	}
	for name, content := range broken {
		if _, err := ReadScene(bytes.NewReader(content)); !errors.Is(err, InvalidGLTF) {
			test.Errorf("%s: %v, not %s", name, err, InvalidGLTF.Name())
		}
	}
	path := filepath.Join(test.TempDir(), "broken.gltf")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		test.Fatal(err)
	}
	if _, err := LoadScene(path); !errors.Is(err, InvalidGLTF) {
		test.Errorf("bad JSON: %v, not %s", err, InvalidGLTF.Name())
	}
}

func TestAnAccessorOfAnUnknownTypeIsUnsupportedAccessor(test *testing.T) {
	file := &gltfFile{}
	file.content.document.Accessors = append(file.content.document.Accessors, gltfAccessorDefinition{Type: "MAT9", ComponentType: 5126, Count: 1})
	if _, _, err := file.content.readAccessor(0); !errors.Is(err, UnsupportedAccessor) {
		test.Fatalf("%v, not %s", err, UnsupportedAccessor.Name())
	}
	if _, _, err := file.content.readAccessor(1); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("an accessor that does not exist: %v, not %s", err, InvalidGLTF.Name())
	}
}

func TestASkyImageThatIsNotAPictureIsImageNotDecoded(test *testing.T) {
	directory := test.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "sky.png"), []byte("not a picture"), 0o600); err != nil {
		test.Fatal(err)
	}
	file := &gltfFile{content: gltfContent{directory: directory}}
	if _, err := file.content.readImage("sky.png"); !errors.Is(err, ImageNotDecoded) {
		test.Fatalf("%v, not %s", err, ImageNotDecoded.Name())
	}
	if _, err := file.content.readImage("missing.png"); failure.CodeOf(err) != FileNotRead {
		test.Fatalf("a missing image: %v, not %s", err, FileNotRead.Name())
	}
}

// A file requiring an extension the loader does not read is refused with its own code, which
// names the extension, so a program can tell it apart from a broken file.
func TestAFileRequiringAnUnreadExtensionIsExtensionRequired(test *testing.T) {
	document, data := maskedTriangle()
	document["extensionsRequired"] = []string{"KHR_mesh_quantization", "KHR_draco_mesh_compression"}
	if _, err := LoadScene(writeGLB(test, document, data)); !errors.Is(err, ExtensionRequired) {
		test.Errorf("%v, not %s", err, ExtensionRequired.Name())
	}
}

// troubleshootingPage is the page a person searches for the message they were shown.
const troubleshootingPage = "../docs/7-troubleshooting.md"

// The page heads each entry with the message as a person sees it, so the message a file gives is
// a heading of the page, word for word: a small file declaring millions of instances, and a file
// requiring Draco compression.
func TestTheLoadersMessagesAreHeadingsOfTheTroubleshootingPage(test *testing.T) {
	page, err := os.ReadFile(troubleshootingPage)
	if err != nil {
		test.Fatal(err)
	}
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	instanced := triangleDocument(positions)
	instancedNodes(instanced, 8, 1<<22)
	draco := triangleDocument(positions)
	draco["extensionsUsed"] = []string{"KHR_draco_mesh_compression"}
	draco["extensionsRequired"] = []string{"KHR_draco_mesh_compression"}
	for name, document := range map[string]map[string]any{"millions of instances": instanced, "Draco": draco} {
		content, err := os.ReadFile(writeGLB(test, document, positions))
		if err != nil {
			test.Fatal(err)
		}
		_, err = ReadScene(bytes.NewReader(content))
		if err == nil {
			test.Fatalf("%s: the file was read", name)
		}
		if heading := "### `" + err.Error() + "`"; !strings.Contains(string(page), heading+"\n") {
			test.Errorf("%s: the page has no heading %q", name, heading)
		}
	}
}
