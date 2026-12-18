package viewer_test

import (
	"flag"
	"fmt"

	"github.com/akrck02/go-renderer/viewer"
)

// A program that shows scenes can offer the viewer's own command-line options (-walk, -look-at,
// -no-shadows...) by registering them on its flag set: it parses its arguments as usual, and the
// options come out filled in, in their three groups.
func ExampleOptions_RegisterFlags() {
	options := viewer.DefaultOptions()
	flags := flag.NewFlagSet("explorer", flag.ContinueOnError)
	options.RegisterFlags(flags)
	if err := flags.Parse([]string{"-walk", "-look-at", "20,32", "-no-shadows"}); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("walking:", options.Start.Walking, "at", *options.Start.LookAt)
	fmt.Println("shadows:", !options.Rendering.NoShadows)
	// Output:
	// walking: true at [20 32]
	// shadows: false
}
