//go:build js && wasm

// Command web-emoji draws a few labels with emoji in a web browser, through WebGL2, to see that a
// page draws them in colour as Android and the desktop do. Build and serve it with:
//
//	GOOS=js GOARCH=wasm go build -tags smallfonts -o cmd/web-emoji/emoji.wasm ./cmd/web-emoji
//	cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" cmd/web-emoji/
//	python3 -m http.server -d cmd/web-emoji 8080
//
// Its text is Latin and the browser draws its emoji, so the smallfonts tag loses nothing: the page
// is drawn pixel for pixel as without it, from 5.9 MB instead of 7.3 (1.6 MB compressed, not 2.3).
package main

import (
	"log"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/platform/browser"
	"github.com/akrck02/go-renderer/window"
)

// Where the labels go and how big they are, in layout pixels.
const (
	margin     = 24
	lineHeight = 56
	textSize   = 28
	smallSize  = 16
	firstLine  = 48
)

var (
	background = draw2d.MustHex("#f4f2ef")
	ink        = draw2d.MustHex("#1c1f24")
)

// lines are drawn one under another: emoji by default, one asked for with U+FE0F, and a small size.
var lines = []struct {
	text string
	size float32
}{
	{"North light 🌊 😀 🚀", textSize},
	{"A heart asked as emoji: ❤️", textSize},
	{"Small and inline: 👍 done ✅", smallSize},
}

func main() {
	defer showPanicOnPage()
	if err := run(); err != nil {
		browser.ShowWhyItStopped(err)
		log.Fatal(err)
	}
}

// showPanicOnPage tells the page's visitor about a panic too, then lets it go on to the console
// with its stack.
func showPanicOnPage() {
	if value := recover(); value != nil {
		browser.ShowWhyItStopped(value)
		panic(value)
	}
}

func run() error {
	canvas, err := browser.OpenCanvas("view")
	if err != nil {
		return err
	}
	// a program that ends takes its listeners off the page: an event after it ended (the context
	// lost) would call into it and fill the console with "Go program has already exited"
	defer canvas.Detach()
	functions, err := canvas.WebGL(true)
	if err != nil {
		return err
	}
	renderer, err := gles.NewFlatRenderer(functions, overlay.Fonts{})
	if err != nil {
		return err
	}
	functions.OnRestored(func() { // the browser gave back a context it took: its objects are gone
		remade, err := gles.NewFlatRenderer(functions, overlay.Fonts{})
		if err != nil {
			log.Print(err)
			return
		}
		renderer = remade
	})
	app := &window.Application{Input: input.NewState(), Options: window.Options{DrawOnDemand: true}}
	app.Update = func(*window.Application, float64) error { return nil }
	var list draw2d.List
	draw := func() error {
		state := app.Input
		scale := float32(state.FramebufferWidth) / float32(max(state.WindowWidth, 1))
		list.Reset()
		for index, line := range lines {
			baseline := float32(firstLine + index*lineHeight)
			list.Text(line.text, margin, baseline, line.size, draw2d.Regular, ink)
		}
		renderer.Draw(&list, background, state.FramebufferWidth, state.FramebufferHeight, scale)
		return nil
	}
	return browser.Run(canvas, app, draw)
}
