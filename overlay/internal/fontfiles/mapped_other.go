//go:build !unix || nintendo3ds

package fontfiles

// MapFile reads a whole file: mapping is left to the systems that share it as Unix does. The 3DS
// counts as Unix to TinyGo, but has no mmap.
func MapFile(path string) (data []byte, release func(), err error) {
	return readWhole(path)
}

// ReadMapped runs reading: where files are read whole (see MapFile), nothing is mapped and no
// read can fault.
func ReadMapped(reading func()) (read bool) {
	reading()
	return true
}
