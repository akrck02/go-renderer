//go:build ignore

// cut writes the fonts a build with the smallfonts tag embeds: the Go fonts the overlay draws text
// with, cut to Latin-1 and the signs it draws on its own, and the Lucide icon font cut to
// lucide.SmallIcons. Cutting is done by fontTools' pyftsubset (pip install fonttools==4.67.0),
// which keeps a font's kerning for the characters it keeps; their hinting programs go, as
// golang.org/x/image never runs them. Run it from this folder after updating golang.org/x/image,
// lucide.ttf or SmallIcons, and the overlay's test of the cut fonts checks the result:
//
//	go run cut.go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/akrck02/go-renderer/opengl/overlay/lucide"
)

// textFonts are the Go fonts the overlay draws text with, by their file names in golang.org/x/image.
var textFonts = []string{"Go-Regular.ttf", "Go-Medium.ttf", "Go-Bold.ttf", "Go-Mono-Bold.ttf"}

// textCharacters are what the cut text fonts keep: printable ASCII and Latin-1, the arrows,
// dashes, ellipsis, euro and bullet of interfaces (the ellipsis ends a text cut short), and the
// replacement mark.
const textCharacters = "U+0020-007E,U+00A0-00FF,U+2190-2193,U+2013,U+2014,U+2026,U+20AC,U+2022,U+FFFD"

func main() {
	if err := cut(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func cut() error {
	module, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/image").Output()
	if err != nil {
		return fmt.Errorf("finding golang.org/x/image: %w", err)
	}
	fonts := filepath.Join(strings.TrimSpace(string(module)), "font", "gofont", "ttfs")
	for _, name := range textFonts {
		if err := subset(filepath.Join(fonts, name), name, textCharacters); err != nil {
			return err
		}
	}
	var icons []string
	for _, name := range lucide.SmallIcons {
		character, found := lucide.Codepoint(name)
		if !found {
			return fmt.Errorf("no Lucide icon named %q", name)
		}
		icons = append(icons, fmt.Sprintf("U+%04X", character))
	}
	return subset(filepath.Join("..", "lucide", "lucide.ttf"), filepath.Join("..", "lucide", "lucide-small.ttf"), strings.Join(icons, ","))
}

// subset writes the characters of a font into another file.
func subset(from, to, characters string) error {
	command := exec.Command("pyftsubset", from, "--unicodes="+characters, "--output-file="+to, "--layout-features=kern", "--no-hinting")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("cutting %s: %w", from, err)
	}
	return nil
}
