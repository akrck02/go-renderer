package fontfiles

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAMappedFileReadsAsItsContents(test *testing.T) {
	path := filepath.Join(test.TempDir(), "Font.ttf")
	if err := os.WriteFile(path, []byte("every glyph"), 0o644); err != nil {
		test.Fatal(err)
	}
	data, release, err := MapFile(path)
	if err != nil {
		test.Fatal(err)
	}
	defer release()
	if string(data) != "every glyph" {
		test.Errorf("mapped %q", data)
	}
}

func TestAnEmptyFileIsReadRatherThanMapped(test *testing.T) {
	path := filepath.Join(test.TempDir(), "Empty.ttf")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		test.Fatal(err)
	}
	data, release, err := MapFile(path)
	if err != nil || len(data) != 0 {
		test.Errorf("an empty file gave %q, %v", data, err)
	}
	release()
}

func TestAMappedFontCostsTheProgramsMemoryNothing(test *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "js" {
		test.Skip("this system reads fonts whole")
	}
	path := filepath.Join(test.TempDir(), "Large.ttf")
	const size = 8 << 20
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	data, release, err := MapFile(path)
	if err != nil {
		test.Fatal(err)
	}
	defer release()
	runtime.ReadMemStats(&after)
	if grown := after.TotalAlloc - before.TotalAlloc; grown > size/2 {
		test.Errorf("mapping %d bytes allocated %d in the program's memory", len(data), grown)
	}
}

// A font file a program keeps mapped can be cut shorter on disk by any other program; what is
// read of it after must come back as an error, not end the program (q161).
func TestAMappedFileCutShorterReadsAsAnErrorRatherThanACrash(test *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "js" {
		test.Skip("this system reads fonts whole")
	}
	path := filepath.Join(test.TempDir(), "Font.ttf")
	const size = 1 << 16
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		test.Fatal(err)
	}
	data, release, err := MapFile(path)
	if err != nil {
		test.Fatal(err)
	}
	defer release()
	if err := os.Truncate(path, 0); err != nil {
		test.Fatal(err)
	}
	if _, err := mappedReader(data).ReadAt(make([]byte, 16), size/2); !errors.Is(err, fileChanged) {
		test.Errorf("reading a page cut off gave %v, not fileChanged", err)
	}
}
