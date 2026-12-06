// Package fontfiles finds and reads the system's font files: the fonts it draws its own interface
// with (InterfaceFontsIn, DesktopFonts), read whole, and the fallback fonts for characters a
// program's fonts lack (Fallbacks), mapped rather than copied and read safely while other programs
// write them.
//
// The fonts a program draws with (the Go fonts, or its own) have Latin, Greek and Cyrillic. A
// character they lack (Chinese, Arabic, Devanagari, a symbol) is drawn with one of the system's
// fonts instead, as every system's own text does: a phone carries a Noto font for every script.
// The fonts are found by their file names, which name their script (NotoSansArabic,
// NotoSansCJK); a character no font is named for is looked for in every font, the last resort.
// Each file is read only when a character needs it, and once.
package fontfiles
