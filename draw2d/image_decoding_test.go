package draw2d

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"runtime"
	"testing"
)

func TestAPictureIsDecodedFromItsBytes(test *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		test.Fatal(err)
	}
	picture, err := DecodeImage(&encoded)
	if err != nil {
		test.Fatal(err)
	}
	if width, height := picture.Size(); width != 3 || height != 2 {
		test.Fatalf("decoded %d×%d; want 3×2", width, height)
	}
}

// A picture's size is read from its header alone, so a program can count its pixels before it
// decodes them.
func TestAPicturesSizeIsReadFromItsHeader(test *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 30, 20))); err != nil {
		test.Fatal(err)
	}
	if width, height, err := PictureSize(encoded.Bytes()); err != nil || width != 30 || height != 20 {
		test.Errorf("read %d × %d, %v; want 30 × 20", width, height, err)
	}
	if _, _, err := PictureSize([]byte("not a picture")); !errors.Is(err, ImageNotDecoded) {
		test.Errorf("%v, not %s", err, ImageNotDecoded.Name())
	}
}

// largestAllocationForATinyPicture is what reading a picture file of under a hundred bytes may
// allocate, in bytes, before it is refused.
const largestAllocationForATinyPicture = 64 << 20

// A PNG of 71 bytes whose header declares 50,000 × 50,000 pixels is refused before its pixels are
// allocated: image.Decode makes the whole picture first and only then finds the data short, 2.4
// GB for one grey channel, 32 GB for 65,535² pixels of 16-bit RGBA.
func TestAPictureDeclaringBillionsOfPixelsIsRefusedBeforeAllocating(test *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		test.Fatal(err)
	}
	content := encoded.Bytes()
	const side = 50000
	binary.BigEndian.PutUint32(content[16:], side) // the header's width, then its height
	binary.BigEndian.PutUint32(content[20:], side)
	binary.BigEndian.PutUint32(content[29:], crc32.ChecksumIEEE(content[12:29]))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := DecodeImage(bytes.NewReader(content))
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > largestAllocationForATinyPicture {
		test.Errorf("a %d-byte picture allocated %d MB before it was refused (%v)", len(content), allocated>>20, err)
	}
}

// A picture declaring more pixels than DecodeImage reads is refused with its own code, which
// programs check. It is a GIF, whose frame of 20,000 × 20,000 image/gif tells as it is; on a
// 32-bit machine image/png refuses as many pixels itself, as not decoded.
func TestAPictureDeclaringTooManyPixelsIsPictureTooLarge(test *testing.T) {
	const side = 20000
	if _, err := DecodeImage(bytes.NewReader(gifDeclaring(side, side))); !errors.Is(err, PictureTooLarge) {
		test.Errorf("%v, not %s", err, PictureTooLarge.Name())
	}
}

// A GIF's frame is what is decoded, not its screen, which may be far larger: a GIF whose screen
// is 20,000 pixels square and whose frame is 1 × 1 is no picture too large.
func TestAGIFIsAsLargeAsItsFrameNotItsScreen(test *testing.T) {
	const screenSide, frameSide = 20000, 1
	if width, height, err := PictureSize(gifDeclaring(screenSide, frameSide)); err != nil || width != frameSide || height != frameSide {
		test.Errorf("read %d × %d, %v; want %d × %d", width, height, err, frameSide, frameSide)
	}
}

// gifDeclaring is the header of a GIF whose screen and first frame are square, of the sides given
// in pixels, with no colour table and no pixels after: what PictureSize reads, and no more.
func gifDeclaring(screenSide, frameSide uint16) []byte {
	content := []byte("GIF89a")
	content = binary.LittleEndian.AppendUint16(content, screenSide) // its width, then its height
	content = binary.LittleEndian.AppendUint16(content, screenSide)
	content = append(content, 0, 0, 0)                       // no colour table, no background, no aspect ratio
	content = append(content, gifImageSeparator, 0, 0, 0, 0) // the frame, at the screen's corner
	content = binary.LittleEndian.AppendUint16(content, frameSide)
	content = binary.LittleEndian.AppendUint16(content, frameSide)
	return append(content, 0)
}

