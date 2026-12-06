//go:build !unix || nintendo3ds

package overlay

// mapFile reads a whole file: mapping is left to the systems that share it as Unix does. The 3DS
// counts as Unix to TinyGo, but has no mmap.
func mapFile(path string) (data []byte, release func(), err error) {
	return readWhole(path)
}

// readMapped runs reading: where files are read whole (see mapFile), nothing is mapped and no
// read can fault.
func readMapped(reading func()) (read bool) {
	reading()
	return true
}
