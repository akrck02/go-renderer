//go:build unix && !nintendo3ds

package overlay

import "runtime/debug"

// readMapped runs reading, which reads a mapped font file's bytes, and tells whether it could. A
// font file cut shorter on disk while it is mapped (cp empties a file before writing it again)
// leaves pages that are gone: touching one faults (SIGBUS), which would end the program. Here the
// fault is turned into a panic and recovered, so the glyph is not drawn, and the program goes on.
func readMapped(reading func()) (read bool) {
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
