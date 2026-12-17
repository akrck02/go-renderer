package gltf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"regexp"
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
const troubleshootingPage = "../docs/7-troubleshooting/2-messages-while-it-runs.md"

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

// reservedMessage finds what a reservation names, the start of its message, in the loader's code.
var reservedMessage = regexp.MustCompile(`memory\.reserve\([^\n]*?"([^"]+)"`)

// The page lists what each declares-too-much message may name, so a person finds theirs: every
// reservation the loader makes is named there, as written in its message.
func TestEveryAllowanceMessageIsNamedOnTheTroubleshootingPage(test *testing.T) {
	page, err := os.ReadFile(troubleshootingPage)
	if err != nil {
		test.Fatal(err)
	}
	sources, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	found := 0
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		code, err := os.ReadFile(source)
		if err != nil {
			test.Fatal(err)
		}
		for _, match := range reservedMessage.FindAllSubmatch(code, -1) {
			found++
			if message := string(match[1]); !strings.Contains(string(page), "`"+message) {
				test.Errorf("%s reserves %q, which the troubleshooting page does not name", source, message)
			}
		}
	}
	if found == 0 {
		test.Error("no reservation found in the loader's code: the pattern no longer matches it")
	}
}

// loaderCodes are the codes errors.go declares, by name; a test below keeps the list whole.
var loaderCodes = map[string]*failure.Code{
	"FileNotRead": FileNotRead, "NotAFile": NotAFile, "NodesTooDeep": NodesTooDeep, "FileTooLarge": FileTooLarge,
	"InvalidGLTF": InvalidGLTF, "UnsupportedAccessor": UnsupportedAccessor, "ImageNotDecoded": ImageNotDecoded,
	"DeclaresTooMuch": DeclaresTooMuch, "NamedFileRefused": NamedFileRefused, "ExtensionRequired": ExtensionRequired,
	"VertexNotFinite": VertexNotFinite,
}

// The loader makes every error through wrap, so wrap must give each code back as its own and
// as no other, even with a cause underneath and details long enough to be cut: a program checks
// the code with errors.Is, and a person searches for its name at the start of the message.
func TestWrapGivesEveryErrorTheCodeItIsMadeWith(test *testing.T) {
	cause := errors.New(strings.Repeat("underneath ", largestQuotedBytes))
	for name, code := range loaderCodes {
		err := wrap(code, strings.Repeat("detail ", largestQuotedBytes), cause)
		if failure.CodeOf(err) != code || !errors.Is(err, cause) || !strings.HasPrefix(err.Error(), code.Name()+": ") {
			test.Errorf("%s: %v (code %v), want its own code over the cause", name, err, failure.CodeOf(err))
		}
		for otherName, other := range loaderCodes {
			if other != code && errors.Is(err, other) {
				test.Errorf("%s is also %s", name, otherName)
			}
		}
	}
}

// The list above is the one errors.go declares: a code added there and not here would go
// unchecked by the test above.
func TestTheListOfCodesIsTheOneErrorsGoDeclares(test *testing.T) {
	source, err := os.ReadFile("errors.go")
	if err != nil {
		test.Fatal(err)
	}
	declared := regexp.MustCompile(`(?m)^\s*([A-Z][A-Za-z]*)\s*=\s*failure\.Define\(`).FindAllSubmatch(source, -1)
	if len(declared) != len(loaderCodes) {
		test.Errorf("errors.go declares %d codes, the list holds %d", len(declared), len(loaderCodes))
	}
	for _, match := range declared {
		if _, listed := loaderCodes[string(match[1])]; !listed {
			test.Errorf("errors.go declares %s, which the list leaves out", match[1])
		}
	}
}
