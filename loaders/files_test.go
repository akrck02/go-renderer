package loaders

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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
