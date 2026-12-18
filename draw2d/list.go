package draw2d

import (
	"hash/maphash"
	"math"
)

// Kind says what a command draws.
type Kind int

const (
	RectangleKind   Kind = iota // a rounded rectangle with a fill and a border
	ShadowKind                  // a soft shadow under a rounded rectangle
	TextKind                    // one line of text
	IconKind                    // one icon
	ImageKind                   // a picture covering a rounded rectangle
	BackdropKind                // what is behind a rounded rectangle, blurred: frosted glass
	PointLightKind              // a disc of light: Area the square round its outer radius, Radius its inner one, Fill its colour (alpha: intensity)
	SpriteLightKind             // a picture shining as a light over Area, tinted by Fill (alpha: intensity)
	LightingKind                // lights what was drawn before it with the lights before it, over an ambient colour (Fill)
)

// Command is one shape of the list. Only the fields of its kind are used; keeping every kind in
// one flat struct lets a list be reused frame after frame without allocating.
type Command struct {
	Kind    Kind
	Area    Rectangle // the rectangle, the shadow's caster, the icon's square
	Layer   int       // higher layers cover lower ones; within a layer, later commands cover earlier ones
	Clip    Rectangle // nothing is drawn outside it, when HasClip
	HasClip bool

	Radius      float32 // rectangle and shadow: corner radius
	Fill        Color   // rectangle: inside; shadow, text, icon: their colour
	Border      Color   // rectangle: the outline
	BorderWidth float32 // rectangle: outline thickness, inside the area
	Blur        float32 // shadow: how far it fades out; Area is the caster grown by it and moved down. Backdrop: how far what is behind spreads (a standard deviation, as CSS's blur())

	Text     string  // text: the line; icon: the icon's name (one field for both keeps a Command small)
	Size     float32 // text and icon: size in layout pixels (the font's em square)
	Weight   Weight  // text
	Baseline float32 // text: y of the baseline; the line starts at Area.X

	Picture *Image // image: what it shows; Fill tints it (white shows it as it is)
}

// List collects the commands of a frame. The zero value is an empty list ready to use.
type List struct {
	Commands []Command
	clips    []Rectangle
	layer    int
}

// Reset empties the list, keeping its memory for the next frame.
func (list *List) Reset() {
	list.Commands = list.Commands[:0]
	list.clips = list.clips[:0]
	list.layer = 0
}

// IsEmpty tells whether the list has nothing to draw.
func (list *List) IsEmpty() bool { return list == nil || len(list.Commands) == 0 }

// SetLayer makes the following commands go on a layer: for example 0 for panels, 1 for menus
// that open over them and 2 for tooltips.
func (list *List) SetLayer(layer int) { list.layer = layer }

// PushClip limits the following commands to a rectangle, inside the current clip if there is one.
func (list *List) PushClip(area Rectangle) {
	if clip, clipped := list.currentClip(); clipped {
		area = area.Intersect(clip)
	}
	list.clips = append(list.clips, area)
}

// PopClip returns to the clip before the last PushClip.
func (list *List) PopClip() {
	if len(list.clips) > 0 {
		list.clips = list.clips[:len(list.clips)-1]
	}
}

func (list *List) currentClip() (Rectangle, bool) {
	if len(list.clips) == 0 {
		return Rectangle{}, false
	}
	return list.clips[len(list.clips)-1], true
}

func (list *List) add(command Command) {
	command.Layer = list.layer
	command.Clip, command.HasClip = list.currentClip()
	if command.HasClip && isClippedAway(command) {
		return
	}
	list.Commands = append(list.Commands, command)
}

// isClippedAway tells whether nothing of a command can show inside its clip. A text's width is not
// known here, so a text goes only when the clip is empty (clips that do not meet), or its line
// misses the clip from above or below, or starts past its right edge: the rows of a scrolled list
// out of sight, which would otherwise be laid out glyph by glyph only to be thrown away. Its left
// edge cannot tell, as a line that starts before it may reach in.
func isClippedAway(command Command) bool {
	clip := command.Clip
	if command.Kind != TextKind {
		return clip.Intersect(command.Area).IsEmpty()
	}
	top, bottom := command.Baseline-command.Size, command.Baseline+command.Size/3
	return clip.IsEmpty() || bottom <= clip.Y || top >= clip.Bottom() || command.Area.X >= clip.Right()
}

