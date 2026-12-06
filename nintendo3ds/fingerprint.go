//go:build nintendo3ds

package nintendo3ds

import (
	"math"

	"github.com/akrck02/go-renderer/draw2d"
)

// quickFingerprint sums up what a list draws in one number, as draw2d.List.Fingerprint does but
// mixing the values straight in, without writing them out as bytes first: it runs every frame
// on the console, to tell whether the list drew the same as the frame before.
func quickFingerprint(list *draw2d.List) uint64 {
	hash := uint64(14695981039346656037)
	for index := range list.Commands {
		command := &list.Commands[index]
		hash = mixed(hash, uint32(command.Kind)|uint32(command.Layer)<<8|uint32(command.Weight)<<16|uint32(boolToInt(command.HasClip))<<24)
		for _, value := range [...]float32{
			command.Area.X, command.Area.Y, command.Area.Width, command.Area.Height,
			command.Clip.X, command.Clip.Y, command.Clip.Width, command.Clip.Height,
			command.Radius, command.BorderWidth, command.Blur, command.Size, command.Baseline,
			command.Fill[0], command.Fill[1], command.Fill[2], command.Fill[3],
			command.Border[0], command.Border[1], command.Border[2], command.Border[3],
		} {
			hash = mixed(hash, math.Float32bits(value))
		}
		for position := 0; position < len(command.Text); position++ {
			hash = mixed(hash, uint32(command.Text[position]))
		}
		hash = mixed(hash, 0xff) // so "ab"+"c" and "a"+"bc" differ
		if command.Picture != nil {
			hash = mixed(hash, uint32(command.Picture.ID()))
			hash = mixed(hash, uint32(command.Picture.Version()))
		}
	}
	return hash
}

// mixed is a hash with a value mixed in, FNV-1a style a word at a time.
func mixed(hash uint64, value uint32) uint64 {
	return (hash ^ uint64(value)) * 1099511628211
}
