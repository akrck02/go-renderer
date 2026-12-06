package loaders

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Hunter q, round 88: files that never end.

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
	test.Skip("hunter: readGLTFFile and uriContent read with os.ReadFile and no limit, so /dev/zero as the scene, or as a .gltf's buffer, reads until the process dies of out of memory (visor: fatal error, exit 2, no code) (severity 3, pre-existing)")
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
