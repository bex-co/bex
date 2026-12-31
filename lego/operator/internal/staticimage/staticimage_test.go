/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package staticimage

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math/rand/v2"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"strings"
	"testing"
	"time"

	vpxwebp "github.com/gen2brain/vpx/webp"
	"golang.org/x/image/webp"
)

// picture is a w by h image of soft colors with grain, as a photo has them,
// and a black and a white block, which show a picture whose levels were read
// in the wrong range. alpha gives a pixel its transparency.
func picture(w, h int, alpha func(x, y int) uint8) *image.NRGBA {
	noise := rand.New(rand.NewPCG(1, 2))
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			grain := noise.IntN(12)
			c := color.NRGBA{uint8(40 + x*150/w + grain), uint8(60 + y*120/h + grain), uint8(200 - x*100/w - grain), alpha(x, y)}
			switch {
			case x < w/4 && y < h/4:
				c.R, c.G, c.B = 0, 0, 0
			case x >= w-w/4 && y < h/4:
				c.R, c.G, c.B = 255, 255, 255
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func opaque(int, int) uint8 { return 255 }

// round is a disc's transparency: none in it, all outside, a soft edge.
func round(w, h int) func(x, y int) uint8 {
	return func(x, y int) uint8 {
		dx, dy := 2*x-w, 2*y-h
		return uint8(min(255, max(0, (w*h-dx*dx-dy*dy)*2/w)))
	}
}

func jpegOf(t testing.TB, m image.Image, quality int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngOf(t testing.TB, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// opaqueRGB is m as Go's PNG decoder reads a file with no transparency.
func opaqueRGB(m image.Image) *image.RGBA {
	rgb := image.NewRGBA(m.Bounds())
	draw.Draw(rgb, rgb.Rect, m, image.Point{}, draw.Src)
	return rgb
}

// chunk is a PNG chunk, and segment a JPEG segment.
func chunk(name string, body []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	b = append(append(b, name...), body...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

func segment(marker byte, body string) []byte {
	b := binary.BigEndian.AppendUint16([]byte{0xff, marker}, uint16(len(body)+2))
	return append(b, body...)
}

// with is file with parts after its first PNG chunk or JPEG marker.
func with(file []byte, parts ...[]byte) []byte {
	at := len(jpegStart)
	if bytes.HasPrefix(file, []byte(pngStart)) {
		at = len(pngStart) + pngChunkFrame + pngHeaderBytes
	}
	return slices.Concat(file[:at], bytes.Join(parts, nil), file[at:])
}

func iccp(profile []byte) []byte {
	var b bytes.Buffer
	b.WriteString("Display\x00\x00")
	zw := zlib.NewWriter(&b)
	_, _ = zw.Write(profile)
	_ = zw.Close()
	return chunk("iCCP", b.Bytes())
}

// exif is a camera's metadata: an orientation after another tag.
func exif(o uint16) string {
	b := []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x02\x00")
	for _, tag := range [][2]uint16{{0x0100, 4032}, {0x0112, o}} {
		b = binary.LittleEndian.AppendUint16(b, tag[0])
		b = append(b, 3, 0, 1, 0, 0, 0)
		b = binary.LittleEndian.AppendUint32(b, uint32(tag[1]))
	}
	return string(append(b, 0, 0, 0, 0))
}

func forms(t testing.TB, file []byte) Forms {
	t.Helper()
	m, err := Open(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// assertPicture compares a form with the picture it must show, by the average
// of each macroblock: faithful's comparison, with colors as a browser has
// them on both sides.
func assertPicture(t *testing.T, form []byte, want image.Image) {
	t.Helper()
	if string(form[8:12]) == "WEBP" {
		if err := faithful(form, nrgba(want)); err != nil {
			t.Error(err)
		}
		return
	}
	got, _, err := image.Decode(bytes.NewReader(form))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := vpxwebp.Encode(&b, nrgba(got), vpxwebp.EncodeOptions{Quality: 100, Method: 4}); err != nil {
		t.Fatal(err)
	}
	if err := faithful(b.Bytes(), nrgba(want)); err != nil {
		t.Error(err)
	}
}

func nrgba(m image.Image) *image.NRGBA {
	n := image.NewNRGBA(image.Rectangle{Max: m.Bounds().Size()})
	draw.Draw(n, n.Rect, m, m.Bounds().Min, draw.Src)
	return n
}

// Every kind of image a browser draws the same whatever the decoder gets both
// forms, smaller than published, that show the published picture; the PNG has
// its very pixels.
func TestBothFormsShowThePublishedPicture(t *testing.T) {
	const w, h = 211, 163
	photo := picture(w, h, opaque)
	gray := image.NewGray(photo.Rect)
	draw.Draw(gray, gray.Rect, photo, image.Point{}, draw.Src)
	paletted := image.NewPaletted(photo.Rect, color.Palette{color.NRGBA{}, color.NRGBA{30, 90, 200, 128}})
	for v := range 30 {
		paletted.Palette = append(paletted.Palette, color.NRGBA{uint8(8 * v), uint8(4 * v), 90, 255})
	}
	for i := range paletted.Pix {
		if paletted.Pix[i] = gray.Pix[i] / 8; i%w < 30 {
			paletted.Pix[i] = uint8(i / w / 90)
		}
	}
	for name, file := range map[string][]byte{
		"a photo, JPEG":              jpegOf(t, photo, 98),
		"a gray JPEG":                jpegOf(t, gray, 98),
		"a screenshot, PNG":          pngOf(t, opaqueRGB(photo)),
		"a gray PNG":                 pngOf(t, gray),
		"a logo with soft edges":     pngOf(t, picture(w, h, round(w, h))),
		"a palette with see-through": pngOf(t, paletted),
	} {
		t.Run(name, func(t *testing.T) {
			f := forms(t, file)
			published, _, err := image.Decode(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			for form, b := range map[string][]byte{"WebP": f.WebP, "own": f.Own} {
				if b == nil || len(b) >= len(file) {
					t.Fatalf("the %s form has %d bytes, the file %d", form, len(b), len(file))
				}
				assertPicture(t, b, published)
			}
			if len(f.WebP) >= len(f.Own) {
				t.Errorf("the WebP has %d bytes, no fewer than the %d of the image's own format", len(f.WebP), len(f.Own))
			}
			if bytes.HasPrefix(file, []byte(pngStart)) {
				own, err := png.Decode(bytes.NewReader(f.Own))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(nrgba(own).Pix, nrgba(published).Pix) {
					t.Error("the PNG's pixels are not the published ones")
				}
			}
		})
	}
}

// A JPEG with more color samples than Go's encoder writes is brought to one
// for two by two pixels, at odd sizes too, and shows the same picture.
func TestAFullColorJPEGIsHalved(t *testing.T) {
	const w, h = 211, 163
	photo := picture(w, h, opaque)
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio420} {
		full := image.NewYCbCr(photo.Rect, ratio)
		for y := range h {
			for x := range w {
				c := photo.NRGBAAt(x, y)
				full.Y[full.YOffset(x, y)], full.Cb[full.COffset(x, y)], full.Cr[full.COffset(x, y)] = color.RGBToYCbCr(c.R, c.G, c.B)
			}
		}
		pixels, err := halved(full)
		if err != nil {
			t.Fatal(err)
		}
		b, err := (&Image{}).webp(pixels, 1<<20)
		if err != nil {
			t.Fatalf("%v: %v", ratio, err)
		}
		assertPicture(t, b, photo)
	}
	if _, err := halved(photo); !errors.Is(err, errAsPublished) {
		t.Errorf("a JPEG decoded to RGB: %v, want it left as published", err)
	}
}

// No form is as large as what it would be sent in place of: nothing is kept
// of an image already small, and no WebP beside a smaller PNG.
func TestAFormThatIsNotSmallerIsLeftOut(t *testing.T) {
	if f := forms(t, jpegOf(t, picture(200, 160, opaque), 20)); f.Own != nil {
		t.Errorf("a JPEG at quality 20 got one of %d bytes at %d", len(f.Own), jpegQuality)
	}
	// Pixel art: 32 by 32 squares of two colors at random.
	noise := rand.New(rand.NewPCG(5, 6))
	art := image.NewPaletted(image.Rect(0, 0, 128, 128), color.Palette{color.White, color.Black})
	for y := range 32 {
		for x := range 32 {
			if noise.IntN(2) == 0 {
				draw.Draw(art, image.Rect(4*x, 4*y, 4*x+4, 4*y+4), image.Black, image.Point{}, draw.Src)
			}
		}
	}
	file := pngOf(t, art)
	if f := forms(t, file); f.Own == nil || f.WebP != nil {
		t.Errorf("a two-color PNG of %d bytes got a PNG of %d and a WebP of %d, want the PNG alone", len(file), len(f.Own), len(f.WebP))
	}
}

// A camera's orientation, which neither form can carry, is turned into the
// pixels: each corner is where a browser draws it.
func TestThePicturesOrientationIsKept(t *testing.T) {
	const w, h = 160, 96
	corners := map[byte]color.NRGBA{'r': {255, 0, 0, 255}, 'g': {0, 160, 0, 255}, 'b': {0, 0, 255, 255}, 'w': {255, 255, 255, 255}}
	stored := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			stored.SetNRGBA(x, y, corners["rgbw"[x/(w/2)+2*(y/(h/2))]])
		}
	}
	file := jpegOf(t, stored, 100)
	// What a browser draws, from the top left to the bottom right.
	for o, drawn := range map[uint16]string{1: "rgbw", 2: "grwb", 3: "wbgr", 4: "bwrg", 5: "rbgw", 6: "brwg", 7: "wgbr", 8: "gwrb", 9: "rgbw"} {
		size := image.Pt(w, h)
		if o >= 5 && o <= 8 {
			size = image.Pt(h, w)
		}
		want := image.NewNRGBA(image.Rectangle{Max: size})
		for y := range size.Y {
			for x := range size.X {
				want.SetNRGBA(x, y, corners[drawn[x/(size.X/2)+2*(y/(size.Y/2))]])
			}
		}
		t.Run(fmt.Sprint(o), func(t *testing.T) {
			f := forms(t, with(file, segment(0xe1, exif(o))))
			assertPicture(t, f.WebP, want)
			assertPicture(t, f.Own, want)
		})
	}
}

// The color profile an image's colors are in goes with both forms, whole.
func TestTheColorProfileIsKept(t *testing.T) {
	profile := make([]byte, 3001) // an odd length, which a WebP pads
	for i := range profile {
		profile[i] = byte(i * i >> 3)
	}
	parts := func(name string) []byte {
		return slices.Concat(
			segment(0xe2, name+"\x01\x02"+string(profile[:2000])), segment(0xe2, name+"\x02\x02"+string(profile[2000:])))
	}
	photo, logo := picture(200, 160, opaque), picture(200, 160, round(200, 160))
	for name, tc := range map[string]struct {
		file []byte
		want image.Image
	}{
		"a JPEG in two segments":  {with(jpegOf(t, photo, 98), parts("ICC_PROFILE\x00")), photo},
		"a PNG":                   {with(pngOf(t, opaqueRGB(photo)), iccp(profile)), photo},
		"a PNG with transparency": {with(pngOf(t, logo), iccp(profile)), logo},
	} {
		t.Run(name, func(t *testing.T) {
			f := forms(t, tc.file)
			own, err := Open(bytes.NewReader(f.Own), int64(len(f.Own)))
			if err != nil || !bytes.Equal(own.header.profile, profile) {
				t.Errorf("the image's own form carries another profile (%v)", err)
			}
			at := bytes.Index(f.WebP, []byte("ICCP"))
			if at != 30 || !bytes.Equal(f.WebP[at+8:at+8+len(profile)], profile) {
				t.Fatalf("the WebP's profile is not its second chunk, whole (at %d)", at)
			}
			if size := binary.LittleEndian.Uint32(f.WebP[4:]); int(size) != len(f.WebP)-8 || len(f.WebP)%2 != 0 {
				t.Errorf("the WebP says %d bytes follow, %d do", size, len(f.WebP)-8)
			}
			assertPicture(t, f.WebP, tc.want)
			assertPicture(t, f.Own, tc.want)
		})
	}
}

// Open refuses what a form would show differently, what no decoder here
// reads, and a size no WebP has, before any pixel is read.
func TestOpenLeavesAsPublished(t *testing.T) {
	photo := opaqueRGB(picture(40, 30, opaque))
	pngFile, jpegFile := pngOf(t, photo), jpegOf(t, photo, 90)
	deep := image.NewNRGBA64(image.Rect(0, 0, 9, 9))
	var animated bytes.Buffer
	if err := gif.Encode(&animated, photo, nil); err != nil {
		t.Fatal(err)
	}
	claims := func(w, h uint32) []byte {
		b := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, w), h)
		return slices.Concat([]byte(pngStart), chunk("IHDR", append(b, 8, 2, 0, 0, 0)), chunk("IDAT", nil))
	}
	frame := func(precision, components byte) string {
		return string([]byte{precision, 0, 16, 0, 16, components}) + strings.Repeat("\x01\x11\x00", int(components))
	}
	for name, file := range map[string][]byte{
		"text":                      []byte("not an image, whatever its name says"),
		"nothing":                   nil,
		"a GIF":                     animated.Bytes(),
		"half a header":             pngFile[:20],
		"a PNG with no pixels":      pngFile[:33],
		"a JPEG with no pixels":     jpegFile[:200],
		"an animated PNG":           with(pngFile, chunk("acTL", make([]byte, 8))),
		"a PNG of 16 bits":          pngOf(t, deep),
		"a PNG in video colors":     with(pngFile, chunk("cICP", []byte{9, 16, 0, 1})),
		"a PNG with another gamma":  with(pngFile, chunk("gAMA", []byte{0, 1, 0x86, 0xa0})),
		"a PNG with other colors":   with(pngFile, chunk("cHRM", make([]byte, 32))),
		"a PNG turned on its side":  with(pngFile, chunk("eXIf", []byte(exif(6)[6:]))),
		"a PNG with a huge profile": with(pngFile, iccp(make([]byte, maxMetadata+1))),
		"a PNG of a thousand notes": with(pngFile, bytes.Repeat(chunk("tEXt", nil), maxSections)),
		"30,000 by 30,000":          claims(30000, 30000),
		"no width":                  claims(0, 10),
		"a CMYK JPEG":               with([]byte(jpegStart), segment(0xc0, frame(8, 4)), segment(0xda, "")),
		"a JPEG of 12 bits":         with([]byte(jpegStart), segment(0xc1, frame(12, 3)), segment(0xda, "")),
		"a JPEG of two sizes": with([]byte(jpegStart), segment(0xe0, "JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"),
			segment(0xc0, "\x08\x20\x00\x20\x00\x01\x01\x11\x00"), segment(0xc0, frame(8, 3)), segment(0xda, "")),
		"a JPEG missing a part of its profile": with(jpegFile, segment(0xe2, "ICC_PROFILE\x00\x02\x02x")),
	} {
		if _, err := Open(bytes.NewReader(file), int64(len(file))); err == nil {
			t.Errorf("%s was opened", name)
		}
	}
	// A segment behind a fill byte, which a decoder skips and this reading
	// would take for the length of 57,600 bytes, here up to a header that says
	// nothing of the picture's orientation.
	turned := append([]byte(jpegStart+"\xff"), segment(0xe1, exif(6))...)
	for left := 2 + 2 + 0xe100 - len(turned); left > 0; left = 2 + 2 + 0xe100 - len(turned) {
		turned = append(turned, segment(0xfe, strings.Repeat(" ", min(left, 40000)-4))...)
	}
	turned = append(turned, jpegFile[2:]...)
	if m, err := Open(bytes.NewReader(turned), int64(len(turned))); err == nil && m.header.orientation != 6 {
		t.Error("an orientation behind a fill byte was missed")
	}
	// sRGB's own gamma and primaries, and those beside an sRGB chunk, change
	// nothing.
	for name, file := range map[string][]byte{
		"sRGB's gamma and primaries": with(pngFile, chunk("gAMA", srgbGamma), chunk("cHRM", srgbPrimaries)),
		"an sRGB chunk":              with(pngFile, chunk("sRGB", []byte{0}), chunk("gAMA", []byte{0, 1, 0x86, 0xa0})),
	} {
		if _, err := Open(bytes.NewReader(file), int64(len(file))); err != nil {
			t.Errorf("a PNG with %s: %v", name, err)
		}
	}
}

// A file that breaks off is an error and no form.
func TestABrokenImageHasNoForms(t *testing.T) {
	photo := opaqueRGB(picture(200, 160, opaque))
	for name, file := range map[string][]byte{"PNG": pngOf(t, photo), "JPEG": jpegOf(t, photo, 90)} {
		short := file[:len(file)*2/3]
		m, err := Open(bytes.NewReader(short), int64(len(short)))
		if err != nil {
			t.Fatal(err)
		}
		if f, err := m.Encode(); err == nil || f.WebP != nil || f.Own != nil {
			t.Errorf("two thirds of a %s got forms (%v)", name, err)
		}
	}
}

// faithful refuses a WebP that is not the image: another size, one macroblock
// of another picture, another transparency, a file no decoder reads, and the
// levels the encoder writes when it takes a JPEG's planes for a video's.
func TestFaithfulRefusesAnotherPicture(t *testing.T) {
	encode := func(m image.Image) []byte {
		var b bytes.Buffer
		if err := vpxwebp.Encode(&b, m, vpxwebp.EncodeOptions{Quality: webpQuality, Method: webpMethod}); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	want := picture(200, 160, opaque)
	if err := faithful(encode(want), want); err != nil {
		t.Fatal(err)
	}
	patched := picture(200, 160, opaque)
	draw.Draw(patched, image.Rect(96, 80, 112, 96), image.NewUniform(color.NRGBA{250, 40, 40, 255}), image.Point{}, draw.Src)
	planes, err := jpeg.Decode(bytes.NewReader(jpegOf(t, want, 95)))
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string][]byte{
		"another size":              encode(picture(200, 161, opaque)),
		"one macroblock":            encode(patched),
		"another transparency":      encode(picture(200, 160, round(200, 160))),
		"a cut file":                encode(want)[:900],
		"levels not made a video's": encode(planes),
	} {
		if err := faithful(file, want); err == nil {
			t.Errorf("%s passed", name)
		}
	}
}

// An image whose WebP comes out wrong has no form at all.
func TestAWrongWebPIsNotKept(t *testing.T) {
	file := jpegOf(t, picture(200, 160, opaque), 95)
	defer func(encode func(io.Writer, image.Image, ...vpxwebp.EncodeOptions) error) { encodeWebP = encode }(encodeWebP)
	encodeWebP = func(w io.Writer, m image.Image, o ...vpxwebp.EncodeOptions) error {
		return vpxwebp.Encode(w, image.NewGray(m.Bounds()), o...)
	}
	m, err := Open(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	if f, err := m.Encode(); err == nil || f.WebP != nil || f.Own != nil {
		t.Errorf("a black WebP of a photo was kept: forms of %d and %d bytes (%v)", len(f.WebP), len(f.Own), err)
	}
}

// A JPEG larger than a screen is encoded the quick way, any other image the
// thorough one.
func TestALargeJPEGIsEncodedTheQuickWay(t *testing.T) {
	var method int
	defer func(encode func(io.Writer, image.Image, ...vpxwebp.EncodeOptions) error) { encodeWebP = encode }(encodeWebP)
	encodeWebP = func(_ io.Writer, _ image.Image, o ...vpxwebp.EncodeOptions) error {
		method = o[0].Method
		return errNotSmaller
	}
	for _, tc := range []struct {
		width, method int
		jpeg          bool
	}{{1920, webpMethod, true}, {1950, largeMethod, true}, {1950, webpMethod, false}} {
		m := &Image{header: header{planar: tc.jpeg}}
		if _, err := m.webp(image.NewGray(image.Rect(0, 0, tc.width, 1080)), 1); err == nil || method != tc.method {
			t.Errorf("%d by 1080 pixels (JPEG: %t) were encoded with method %d (%v), want %d", tc.width, tc.jpeg, method, err, tc.method)
		}
	}
}

// Memory is no less than what an encode holds at its fullest, on the images
// that take the most: noise, whose encodings are the largest. The collector
// runs each time the heap grows by a tenth, and counts what is in use.
func TestMemoryCoversTheEncode(t *testing.T) {
	noise := rand.New(rand.NewPCG(3, 4))
	const side = 1000
	loud := image.NewNRGBA(image.Rect(0, 0, side, side))
	for i := range loud.Pix {
		loud.Pix[i] = uint8(noise.Uint32())
	}
	flat := opaqueRGB(loud)
	for i := 3; i < len(flat.Pix); i += 4 {
		flat.Pix[i] = 255
	}
	jpegFile := jpegOf(t, flat, 95)
	for name, file := range map[string][]byte{
		"transparent": pngOf(t, loud),
		"opaque":      pngOf(t, flat),
		"planar":      jpegFile,
		"turned":      with(jpegFile, segment(0xe1, exif(6))),
	} {
		t.Run(name, func(t *testing.T) {
			m, err := Open(bytes.NewReader(file), int64(len(file)))
			if err != nil {
				t.Fatal(err)
			}
			defer debug.SetGCPercent(debug.SetGCPercent(10))
			for range 3 { // the encoder's pool keeps an earlier image's buffers for two
				runtime.GC()
			}
			before := liveBytes()
			peak, stop, stopped := int64(0), make(chan struct{}), make(chan struct{})
			go func() {
				defer close(stopped)
				for {
					select {
					case <-stop:
						return
					case <-time.After(time.Millisecond):
						peak = max(peak, liveBytes()-before)
					}
				}
			}()
			_, err = m.Encode()
			close(stop)
			<-stopped
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%.1f bytes a pixel", float64(peak)/side/side)
			// A busy machine's collector finds a little more in use than is.
			if peak > m.Memory()*11/10 {
				t.Errorf("the encode held %d bytes a pixel, Memory says %d", peak/side/side, m.Memory()/side/side)
			}
		})
	}
}

// liveBytes is what the last collection found in use.
func liveBytes() int64 {
	s := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(s)
	return int64(s[0].Value.Uint64())
}

// Whatever the bytes, Open and Encode return: no panic, no form as large as
// the file, and no WebP the Go project's decoder cannot read.
func FuzzEncode(f *testing.F) {
	small := picture(40, 30, round(40, 30))
	paletted := image.NewPaletted(image.Rect(0, 0, 20, 20), color.Palette{color.NRGBA{}, color.White})
	f.Add(pngOf(f, small))
	f.Add(with(pngOf(f, opaqueRGB(small)), iccp([]byte("profile"))))
	f.Add(pngOf(f, paletted))
	f.Add(with(jpegOf(f, small, 90), segment(0xe1, exif(6)), segment(0xe2, "ICC_PROFILE\x00\x01\x01x")))
	f.Fuzz(func(t *testing.T, file []byte) {
		m, err := Open(bytes.NewReader(file), int64(len(file)))
		if err != nil || m.Memory() > 16<<20 {
			return
		}
		forms, err := m.Encode()
		if err != nil {
			return
		}
		if forms.WebP != nil {
			if _, err := webp.Decode(bytes.NewReader(forms.WebP)); err != nil && m.header.profile == nil {
				t.Errorf("the WebP cannot be read: %v", err)
			}
		}
		if len(forms.WebP) >= len(file) || len(forms.Own) >= len(file) {
			t.Errorf("forms of %d and %d bytes for a file of %d", len(forms.WebP), len(forms.Own), len(file))
		}
	})
}