// Fingerprint sums up everything the list draws in one number: two lists with the same
// fingerprint draw the same picture (barring a hash collision). A window that draws on demand
// compares it with the last frame's to skip drawing a frame that would look the same. The seed
// starts the sum somewhere else in each run of the program; PlainFingerprint starts it nowhere.
func (list *List) Fingerprint(seed maphash.Seed) uint64 {
	return list.fingerprintFrom(fingerprintStart ^ maphash.String(seed, ""))
}

// PlainFingerprint is Fingerprint without a seed: the same list gives the same number in every
// run. It allocates nothing, so a console can afford it every frame.
func (list *List) PlainFingerprint() uint64 {
	return list.fingerprintFrom(fingerprintStart)
}

// The fingerprint is FNV-1a (www.isthe.com/chongo/tech/comp/fnv, public domain), mixing in a
// 32-bit word at a time instead of a byte: fingerprintStart is its 64-bit offset basis and
// fingerprintPrime its 64-bit prime. Each command's own words come before its text, so they also
// mark where one text ends and the next begins: "ab"+"c" and "a"+"bc" differ.
const (
	fingerprintStart uint64 = 14695981039346656037
	fingerprintPrime uint64 = 1099511628211
)

// fingerprintFrom mixes every command of the list into a sum that starts at start.
func (list *List) fingerprintFrom(start uint64) uint64 {
	hash := start
	for index := range list.Commands {
		hash = mixedCommand(hash, &list.Commands[index])
	}
	return hash
}

// mixedCommand is a fingerprint with everything one command draws mixed in.
func mixedCommand(hash uint64, command *Command) uint64 {
	// the whole numbers whole: as a float32, a layer above 2^24 would round onto its neighbour
	for _, whole := range [...]uint64{uint64(command.Kind), uint64(command.Layer), uint64(command.Weight), bit(command.HasClip)} {
		hash = mixedWide(hash, whole)
	}
	for _, value := range [...]float32{
		command.Area.X, command.Area.Y, command.Area.Width, command.Area.Height,
		command.Clip.X, command.Clip.Y, command.Clip.Width, command.Clip.Height,
		command.Radius, command.BorderWidth, command.Blur, command.Size, command.Baseline,
		command.Fill[0], command.Fill[1], command.Fill[2], command.Fill[3],
		command.Border[0], command.Border[1], command.Border[2], command.Border[3],
	} {
		hash = mixed(hash, math.Float32bits(value))
	}
	for position := range len(command.Text) {
		hash = mixed(hash, uint32(command.Text[position]))
	}
	if command.Picture == nil {
		return hash
	}
	// the picture, its version (a video's next frame is a new picture to draw) and how it is scaled
	hash = mixedWide(hash, command.Picture.Number())
	hash = mixedWide(hash, command.Picture.version)
	return mixedWide(hash, bit(command.Picture.Sharp))
}

// mixed is a fingerprint with one more word mixed in.
func mixed(hash uint64, value uint32) uint64 {
	return (hash ^ uint64(value)) * fingerprintPrime
}

// mixedWide is a fingerprint with a 64-bit value mixed in, one half after the other.
func mixedWide(hash uint64, value uint64) uint64 {
	return mixed(mixed(hash, uint32(value)), uint32(value>>32))
}

// bit is 1 for true and 0 for false.
func bit(value bool) uint64 {
	if value {
		return 1
	}
	return 0
}

// Rectangle draws a rounded rectangle: fill inside, and a border of a width drawn inside the area.
// A transparent fill or border is skipped.
func (list *List) Rectangle(area Rectangle, radius float32, fill, border Color, borderWidth float32) {
	if area.IsEmpty() || (!fill.IsVisible() && (!border.IsVisible() || borderWidth <= 0)) {
		return
	}
	list.add(Command{Kind: RectangleKind, Area: area, Radius: radius, Fill: fill, Border: border, BorderWidth: borderWidth})
}

// Shadow draws a soft shadow for a rounded rectangle, fading out over blur pixels on every side
// and falling offsetY pixels below it. Draw it before the rectangle that casts it.
func (list *List) Shadow(area Rectangle, radius, blur, offsetY float32, color Color) {
	if area.IsEmpty() || !color.IsVisible() {
		return
	}
	shadowed := Rectangle{X: area.X - blur, Y: area.Y - blur + offsetY, Width: area.Width + 2*blur, Height: area.Height + 2*blur}
	list.add(Command{Kind: ShadowKind, Area: shadowed, Radius: radius, Blur: blur, Fill: color})
}