// decoderWorkingBytes is what a decoder allocates besides the pixels (its zlib window, its rows'
// filters, its tables), in bytes: the allowance DecodingBytes leaves to that.
const decoderWorkingBytes = 512 << 10

// pictureSide is the side, in pixels, of the pictures decoded here: large enough that the pixels
// outweigh the decoders' own working memory.
const pictureSide = 512

// encodedPictures are pictures of each kind a scene's file holds, encoded, side pixels square.
func encodedPictures(test testing.TB, side int) map[string][]byte {
	test.Helper()
	bounds := image.Rect(0, 0, side, side)
	encoded := map[string][]byte{}
	encode := func(name string, write func(*bytes.Buffer) error) {
		var buffer bytes.Buffer
		if err := write(&buffer); err != nil {
			test.Fatal(err)
		}
		encoded[name] = buffer.Bytes()
	}
	translucent := image.NewNRGBA(bounds)
	translucent.Pix[3] = 128 // one translucent pixel: PNG keeps it straight RGBA
	encode("8-bit PNG", func(buffer *bytes.Buffer) error { return png.Encode(buffer, translucent) })
	encode("opaque PNG", func(buffer *bytes.Buffer) error { return png.Encode(buffer, image.NewRGBA(bounds)) })
	encode("16-bit PNG", func(buffer *bytes.Buffer) error { return png.Encode(buffer, image.NewRGBA64(bounds)) })
	encode("grey PNG", func(buffer *bytes.Buffer) error { return png.Encode(buffer, image.NewGray(bounds)) })
	encode("JPEG", func(buffer *bytes.Buffer) error { return jpeg.Encode(buffer, image.NewRGBA(bounds), nil) })
	paletted := image.NewPaletted(bounds, color.Palette{color.Black, color.White})
	encode("GIF", func(buffer *bytes.Buffer) error { return gif.Encode(buffer, paletted, nil) })
	return encoded
}

// DecodingBytes counts at least what decoding a picture into an Image allocates, whatever it is
// stored as, so a loader that counts it before decoding is not overrun: a 16-bit PNG, counted at
// 4 bytes a pixel, took three times that.
func TestDecodingBytesCoverWhatDecodingAllocates(test *testing.T) {
	for name, content := range encodedPictures(test, pictureSide) {
		counted, err := DecodingBytes(content)
		if err != nil {
			test.Fatalf("%s: %v", name, err)
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := DecodeImage(bytes.NewReader(content)); err != nil {
			test.Fatalf("%s: %v", name, err)
		}
		runtime.ReadMemStats(&after)
		allocated := int64(after.TotalAlloc-before.TotalAlloc) - int64(len(content)) // its copy, read whole
		if allocated > counted+decoderWorkingBytes {
			test.Errorf("%s: decoding allocated %d bytes, %d were counted", name, allocated, counted)
		}
	}
}

// A progressive JPEG is decoded by keeping every block's coefficients, 4 bytes a pixel for each
// colour, until its last scan has been read: DecodingBytes must count them, or a file of
// progressive textures overruns the loader's memory allowance as a 16-bit PNG did.
func TestDecodingBytesCoverAProgressiveJPEG(test *testing.T) {
	content := progressiveGreyJPEG(progressiveGreySide)
	counted, err := DecodingBytes(content)
	if err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := DecodeImage(bytes.NewReader(content)); err != nil {
		test.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	allocated := int64(after.TotalAlloc-before.TotalAlloc) - int64(len(content)) // its copy, read whole
	if allocated > counted+decoderWorkingBytes {
		test.Errorf("decoding a progressive JPEG allocated %d bytes, %d were counted", allocated, counted)
	}
}

// An opaque PNG, most of a scene's textures, is decoded as premultiplied RGBA, and an Image keeps
// straight RGBA: the two are the same four bytes a pixel, so the decoded pixels are made straight
// where they lie. Copying them into a second picture took twice the pixels' memory for every
// texture a scene loads. The pixels come out as they went in, and DecodingBytes counts that one
// copy, so a loader's allowance is not spent on a copy that is never made.
func TestDecodingAnOpaquePictureKeepsOneCopyOfItsPixels(test *testing.T) {
	const side = 256
	picture := texturedPicture(side, false)
	var content bytes.Buffer
	if err := png.Encode(&content, picture); err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	decoded, err := DecodeImage(bytes.NewReader(content.Bytes()))
	runtime.ReadMemStats(&after)
	if err != nil {
		test.Fatal(err)
	}
	pixelBytes := int64(len(picture.Pix))
	if allocated := int64(after.TotalAlloc - before.TotalAlloc); allocated > pixelBytes*3/2 {
		test.Errorf("decoding %d bytes of pixels allocated %d: a second copy of them", pixelBytes, allocated)
	}
	if !bytes.Equal(decoded.Pixels.Pix, picture.Pix) {
		test.Error("the decoded pixels are not the picture's")
	}
	if counted, err := DecodingBytes(content.Bytes()); err != nil || counted != pixelBytes {
		test.Errorf("DecodingBytes counts %d bytes (%v), want the one copy's %d", counted, err, pixelBytes)
	}
}

// texturedPicture is a picture of a side with a pattern that compresses as a photo's texture
// does: smooth gradients with fine detail, every pixel opaque unless withAlpha.
func texturedPicture(side int, withAlpha bool) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			opacity := uint8(255)
			if withAlpha {
				opacity = uint8(128 + (x*y)%128)
			}
			picture.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), uint8((x ^ y) * 7), opacity})
		}
	}
	return picture
}

