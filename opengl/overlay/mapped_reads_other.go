//go:build !unix || nintendo3ds

package overlay

// readMapped runs reading: where files are read whole (see mapFile), nothing is mapped and no
// read can fault.
func readMapped(reading func()) (read bool) {
	reading()
	return true
}