// Backdrop shows, inside a rounded rectangle, what was drawn behind it, blurred: the frosted glass
// under a translucent panel, whose Rectangle comes next, over it. blur is how far each point
// spreads, in layout pixels. The first backdrop of a layer takes a picture of everything drawn so
// far, and every backdrop of that layer reads it, so a layer of many panels costs one blur; a
// panel does not blur another of its own layer. A backend that cannot blur leaves it out.
func (list *List) Backdrop(area Rectangle, radius, blur float32) {
	if area.IsEmpty() || blur <= 0 {
		return
	}
	list.add(Command{Kind: BackdropKind, Area: area, Radius: radius, Blur: blur})
}

// Light, in a list, is drawn as Unity draws 2D lights: the lights are added up into a picture of
// light that starts at an ambient colour, which then multiplies everything drawn before it. Lights
// do nothing until a Lighting comes after them; each Lighting takes the lights since the last one.
// A colour's alpha is a light's intensity, up to 2: a white ambient at 1 leaves what it lights as
// it is, less darkens it, and light can brighten what it falls on up to twice. A backend that
// cannot light leaves lights out, and draws the scene unlit.

// PointLight adds a disc of light round a point (x, y): full inside inner, fading to nothing at
// outer, in layout pixels, of a colour whose alpha is its intensity.
func (list *List) PointLight(x, y, inner, outer float32, color Color) {
	if !(outer > 0) || !isFinite(outer) || !color.IsVisible() || !color.hasFiniteChannels() { // NaN compares false: it goes too
		return
	}
	if !(inner > 0) { // max would pass a NaN through
		inner = 0
	}
	area := Rectangle{X: x - outer, Y: y - outer, Width: 2 * outer, Height: 2 * outer}
	list.add(Command{Kind: PointLightKind, Area: area, Radius: min(inner, outer), Fill: color})
}

// SpriteLight adds a picture shining as a light over an area, tinted by a colour whose alpha is
// its intensity: a lamp's glow, a sign that shines.
func (list *List) SpriteLight(picture *Image, area Rectangle, color Color) {
	if picture == nil || picture.Pixels == nil || area.IsEmpty() || !color.IsVisible() || !color.hasFiniteChannels() {
		return
	}
	list.add(Command{Kind: SpriteLightKind, Area: area, Picture: picture, Fill: color})
}

// Lighting lights what was drawn before it in the list, in its layer and those under it, with the
// lights added since the last Lighting, over an ambient colour (its alpha, the ambient's intensity:
// 1 is plain daylight, less dims what no light reaches). Inside a clip it lights only the clip:
// a scene's view lit inside an interface leaves the interface around it as it is. An ambient with
// a channel that is not a number or is infinite adds nothing.
func (list *List) Lighting(ambient Color) {
	if !ambient.hasFiniteChannels() { // 0 is a fair ambient, the dark; a colour or intensity that is no number is not
		return
	}
	// not list.add: a clip that hides everything still lights nothing, but is no reason to drop it
	clip, clipped := list.currentClip()
	list.Commands = append(list.Commands, Command{Kind: LightingKind, Fill: ambient, Layer: list.layer, Clip: clip, HasClip: clipped})
}

// Text draws one line of text starting at x, with its baseline at baseline. Characters the font
// lacks are drawn as a question mark.
func (list *List) Text(text string, x, baseline, size float32, weight Weight, color Color) {
	if text == "" || size <= 0 || !color.IsVisible() {
		return
	}
	list.add(Command{Kind: TextKind, Text: text, Area: Rectangle{X: x, Y: baseline - size, Width: 0, Height: size},
		Baseline: baseline, Size: size, Weight: weight, Fill: color})
}

// Icon draws an icon by name (a Lucide icon, https://lucide.dev) filling a square of size pixels
// whose top-left corner is at (x, y).
func (list *List) Icon(name string, x, y, size float32, color Color) {
	if name == "" || size <= 0 || !color.IsVisible() {
		return
	}
	list.add(Command{Kind: IconKind, Text: name, Area: Rectangle{X: x, Y: y, Width: size, Height: size}, Size: size, Fill: color})
}

// Image draws a picture covering a rounded rectangle: scaled to fill it, and cropped evenly at the
// sides or at the top and bottom when their shapes differ, as photos fill cards and avatars. tint
// multiplies its colours; white draws it as it is, and a lower opacity fades it.
func (list *List) Image(picture *Image, area Rectangle, radius float32, tint Color) {
	if picture == nil || picture.Pixels == nil || area.IsEmpty() || !tint.IsVisible() {
		return
	}
	if width, height := picture.Size(); width == 0 || height == 0 {
		return
	}
	list.add(Command{Kind: ImageKind, Picture: picture, Area: area, Radius: radius, Fill: tint})
}
