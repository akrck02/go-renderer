//go:build unix && !nintendo3ds

package fontfiles

import (
	"os"
	"runtime/debug"
	"syscall"

	"github.com/akrck02/go-renderer/failure"
)

// MapFile gives a file's bytes without copying them into the program's memory: the system maps
// the file and reads its pages only when they are touched, shares them with every other program
// that maps the same font, and drops them again when memory is short. A font file holds every
// glyph, and a program draws few of them. release unmaps it; the bytes must not be used after.
// An empty file, or one that cannot be mapped, is read as usual.
func MapFile(path string) (data []byte, release func(), err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, failure.Wrap(fileNotRead, path, err)
	}
	defer file.Close() // a mapping outlives the file it was made from
	information, err := file.Stat()
	if err != nil {
		return nil, nil, failure.Wrap(fileNotRead, path, err)
	}
	size := information.Size()
	if size <= 0 || int64(int(size)) != size {
		return readWhole(path)
	}
	data, err = syscall.Mmap(int(file.Fd()), 0, int(size), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return readWhole(path)
	}
	// Unmapping can only fail for a range that was never mapped, which this one was.
	return data, func() { _ = syscall.Munmap(data) }, nil
}

// ReadMapped runs reading, which reads a mapped font file's bytes, and tells whether it could. A
// font file cut shorter on disk while it is mapped (cp empties a file before writing it again)
// leaves pages that are gone: touching one faults (SIGBUS), which would end the program. Here the
// fault is turned into a panic and recovered, so the glyph is not drawn, and the program goes on.
func ReadMapped(reading func()) (read bool) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		if _, isFault := recovered.(interface{ Addr() uintptr }); !isFault {
			panic(recovered) // not a fault on memory: a mistake, which must not be hidden
		}
		read = false
	}()
	reading()
	return true
}