// BenchmarkDecodingATexture decodes a 1024 × 1024 picture as a scene's texture is: a PNG with
// opacity, an opaque one (which Go decodes as RGBA, not NRGBA) and a JPEG (YCbCr).
func BenchmarkDecodingATexture(benchmark *testing.B) {
	const side = 1024
	encoded := map[string][]byte{}
	for _, withAlpha := range []bool{true, false} {
		var content bytes.Buffer
		if err := png.Encode(&content, texturedPicture(side, withAlpha)); err != nil {
			benchmark.Fatal(err)
		}
		name := "png-opaque"
		if withAlpha {
			name = "png-alpha"
		}
		encoded[name] = content.Bytes()
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, texturedPicture(side, false), &jpeg.Options{Quality: 90}); err != nil {
		benchmark.Fatal(err)
	}
	encoded["jpeg"] = photo.Bytes()
	for _, name := range []string{"png-alpha", "png-opaque", "jpeg"} {
		benchmark.Run(name, func(benchmark *testing.B) {
			benchmark.ReportAllocs()
			for range benchmark.N {
				if _, err := DecodeImage(bytes.NewReader(encoded[name])); err != nil {
					benchmark.Fatal(err)
				}
			}
		})
	}
}

// adam7Passes are where each of an interlaced PNG's seven passes starts, and its steps across and
// down (the PNG specification, 8.2).
var adam7Passes = [7][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}}

// interlacedTranslucentPNG is an interlaced (Adam7) 8-bit RGBA PNG of a side, every pixel the same
// translucent grey. Go's encoder writes no interlaced PNG, so it is written here.
func interlacedTranslucentPNG(side int) []byte {
	var content bytes.Buffer
	content.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, data []byte) {
		_ = binary.Write(&content, binary.BigEndian, uint32(len(data))) // a bytes.Buffer takes every write
		content.WriteString(kind)
		content.Write(data)
		_ = binary.Write(&content, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(kind), data...)))
	}
	const rgbaColour, adam7, bytesPerPixel = 6, 1, 4
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header[0:], uint32(side))
	binary.BigEndian.PutUint32(header[4:], uint32(side))
	header[8], header[9], header[12] = 8, rgbaColour, adam7
	chunk("IHDR", header)
	var rows bytes.Buffer
	for _, pass := range adam7Passes {
		width := (side - pass[0] + pass[2] - 1) / pass[2]
		height := (side - pass[1] + pass[3] - 1) / pass[3]
		row := bytes.Repeat([]byte{128}, 1+width*bytesPerPixel)
		row[0] = 0 // no filter
		for range max(height, 0) * min(width, 1) {
			rows.Write(row)
		}
	}
	var compressed bytes.Buffer
	writer := zlib.NewWriter(&compressed)
	_, _ = writer.Write(rows.Bytes()) // a bytes.Buffer takes every write
	_ = writer.Close()
	chunk("IDAT", compressed.Bytes())
	chunk("IEND", nil)
	return content.Bytes()
}

