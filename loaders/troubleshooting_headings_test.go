package loaders

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// Hunter q, round 79: the troubleshooting page's headings for the loader's codes, after f7467b0.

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
