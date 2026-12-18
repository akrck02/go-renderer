# 🔤 Text and fonts

This guide is for a program that writes text with the overlay or a draw list. At the end you will
know which fonts it draws with, and how it finds a character those fonts lack. You will know how
emoji and icons are drawn, and how to make the program smaller when it must download little.

## The idea: pictures of letters

A font file holds an outline for each character it knows. The GPU cannot draw outlines, only
pictures. So the overlay turns each character into a small grey picture the first time a frame
needs it, at the exact pixel size it is shown at. It keeps the picture in the atlas (see
[how it is drawn](3-overlay.md#how-it-is-drawn)). From then on, drawing the letter costs one
rectangle.

So two questions decide how text behaves. *Which font holds this character?* And *how much does
carrying that font cost?* The rest of this page answers them.

## Choosing the fonts

Each painter, measurer and renderer that draws text is given an `overlay.Fonts` when it is made: a
font file for each weight, and the folders of the system's fonts.

```go
painter, err := overlay.NewPainter(overlay.Fonts{})  // the Go fonts and the system's folders
```

The zero value, `overlay.Fonts{}`, is the default: Go Regular, Medium, Bold and Mono Bold from
`golang.org/x/image/font/gofont`, and the system's usual folders. A brand's fonts go in the same
value, so two windows can draw in two fonts, and nothing is read when the package is imported.

Give the measurer the fonts the renderer draws with. Then what is measured is what is drawn.

## Characters the fonts lack

The Go fonts (or a program's own) have Latin, Greek and Cyrillic. A character they lack (Chinese,
Arabic, Devanagari, a symbol) is drawn with one of the system's fonts, as the system's own text
is. `Fonts.Folders`, by default `overlay.DefaultFontFolders()`, are Android's `/system/fonts` and `/product/fonts`, or
the desktop's usual folders.

- **Found by its file's name.** A font's file name names its script (`NotoNaskhArabic`,
  `NotoSansCJK`), which Go's `unicode` tables give for a character. A character of no named
  script is looked for in every file under 8 MB, the last resort.
- **Read once, shared.** Files are read the first time a character needs them, and a font found is
  kept, shared by every painter and measurer.
- **Accents first.** A letter and an accent written apart (`e` and `U+0301`) become the one
  character Unicode has for them (`é`) before any font is asked, as Unicode's NFC writes them.
  The Go fonts hold `é` whole, so the accent stays on its letter without a system font. Two
  accents typed in either order give the same letter: a dot below typed after a circumflex still
  makes `ệ`, as NFC puts the marks in order first. So does a dot below typed after `ê` written
  whole, which NFC takes apart before it orders the marks.
- **Cut between whole characters.** A text too long for its place is cut with "…" only between
  grapheme clusters, so a flag, a Hangul syllable or an Indic conjunct is never cut in half.

Letters are drawn one after another, left to right: Arabic letters are not joined yet, and
right-to-left text is not turned round.

## Emoji

Emoji are drawn in their own colours. Each is a PNG in the system's colour emoji font (its `CBDT`
table, found through `CBLC` and `cmap`), which `overlay/internal/colourfont` reads, as `x/image` does not.
An emoji becomes a picture in the picture atlas, scaled once to each size it is drawn at, and is
drawn with the text, faded as the text is.

Which characters are pictures follows what a browser does:

- An emoji by default (Unicode's `Emoji_Presentation`: a face, ✅, ⭐, ⚽) is a picture.
- Another character (☺, ✔) is a picture when `U+FE0F` follows it (❤️), or when no font has an
  outline of it.
- An emoji followed by `U+FE0E` (⚡︎) keeps a font's outline when one has it, as text.

Some characters are never drawn. They are the variation selectors, the zero width joiner, the
soft hyphen, the tag characters, control characters, a byte order mark, and the marks that steer
breaking and direction (`U+200B`, `U+202E`…). Sequences joined by them (a family, a skin tone) show as their
parts, since the font's ligatures are not read. A tab or a line break inside a line is drawn as a
space, as a canvas draws it, because a line of the overlay never breaks.

Only files named as fonts (`.ttf`, `.otf`, `.ttc`, `.otc`) are read, tried in turn, the one for
flags alone last.

**When no file has them.** Some systems draw emoji from vector outlines (COLRv1), which are not
read here. Android 13 and later keep the pictures too, in `NotoColorEmojiLegacy`. But a newer
phone, or one whose maker ships its own emoji font, may have no file the overlay can read. For
those, `overlay.UseSystemEmoji(drawer)` sets a function the overlay asks for an emoji no font file
has, once per emoji and size. The `android` package sets it before `main` runs, and Android's own
canvas draws the emoji (see [On Android](6-android.md)). Without a file or a drawer, the character
is a question mark.

**In a browser** a program cannot read the system's font files, but the browser draws with them.
So each emoji is drawn by the browser on a canvas that is never shown, and read back as a picture,
once per size. To tell a colour emoji from a letter, the browser draws it twice in two colours. A
colour emoji keeps its own, and a letter takes the fill's and is left to the text's fonts. See
[In a web browser](5-web.md) for the page that shows them.

## Icons

The icons come from [Lucide](https://lucide.dev) (ISC licence), copied from the `lucide-static`
npm package into `overlay/lucide`: the font `lucide.ttf`, its licence and a generated table
from names to characters. `overlay/lucide/generate.go` explains how to update them.

An icon is a character of that font, so it is drawn as a letter is. Which icons draw is the icon
font's to say. An icon the font lacks draws nothing and is reported once in the log. It may be an
unknown name, or one outside `lucide.SmallIcons` in a `smallfonts` build. Or it may be missing
from a cut of Lucide given in `Fonts.Icons`.

## A smaller program

The whole Go fonts and Lucide are built into every program: about 650 KB of a web page's
compressed download, the icon font alone 416 KB. Two build tags trade that away.

| Tag | What it embeds | What the program gives |
|---|---|---|
| none | the whole Go fonts and Lucide | nothing |
| `smallfonts` | the Go fonts cut to Latin-1 and the overlay's own signs (about 18 KB each), Lucide cut to `lucide.SmallIcons` (about sixty icons, 20 KB) | nothing |
| `ownfonts` | no text fonts; Lucide | `Fonts.Regular` |
| `ownicons` | no Lucide | `Fonts.Icons`, or no icons |

**`smallfonts`.** What a cut font keeps is drawn pixel for pixel as before, and a test checks that
it is. What it leaves out goes to the system's fonts, as any missing character does; in a browser,
which has none to read, it is a question mark. A brand's own fonts, given in `Fonts`, are kept
whole. `overlay/smallfonts/cut.go` cuts the fonts again (with fontTools' `pyftsubset`)
after they or `SmallIcons` change. The sample island in a page goes from 2.75 MB compressed to
2.10 MB.

**`ownfonts`.** A program that always brings its text fonts (an Android app drawing with the
phone's Roboto) need not carry the Go fonts. `Fonts.Regular` must then be given, or `NewPainter`
and `NewMeasurer` return `overlay.font-missing`. Each other weight left empty is drawn with the
Regular, a bold as a made-up one.

**`ownicons`.** A program that brings its own icon font, or draws no icons, leaves Lucide out.
Icons then come only from `Fonts.Icons` (Lucide's own font or a part of it: `lucide-small.ttf` is
20 KB). With none given, an icon draws nothing and one warning says why. `Fonts.Icons` replaces
the built-in Lucide in any build.

The tags combine: `ownfonts` with `smallfonts` keeps only `SmallIcons`. Go UI's Android library,
stripped, is 6.41 MB (2.60 MB compressed); 5.77 MB (2.31 MB) with `ownfonts`, and 4.87 MB
(1.89 MB) with both tags.

## Mapped, not copied

A font file holds thousands of glyphs and an interface draws a few dozen. And the files are large:
macOS's colour emoji is about 180 MB, and the fallbacks of a few scripts some 20 MB. So on macOS,
Linux and Android a fallback or colour emoji font is *mapped* into memory rather than read into
it. The system reads only the pages of the glyphs drawn, shares them with every other program
using that font, and drops them when memory runs short. A file looked in for a character it lacks
is let go at once. Windows and the browser read files whole.

One risk comes with it. A font file cut shorter in place while a program has it mapped loses
pages (`cp` empties a file before writing it again). Touching one faults (`SIGBUS`), which would
end the program. So every read of a mapped font goes through `fontfiles.ReadMapped`, which
turns that fault into an error: the glyph is not drawn, and the program goes on.

- An emoji not drawn so is asked for again, so it is drawn once the file is whole.
- A fallback font is taken only if its bytes would be taken as a program's font is
  (`fontfiles.Parse`). x/image checks that every table lies inside the file only when it reads
  bytes, not through the guarded reader, which cannot know the file's length. So a file found
  half written is refused, as `Parse` refuses it, instead of drawn with.
- A colour font that cannot be read when the first emoji is asked for (`cp` still writing it) is
  tried again once its size or time changes.
- The fonts `overlay.SystemFonts` hands out are read whole instead, as whoever takes them reads
  them unguarded. They cost about 2 MB here (the regular, bold and monospace files); macOS's
  interface font is 7.5 MB.

---

[← All the documentation](../1-overview.md)