// DecodingBytes promises the most decoding takes, and gltf counts a picture's pixels against a
// file's allowance by it. Go decodes an interlaced PNG one pass at a time, each into a picture of
// its own, before it lays them into the whole: twice the pixels DecodingBytes counts for
// straight RGBA, so a file of interlaced textures takes twice what it is allowed.
func TestDecodingBytesCoverAnInterlacedPNG(test *testing.T) {
	content := interlacedTranslucentPNG(pictureSide)
	counted, err := DecodingBytes(content)
	if err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := DecodeImage(bytes.NewReader(content)); err != nil {
		test.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	allocated := int64(after.TotalAlloc-before.TotalAlloc) - int64(len(content)) // its copy, read whole
	if allocated > counted+decoderWorkingBytes {
		test.Errorf("an interlaced PNG: decoding allocated %d bytes, %d were counted", allocated, counted)
	}
}

// fuzzedPictureSide is the side, in pixels, of the pictures FuzzDecodingBytesCoverWhatDecodingAllocates
// starts from: small, so the fuzzer changes their headers and data more than their pixels.
const fuzzedPictureSide = 8

// FuzzDecodingBytesCoverWhatDecodingAllocates decodes any bytes as a picture, as a scene's file
// or a download may hold anything: what DecodingBytes counts before decoding covers what decoding
// then allocates, whether it ends in a picture or an error, so a loader that counts first is never
// overrun; a picture DecodingBytes refuses, DecodeImage refuses too, and one it decodes is the
// size PictureSize read.
func FuzzDecodingBytesCoverWhatDecodingAllocates(f *testing.F) {
	for _, content := range encodedPictures(f, fuzzedPictureSide) {
		f.Add(content)
	}
	f.Add(interlacedTranslucentPNG(fuzzedPictureSide))
	f.Add(progressiveGreyJPEG(8 * fuzzedPictureSide))
	f.Add(animatedGIF(f))
	for _, extension := range gifExtensionsOfOddLengths() {
		f.Add(gifWithExtensionBeforeItsFrame(extension))
	}
	f.Fuzz(func(test *testing.T, content []byte) {
		counted, countErr := DecodingBytes(content)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		decoded, decodeErr := DecodeImage(bytes.NewReader(content))
		runtime.ReadMemStats(&after)
		if countErr != nil {
			if decodeErr == nil {
				test.Fatalf("a picture DecodingBytes refuses (%v) is decoded", countErr)
			}
			return
		}
		allocated := int64(after.TotalAlloc-before.TotalAlloc) - int64(len(content)) // its copy, read whole
		if allocated > counted+decoderWorkingBytes {
			test.Fatalf("decoding allocated %d bytes, %d were counted (%v)", allocated, counted, decodeErr)
		}
		width, height, _ := PictureSize(content) // read without an error, as DecodingBytes did
		if decodeErr != nil {
			return
		}
		if decodedWidth, decodedHeight := decoded.Size(); decodedWidth != width || decodedHeight != height {
			test.Fatalf("a picture declaring %d × %d decoded as %d × %d", width, height, decodedWidth, decodedHeight)
		}
	})
}

// animatedGIF is a GIF of two frames, looping, each shown for a while: image/gif writes it with
// an application extension (its loop count) and a graphic control extension (its delay) before
// the first frame, so the fuzzer starts from the extensions a GIF holds most.
func animatedGIF(test testing.TB) []byte {
	test.Helper()
	const delayHundredths = 10
	frame := image.NewPaletted(image.Rect(0, 0, fuzzedPictureSide, fuzzedPictureSide), color.Palette{color.Black, color.White})
	animation := &gif.GIF{
		Image: []*image.Paletted{frame, frame},
		Delay: []int{delayHundredths, delayHundredths},
	}
	var buffer bytes.Buffer
	if err := gif.EncodeAll(&buffer, animation); err != nil {
		test.Fatal(err)
	}
	return buffer.Bytes()
}

// gifExtensionsOfOddLengths are a GIF's extensions of each kind image/gif reads, and one it
// refuses, each label followed by what it holds: empty, short and long, and with headers of other
// sizes than the specification's. Their bytes hold 1 × 1 frame descriptors where a walk that
// misreads an extension's length would land, so the fuzzer starts next to every such mistake.
func gifExtensionsOfOddLengths() [][]byte {
	const longestSubBlock = 255
	descriptors := bytes.Repeat([]byte{gifImageSeparator, 0, 0, 0, 0, 1, 0, 1, 0, 0}, 26)
	subBlock := func(length int) []byte { return append([]byte{byte(length)}, descriptors[:length]...) }
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	end := []byte{0}
	return [][]byte{
		{0xf9, 4, 0, 0, 0, 0, 0},                 // graphic control, as the specification has it
		{0xf9, 0, gifImageSeparator, 0, 0, 0, 0}, // graphic control of size 0, which image/gif refuses
		{0xfe, 0},                                // an empty comment
		join([]byte{0xfe}, subBlock(1), end),     // a short comment
		join([]byte{0xfe}, subBlock(longestSubBlock), subBlock(gifImageSeparator), end),
		{0xff, 0, 0}, // an application header of size 0, no sub-blocks
		join([]byte{0xff, 0}, subBlock(gifImageSeparator), end),
		join([]byte{0xff, 11}, []byte("NETSCAPE2.0"), []byte{3, 1, 0, 0}, end),
		join([]byte{0xff}, subBlock(longestSubBlock), subBlock(1), end),
		join([]byte{0x01, 0}, descriptors[:12], end), // plain text: 13 bytes starting with a 0
		join([]byte{0x01}, subBlock(12), subBlock(longestSubBlock), end),
		{0x02, 0}, // a kind image/gif refuses
	}
}

// gifWithExtensionBeforeItsFrame is a GIF of one frame, 8 pixels square, as is its screen, after
// the extension given: its label and what it holds.
func gifWithExtensionBeforeItsFrame(extension []byte) []byte {
	content := []byte("GIF89a")
	content = binary.LittleEndian.AppendUint16(content, fuzzedPictureSide)
	content = binary.LittleEndian.AppendUint16(content, fuzzedPictureSide)
	content = append(content, 0x80, 0, 0, 0, 0, 0, 0xff, 0xff, 0xff) // a table of 2 colours
	content = append(content, gifExtensionIntroducer)
	content = append(content, extension...)
	content = append(content, gifImageSeparator, 0, 0, 0, 0)
	content = binary.LittleEndian.AppendUint16(content, fuzzedPictureSide)
	content = binary.LittleEndian.AppendUint16(content, fuzzedPictureSide)
	content = append(content, 0) // no colour table of its own
	// 8 × 8 pixels of colour 0, compressed (LZW, codes of 3 bits)
	content = append(content, 2, 7, 0x84, 0x8f, 0xa9, 0xcb, 0xed, 0x79, 0x42, 0)
	return append(content, 0x3b)
}

// A JPEG whose frame declares no width and 12,336 rows is refused as damaged, by PictureSize and
// DecodeImage alike: image/jpeg decoded it as an Image of 0 × 0, another size than its header's,
// so a program sizing a texture from the header got another picture than the one decoded. Found
// by FuzzDecodingBytesCoverWhatDecodingAllocates (testdata/fuzz/FuzzDecodingBytesCoverWhatDecodingAllocates/ca3a45d2de25042c).
func TestAPictureDeclaringNoWidthIsImageNotDecoded(test *testing.T) {
	content := []byte("\xff\xd8\xff\xc2\x00\v\b00\x00\x00\x01\x01A\x00\xff\xda\x00\b\x01\x010\x00\x002\xff\xd9")
	if _, _, err := PictureSize(content); !errors.Is(err, ImageNotDecoded) {
		test.Errorf("PictureSize: %v, not %s", err, ImageNotDecoded.Name())
	}
	if _, err := DecodeImage(bytes.NewReader(content)); !errors.Is(err, ImageNotDecoded) {
		test.Errorf("DecodeImage: %v, not %s", err, ImageNotDecoded.Name())
	}
}

// A GIF whose screen is 12,336 pixels square and whose one frame is 8 × 8 decodes as its 8 × 8
// frame, and PictureSize reads that frame's size: it read the screen's, so DecodingBytes counted
// 760 MB for a file of 39 bytes, and a program sizing a texture from it got another picture than
// the one decoded. Found by FuzzDecodingBytesCoverWhatDecodingAllocates
// (testdata/fuzz/FuzzDecodingBytesCoverWhatDecodingAllocates/86dcbecfd28fd676).
func TestAGIFDecodesAtItsFirstFramesSize(test *testing.T) {
	content := []byte("GIF87a0000\x8000000000,0 0 \b\x00\b\x000\x02\a\x84\x8f\xa9\xcb\xedyB\x00")
	const frameSide = 8
	width, height, err := PictureSize(content)
	if err != nil || width != frameSide || height != frameSide {
		test.Fatalf("read %d × %d, %v; want %d × %d", width, height, err, frameSide, frameSide)
	}
	decoded, err := DecodeImage(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	if decodedWidth, decodedHeight := decoded.Size(); decodedWidth != width || decodedHeight != height {
		test.Errorf("a GIF declaring %d × %d decoded as %d × %d", width, height, decodedWidth, decodedHeight)
	}
}

// A GIF's plain text extension is 13 bytes, whatever its first byte says, as image/gif reads it,
// and sub-blocks after them. PictureSize reads that first byte as a sub-block's length: with a 0
// there it skips one byte, and finds a 1 × 1 frame descriptor inside the extension, which image/gif
// never reads, while the frame image/gif decodes comes after the extension. So a GIF whose real
// frame is 20,000 pixels square is counted as 1 × 1 and decoded at 400 million pixels, past the
// limit; before PictureSize read the frame, it counted the screen, which holds every frame, and
// refused it as PictureTooLarge. An 8 × 8 one, as small, decodes at another size than read.
func TestAGIFsPlainTextExtensionHidesNoFrameFromPictureSize(test *testing.T) {
	const decodedSide, refusedSide = 8, 20000
	small := gifWithFrameAfterPlainText(decodedSide)
	width, height, err := PictureSize(small)
	if err != nil || width != decodedSide || height != decodedSide {
		test.Errorf("read %d × %d, %v; image/gif decodes %d × %d", width, height, err, decodedSide, decodedSide)
	}
	if decoded, err := gif.Decode(bytes.NewReader(small)); err != nil || decoded.Bounds().Dx() != decodedSide {
		test.Fatalf("the GIF is not what image/gif decodes at %d pixels a side: %v", decodedSide, err)
	}
	if _, _, err := PictureSize(gifWithFrameAfterPlainText(refusedSide)); !errors.Is(err, PictureTooLarge) {
		test.Errorf("a GIF whose frame is %d pixels a side: %v, not %s", refusedSide, err, PictureTooLarge.Name())
	}
}

// gifWithFrameAfterPlainText is a GIF of one frame, side pixels square, as is its screen, after a
// plain text extension whose 13 bytes start with a 0 and hold a 1 × 1 frame descriptor.
func gifWithFrameAfterPlainText(side uint16) []byte {
	const imageSeparator = 0x2c // a frame descriptor starts with it
	content := []byte("GIF89a")
	content = binary.LittleEndian.AppendUint16(content, side)
	content = binary.LittleEndian.AppendUint16(content, side)
	content = append(content, 0x80, 0, 0, 0, 0, 0, 0xff, 0xff, 0xff) // a table of 2 colours
	content = append(content, 0x21, 0x01)                            // a plain text extension
	content = append(content, 0, imageSeparator, 0, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0)
	content = append(content, 0) // its sub-blocks end
	content = append(content, imageSeparator, 0, 0, 0, 0)
	content = binary.LittleEndian.AppendUint16(content, side)
	content = binary.LittleEndian.AppendUint16(content, side)
	content = append(content, 0) // no colour table of its own
	// 8 × 8 pixels of colour 0, compressed (LZW, codes of 3 bits); a larger frame is never decoded
	content = append(content, 2, 7, 0x84, 0x8f, 0xa9, 0xcb, 0xed, 0x79, 0x42, 0)
	return append(content, 0x3b)
}

// TestAGIFsApplicationExtensionHidesNoFrameFromPictureSize: image/gif reads an application
// extension's first byte as the size of a fixed header and, whatever it is, then reads sub-blocks
// up to an empty one; a 0 there does not end the extension. A walk that takes that 0 for the end
// finds a 1 × 1 descriptor in the sub-block after it, so a GIF whose frame is 20,000 pixels square
// would be counted as 1 × 1 instead of refused as PictureTooLarge.
func TestAGIFsApplicationExtensionHidesNoFrameFromPictureSize(test *testing.T) {
	const decodedSide, refusedSide = 8, 20000
	small := gifWithFrameAfterEmptyApplicationHeader(decodedSide)
	if decoded, err := gif.Decode(bytes.NewReader(small)); err != nil || decoded.Bounds().Dx() != decodedSide {
		test.Fatalf("the GIF is not what image/gif decodes at %d pixels a side: %v", decodedSide, err)
	}
	width, height, err := PictureSize(small)
	if err != nil || width != decodedSide || height != decodedSide {
		test.Errorf("read %d × %d, %v; image/gif decodes %d × %d", width, height, err, decodedSide, decodedSide)
	}
	if _, _, err := PictureSize(gifWithFrameAfterEmptyApplicationHeader(refusedSide)); !errors.Is(err, PictureTooLarge) {
		test.Errorf("a GIF whose frame is %d pixels a side: %v, not %s", refusedSide, err, PictureTooLarge.Name())
	}
}

// gifWithFrameAfterEmptyApplicationHeader is a GIF of one frame, side pixels square, as is its
// screen, after an application extension whose header size is 0 and whose one sub-block, 44 bytes
// long (0x2c, the separator's value), reads as a 1 × 1 frame descriptor to a walk that stops at that 0.
func gifWithFrameAfterEmptyApplicationHeader(side uint16) []byte {
	const imageSeparator = 0x2c // a frame descriptor starts with it
	content := []byte("GIF89a")
	content = binary.LittleEndian.AppendUint16(content, side)
	content = binary.LittleEndian.AppendUint16(content, side)
	content = append(content, 0x80, 0, 0, 0, 0, 0, 0xff, 0xff, 0xff) // a table of 2 colours
	content = append(content, 0x21, 0xff, 0)                         // an application extension, header size 0
	// a sub-block as long as the separator's value: a 1 × 1 descriptor, then padding
	subBlock := make([]byte, imageSeparator)
	copy(subBlock, []byte{0, 0, 0, 0, 1, 0, 1, 0, 0})
	content = append(content, imageSeparator)
	content = append(content, subBlock...)
	content = append(content, 0) // its sub-blocks end
	content = append(content, imageSeparator, 0, 0, 0, 0)
	content = binary.LittleEndian.AppendUint16(content, side)
	content = binary.LittleEndian.AppendUint16(content, side)
	content = append(content, 0) // no colour table of its own
	// 8 × 8 pixels of colour 0, compressed (LZW, codes of 3 bits); a larger frame is never decoded
	content = append(content, 2, 7, 0x84, 0x8f, 0xa9, 0xcb, 0xed, 0x79, 0x42, 0)
	return append(content, 0x3b)
}

// A GIF holding an extension of a kind image/gif cannot read (here 0x02) has no size PictureSize
// can give: image/gif stops at it, so a program counting what decoding takes must hear the GIF is
// damaged, as DecodeImage will say, not be handed the size of a frame that is never decoded.
func TestAGIFExtensionImageGIFCannotReadIsRefusedBeforeItsFrame(test *testing.T) {
	content := gifWithExtensionBeforeItsFrame([]byte{0x02, 0})
	if _, err := gif.Decode(bytes.NewReader(content)); err == nil {
		test.Fatal("image/gif decodes a GIF with an extension of kind 0x02; the test needs one it refuses")
	}
	if width, height, err := PictureSize(content); !errors.Is(err, ImageNotDecoded) {
		test.Fatalf("PictureSize gives %d × %d (%v), not ImageNotDecoded", width, height, err)
	}
}
