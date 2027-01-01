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
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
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

func gamma(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

// interlaced is m, an opaque image, as an interlaced PNG, which Go's encoder
// does not write.
func interlaced(m *image.RGBA) []byte {
	size := m.Rect.Size()
	var raw bytes.Buffer
	zw := zlib.NewWriter(&raw)
	for _, pass := range [][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}} {
		for y := pass[1]; y < size.Y; y += pass[3] {
			row := []byte{0}
			for x := pass[0]; x < size.X; x += pass[2] {
				row = append(row, m.Pix[m.PixOffset(x, y):][:3]...)
			}
			if len(row) > 1 {
				_, _ = zw.Write(row)
			}
		}
	}
	_ = zw.Close()
	head := append(append(gamma(uint32(size.X)), gamma(uint32(size.Y))...), 8, 2, 0, 0, 1)
	return slices.Concat([]byte(pngStart), chunk("IHDR", head), chunk("IDAT", raw.Bytes()), chunk("IEND", nil))
}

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

// room is the memory the pass gives an image (cmd/static-variants).
const room = 432 << 20

func open(file []byte) (*Image, error) {
	return Open(bytes.NewReader(file), int64(len(file)), room, room)
}

// give has the image be one that may hold n bytes, and noise of its size more.
func (m *Image) give(n int64) { m.limit, m.alone = n, n }

func forms(t testing.TB, file []byte) Forms {
	t.Helper()
	m, err := open(file)
	if err != nil {
		t.Fatal(err)
	}
	f, err := m.Encode(false)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// assertPicture compares a form with the picture it must show, by the average
// of each macroblock, with colors as a browser has them on both sides.
func assertPicture(t *testing.T, form []byte, want image.Image) {
	t.Helper()
	got, _, err := image.Decode(bytes.NewReader(form))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Size() != want.Bounds().Size() {
		t.Fatalf("the form is %v, the image %v", got.Bounds(), want.Bounds())
	}
	sample := onCanvas(got).sample
	if m, ok := got.(*image.YCbCr); ok && string(form[8:12]) != "WEBP" {
		sample = onCanvas(nrgba(m)).sample // in a JPEG's levels
	}
	if err := alike(want.Bounds().Size(), onCanvas(nrgba(want)).sample, sample); err != nil {
		t.Error(err)
	}
}

// onCanvas is m, a decoded image or a WebP's planes, as a canvas shows it.
func onCanvas(m image.Image) *canvas {
	c := newCanvas(m.Bounds().Size())
	c.draw(image.Rectangle{Max: c.size}, m, true)
	return c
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
		toVideo(pixels)
		b, err := (&Image{limit: room}).webp(&planes{YCbCr: *pixels}, 1<<20)
		if err != nil {
			t.Fatalf("%v: %v", ratio, err)
		}
		assertPicture(t, b, photo)
	}
	if _, err := halved(photo); !errors.Is(err, errAsPublished) {
		t.Errorf("a JPEG decoded to RGB: %v, want it left as published", err)
	}
}

// What Render's edge re-encodes too: a PNG of 16 bits a channel comes with 8,
// each rounded, and one in a Mac's Display P3 or with a gamma close to sRGB's
// says so as before.
func TestTheOtherPNGsAreReencoded(t *testing.T) {
	const w, h = 211, 163
	photo, logo := picture(w, h, opaque), picture(w, h, round(w, h))
	deepen := func(dst draw.Image, src *image.NRGBA) image.Image {
		n := 0
		for y := range h {
			for x := range w {
				c := src.NRGBAAt(x, y)
				at := func(v uint8) uint16 { // up to half a level off, either way
					n++
					return uint16(min(max(int(v)*257+n%257-128, 0), 0xffff))
				}
				dst.Set(x, y, color.NRGBA64{at(c.R), at(c.G), at(c.B), uint16(c.A) * 257})
			}
		}
		return dst
	}
	profile := iccp([]byte("a profile of P3"))
	p3, close45 := chunk("cICP", displayP3), chunk("gAMA", gamma(45000))
	for name, tc := range map[string]struct {
		file   []byte
		want   image.Image
		chunks []byte // the PNG goes with
	}{
		"16 bits":                   {pngOf(t, deepen(image.NewRGBA64(photo.Rect), photo)), photo, nil},
		"16 bits and see-through":   {pngOf(t, deepen(image.NewNRGBA64(photo.Rect), logo)), logo, nil},
		"16 bits of gray":           {pngOf(t, deepen(image.NewGray16(photo.Rect), photo)), nil, nil},
		"interlaced":                {interlaced(opaqueRGB(photo)), photo, nil},
		"a Mac's":                   {with(pngOf(t, opaqueRGB(photo)), profile, p3), photo, slices.Concat(profile, p3)},
		"a gamma of close to 2.2":   {with(pngOf(t, opaqueRGB(photo)), close45), photo, close45},
		"a gamma a twentieth less":  {with(pngOf(t, opaqueRGB(photo)), chunk("gAMA", gamma(43183))), photo, chunk("gAMA", gamma(43183))},
		"a gamma a twentieth above": {with(pngOf(t, opaqueRGB(photo)), chunk("gAMA", gamma(47727))), photo, chunk("gAMA", gamma(47727))},
	} {
		t.Run(name, func(t *testing.T) {
			f := forms(t, tc.file)
			own, err := png.Decode(bytes.NewReader(f.Own))
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == nil {
				published, err := png.Decode(bytes.NewReader(tc.file))
				if err != nil {
					t.Fatal(err)
				}
				tc.want = published
				if g, ok := own.(*image.Gray); !ok || g.Pix[0] != 0 {
					t.Errorf("gray became %T", own)
				}
			} else if visible(own) != visible(tc.want) {
				t.Error("the PNG has other pixels")
			}
			assertPicture(t, f.WebP, tc.want)
			if at := len(pngStart) + pngChunkFrame + pngHeaderBytes; !bytes.HasPrefix(f.Own[at:], tc.chunks) || f.Own[24] != 8 {
				t.Errorf("the PNG goes on with %q after a header of %d bits", f.Own[at:at+40], f.Own[24])
			}
			if len(f.Own) >= len(tc.file) || len(f.WebP) >= len(f.Own) {
				t.Errorf("%d bytes got a PNG of %d and a WebP of %d", len(tc.file), len(f.Own), len(f.WebP))
			}
		})
	}
}

// visible is the pixels of m, the same whatever color one has that does not
// show.
func visible(m image.Image) string {
	n := nrgba(m)
	for i := 0; i < len(n.Pix); i += 4 {
		if n.Pix[i+3] == 0 {
			clear(n.Pix[i:][:4])
		}
	}
	return string(n.Pix)
}

// Of what a camera or an editor writes beside a JPEG, both forms keep whom the
// copyright belongs to, as Render's do, and nothing else.
func TestTheCopyrightIsKept(t *testing.T) {
	const owner = "Ansel Example, all rights reserved\x00"
	entry := func(b []byte, tag, kind uint16, n, value uint32) []byte {
		b = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(b, tag), kind)
		return binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(b, n), value)
	}
	const at = 8 + 2 + 3*exifEntry + 4
	written := func(kind uint16, n, from uint32) string {
		b := []byte("Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x03")
		b = entry(b, 0x010f, 2, 6, at)
		b = entry(b, exifOrientation, 3, 1, 1<<16)
		b = entry(b, exifCopyright, kind, n, from)
		return string(append(b, 0, 0, 0, 0)) + "Nikon\x00" + owner
	}
	photo := picture(200, 160, opaque)
	file := jpegOf(t, photo, 95)
	f := forms(t, with(file, segment(0xe1, written(2, uint32(len(owner)), at+6)), segment(0xe2, "ICC_PROFILE\x00\x01\x01profile")))
	for form, b := range map[string][]byte{"JPEG": f.Own, "WebP": f.WebP} {
		if !bytes.Contains(b, []byte(owner)) || bytes.Contains(b, []byte("Nikon")) {
			t.Errorf("the %s does not keep the copyright alone", form)
		}
		assertPicture(t, b, photo)
	}
	own, err := open(f.Own)
	if err != nil || !bytes.Equal(own.header.exif, exifOf([]byte(owner))) || string(own.header.profile) != "profile" {
		t.Errorf("the JPEG reads back with other Exif or another profile (%v)", err)
	}
	if want := append([]byte("EXIF"), binary.LittleEndian.AppendUint32(nil, uint32(len(own.header.exif)))...); f.WebP[20] != hasExif|hasProfile || !bytes.Contains(f.WebP, append(want, own.header.exif...)) {
		t.Errorf("the WebP has no Exif of its own, flags %#x", f.WebP[20])
	}
	for name, exif := range map[string]string{
		"past the end":  written(2, 1000, at+6),
		"a number":      written(3, uint32(len(owner)), at+6),
		"of four bytes": written(2, 4, at+6),
		"of the whole":  strings.Replace(written(2, 65000, 0), "Nikon", strings.Repeat("Nikon", 13000), 1),
	} {
		if f := forms(t, with(file, segment(0xe1, exif))); bytes.Contains(f.Own, []byte("Exif")) || bytes.Contains(f.WebP, []byte("EXIF")) {
			t.Errorf("a copyright %s was kept", name)
		}
	}
}

// An image that would outgrow the memory were it noise is encoded as far as
// what is in it leaves room: a flat one whole, and a picture of noise as its
// own format alone. What is see-through makes no difference.
func TestALargeImageGetsWhatFitsTheMemory(t *testing.T) {
	noise := rand.New(rand.NewPCG(5, 6))
	grain := func(m *image.NRGBA, alpha bool) *image.NRGBA {
		for i := range m.Pix {
			if v := uint8(noise.Uint32()); alpha == (i%4 == 3) {
				m.Pix[i] = v
			}
		}
		return m
	}
	const w, h = 1200, 800
	logo := func() *image.NRGBA { return picture(w, h, round(w, h)) }
	const million = 1_000_000
	for name, tc := range map[string]struct {
		file   []byte
		pixels int64 // as many as there would be, of this image
		webp   bool
	}{
		"a photo":                     {jpegOf(t, picture(w, h, opaque), 95), 15 * million, true},
		"a photo of noise":            {jpegOf(t, grain(picture(w, h, opaque), false), 95), 15 * million, false},
		"a screenshot":                {pngOf(t, opaqueRGB(picture(w, h, opaque))), 15 * million, true},
		"a logo":                      {pngOf(t, logo()), 15 * million, true},
		"a logo of 26 million pixels": {pngOf(t, logo()), 5120 * 5120, true},
		"a logo of 60 million":        {pngOf(t, logo()), 60 * million, false},
		"a logo of noise":             {pngOf(t, grain(logo(), false)), 5120 * 5120, false},
		"a logo seen through mist":    {pngOf(t, grain(logo(), true)), 5120 * 5120, true},
	} {
		m, err := open(tc.file)
		if err != nil {
			t.Fatal(err)
		}
		if m.Memory() >= m.limit {
			t.Errorf("%s is taken alone with room for noise", name)
		}
		m.give(m.pixels()*(room/tc.pixels) + m.size)
		if m.Memory() != m.limit {
			t.Errorf("%s is not taken alone, with %d bytes of %d", name, m.Memory(), m.limit)
		}
		f, err := m.Encode(false)
		if err != nil || (f.WebP != nil) != tc.webp || f.Own == nil {
			t.Errorf("%s got a WebP of %d bytes and its own format in %d (%v), want a WebP: %t", name, len(f.WebP), len(f.Own), err, tc.webp)
		}
		if f.WebP != nil {
			published, _, err := image.Decode(bytes.NewReader(tc.file))
			if err != nil {
				t.Fatal(err)
			}
			assertPicture(t, f.WebP, published)
		}
	}
}

// An image that may need all the memory for images in hand together is taken
// alone, and gets what it holds then. Whatever that leaves no room for, its own
// format stays.
func TestAnImageTakenAloneMayHoldMore(t *testing.T) {
	file := jpegOf(t, picture(1200, 800, opaque), 95)
	m, err := open(file)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := m.decode()
	if err != nil {
		t.Fatal(err)
	}
	need, _ := p.needs()
	need += m.size
	for _, tc := range []struct {
		alone int64
		webp  bool
	}{{need - 1, false}, {need, true}} {
		if m, err = Open(bytes.NewReader(file), m.size, m.decoded(), tc.alone); err != nil {
			t.Fatal(err)
		}
		if m.Memory() != m.decoded() {
			t.Errorf("the image takes %d of %d bytes, want all", m.Memory(), m.decoded())
		}
		if f, err := m.Encode(false); err != nil || (f.WebP != nil) != tc.webp || f.Own == nil {
			t.Errorf("alone with %d bytes of %d it got a WebP of %d and its own format in %d (%v)", tc.alone, need, len(f.WebP), len(f.Own), err)
		}
	}
}

// The smaller file of an image's own format is the same with a WebP and without.
func TestTheWebPCanBeLeftOut(t *testing.T) {
	m := picture(300, 200, round(300, 200))
	for name, file := range map[string][]byte{
		"a PNG": pngOf(t, m), "a JPEG": jpegOf(t, m, 95), "a GIF": gifOf(t, gifs()["a sticker"]),
	} {
		m, err := open(file)
		if err != nil {
			t.Fatal(err)
		}
		f, err := m.Encode(true)
		if err != nil || f.WebP != nil || f.Own == nil || !bytes.Equal(f.Own, forms(t, file).Own) {
			t.Errorf("%s got a WebP of %d bytes and its own format in %d (%v)", name, len(f.WebP), len(f.Own), err)
		}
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
			own, err := open(f.Own)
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
		"half a header":             pngFile[:20],
		"a PNG with no pixels":      pngFile[:33],
		"a JPEG with no pixels":     jpegFile[:200],
		"an animated PNG":           with(pngFile, chunk("acTL", make([]byte, 8))),
		"a PNG in video colors":     with(pngFile, chunk("cICP", []byte{9, 16, 0, 1}), iccp([]byte("profile"))),
		"Display P3 and no profile": with(pngFile, chunk("cICP", displayP3)),
		"a PNG with another gamma":  with(pngFile, chunk("gAMA", gamma(47728))),
		"a PNG with no gamma in it": with(pngFile, chunk("gAMA", nil)),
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
		if _, err := open(file); err == nil {
			t.Errorf("%s was opened", name)
		}
	}
	// What only a decoder would take more memory for than there is.
	for name, tc := range map[string]struct {
		file  []byte
		bytes float64 // a pixel, planes included
	}{
		"a PNG":         {pngFile, 6.5},
		"16 bits":       {pngOf(t, image.NewNRGBA64(photo.Rect)), 10.5},
		"an interlaced": {interlaced(photo), 10.5},
		"a JPEG":        {jpegFile, 3},
		"a full-color":  {with([]byte(jpegStart), segment(0xc0, frame(8, 3)), segment(0xda, "")), 4.5},
		"a progressive": {with([]byte(jpegStart), segment(0xc2, frame(8, 3)), segment(0xda, "")), 16.5},
	} {
		h, err := readHeader(bytes.NewReader(tc.file), int64(len(tc.file)))
		if err != nil || h.decodedBytes != tc.bytes {
			t.Errorf("%s takes %v bytes a pixel (%v), want %v", name, h.decodedBytes, err, tc.bytes)
		}
		need := (&Image{size: int64(len(tc.file)), header: h}).decoded()
		if _, err := Open(bytes.NewReader(tc.file), int64(len(tc.file)), need-1, need-1); !errors.Is(err, errAsPublished) {
			t.Errorf("%s was opened with less memory than it is decoded in (%v)", name, err)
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
	if m, err := open(turned); err == nil && m.header.orientation != 6 {
		t.Error("an orientation behind a fill byte was missed")
	}
	// sRGB's own gamma and primaries, and those beside an sRGB chunk, change
	// nothing.
	for name, file := range map[string][]byte{
		"sRGB's gamma and primaries": with(pngFile, chunk("gAMA", gamma(srgbGamma)), chunk("cHRM", srgbPrimaries)),
		"an sRGB chunk":              with(pngFile, chunk("sRGB", []byte{0}), chunk("gAMA", []byte{0, 1, 0x86, 0xa0})),
	} {
		if _, err := open(file); err != nil {
			t.Errorf("a PNG with %s: %v", name, err)
		}
	}
}

// A file that breaks off is an error and no form.
func TestABrokenImageHasNoForms(t *testing.T) {
	photo := opaqueRGB(picture(200, 160, opaque))
	for name, file := range map[string][]byte{"PNG": pngOf(t, photo), "JPEG": jpegOf(t, photo, 90)} {
		short := file[:len(file)*2/3]
		m, err := open(short)
		if err != nil {
			t.Fatal(err)
		}
		if f, err := m.Encode(false); err == nil || f.WebP != nil || f.Own != nil {
			t.Errorf("two thirds of a %s got forms (%v)", name, err)
		}
	}
}

// What does not show takes the color of what does beside it, so that no other
// color bleeds in, and the picture takes no room for what nobody sees.
func TestAHiddenPixelTakesItsNeighborsColor(t *testing.T) {
	const w, h = 48, 32
	red, green := uint32(0xffd02010), uint32(0x0010ff20) // which does not show
	of := func(shown func(x, y int) bool) *planes {
		return planesOf(image.Pt(w, h), func(y int, px []uint32) {
			for x := range px {
				if px[x] = green; shown(x, y) {
					px[x] = red
				}
			}
		})
	}
	all := of(func(int, int) bool { return true })
	some := of(func(x, y int) bool { return x > 4 && x < 27 && y%5 != 0 })
	if all.alpha != nil || some.alpha == nil || some.alpha[1*w+5] != 255 || some.alpha[1*w+4] != 0 {
		t.Fatal("the transparency is another")
	}
	if !bytes.Equal(all.Y, some.Y) || !bytes.Equal(all.Cb, some.Cb) || !bytes.Equal(all.Cr, some.Cr) {
		t.Error("a hidden pixel brings in a color of its own")
	}
}

// faithful refuses a WebP that is not the image: another size, one macroblock
// of another picture, another transparency, a file no decoder reads, and the
// levels the encoder writes when it takes a JPEG's planes for a video's.
func TestFaithfulRefusesAnotherPicture(t *testing.T) {
	inPlanes := func(m image.Image) *planes { return planesOf(m.Bounds().Size(), rowsOf(m)) }
	encode := func(p *planes) []byte {
		picture, err := lossy(p, nil, webpMethod, false)
		if err != nil {
			t.Fatal(err)
		}
		return stillWebP(p.Rect.Max, picture, nil, nil)
	}
	want := inPlanes(picture(200, 160, opaque))
	if err := faithful(encode(want), want); err != nil {
		t.Fatal(err)
	}
	patched := picture(200, 160, opaque)
	draw.Draw(patched, image.Rect(96, 80, 112, 96), image.NewUniform(color.NRGBA{250, 40, 40, 255}), image.Point{}, draw.Src)
	unscaled, err := jpeg.Decode(bytes.NewReader(jpegOf(t, picture(200, 160, opaque), 95)))
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string][]byte{
		"another size":              encode(inPlanes(picture(200, 161, opaque))),
		"one macroblock":            encode(inPlanes(patched)),
		"another transparency":      encode(inPlanes(picture(200, 160, round(200, 160)))),
		"a cut file":                encode(want)[:900],
		"levels not made a video's": encode(&planes{YCbCr: *unscaled.(*image.YCbCr)}),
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
	m, err := open(file)
	if err != nil {
		t.Fatal(err)
	}
	if f, err := m.Encode(false); err == nil || f.WebP != nil || f.Own != nil {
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
		return errNoForm
	}
	for _, tc := range []struct {
		width, method int
		jpeg          bool
	}{{1920, webpMethod, true}, {1950, largeMethod, true}, {1950, webpMethod, false}} {
		m := &Image{limit: room, alone: room, header: header{planar: tc.jpeg, width: tc.width, height: 1080}}
		if _, err := m.webp(&planes{}, 1); err == nil || method != tc.method {
			t.Errorf("%d by 1080 pixels (JPEG: %t) were encoded with method %d (%v), want %d", tc.width, tc.jpeg, method, err, tc.method)
		}
	}
}

// Memory is no less than what an encode holds at its fullest, on the images
// that take the most: noise, whose encodings are the largest. An image that
// noise of its size leaves no room for holds no more than the room it is given.
// The collector runs each time the heap grows by a tenth, and counts what is in
// use. It also counts all that is allocated while it runs, which on a busy
// machine was a seventh more than Memory, so the test runs in a process whose
// collector stops everything else. Only a process's start can set that.
func TestMemoryCoversTheEncode(t *testing.T) {
	const stopsTheWorld = "GODEBUG=gcstoptheworld=1"
	if !slices.Contains(os.Environ(), stopsTheWorld) {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), stopsTheWorld)
		out, err := cmd.CombinedOutput()
		if t.Logf("%s", out); err != nil {
			t.Fatal(err)
		}
		return
	}
	noise := rand.New(rand.NewPCG(3, 4))
	const side = 1000
	loud := image.NewNRGBA(image.Rect(0, 0, side, side))
	deep := image.NewNRGBA64(loud.Rect)
	for i := range loud.Pix {
		v := noise.Uint32()
		loud.Pix[i], deep.Pix[2*i], deep.Pix[2*i+1] = uint8(v), uint8(v), uint8(v>>8)
	}
	flat := opaqueRGB(loud)
	for i := 3; i < len(flat.Pix); i += 4 {
		flat.Pix[i] = 255
	}
	jpegFile := jpegOf(t, flat, 95)
	loudGIF := &gif.GIF{Config: image.Config{Width: side, Height: side}}
	for range 3 {
		m := image.NewPaletted(flat.Rect, append(color.Palette{color.NRGBA{}}, palette.Plan9[:255]...))
		for i := range m.Pix {
			m.Pix[i] = uint8(noise.Uint32())
		}
		loudGIF.Image, loudGIF.Delay = append(loudGIF.Image, m), append(loudGIF.Delay, 5)
		loudGIF.Disposal = append(loudGIF.Disposal, gif.DisposalPrevious)
	}
	calm, soft := picture(2*side, side, opaque), picture(2*side, side, round(2*side, side))
	plain := image.NewNRGBA(soft.Rect)
	for i := range plain.Pix {
		if plain.Pix[i] = 90; i%4 == 3 {
			plain.Pix[i] = soft.Pix[i]
		}
	}
	var small bytes.Buffer
	if err := png.Encode(&small, plain); err != nil {
		t.Fatal(err)
	}
	// Of a picture the encoder holds the most for grain, at a size that has its
	// buffer just grown, and, for what a JPEG of it weighs, for squares of eight
	// pixels.
	grainy := image.NewRGBA(image.Rect(0, 0, 2400, 1580))
	for i := range grainy.Pix {
		if grainy.Pix[i] = uint8(96 + noise.IntN(48)); i%4 == 3 {
			grainy.Pix[i] = 255
		}
	}
	board := image.NewYCbCr(grainy.Rect, image.YCbCrSubsampleRatio420)
	for _, plane := range []struct {
		pix    []uint8
		stride int
	}{{board.Y, board.YStride}, {board.Cb, board.CStride}, {board.Cr, board.CStride}} {
		for i := range plane.pix {
			plane.pix[i] = uint8(255 * ((i%plane.stride/8 + i/plane.stride/8) % 2))
		}
	}
	const (
		tight  = iota + 1 // given less room than noise would take
		packed            // and less than the encoder takes for the transparency
	)
	for name, tc := range map[string]struct {
		file []byte
		room int
	}{
		"transparent":        {pngOf(t, loud), 0},
		"opaque":             {pngOf(t, flat), 0},
		"16 bits":            {pngOf(t, deep), 0},
		"interlaced":         {interlaced(flat), 0},
		"planar":             {jpegFile, 0},
		"turned":             {with(jpegFile, segment(0xe1, exif(6))), 0},
		"a GIF":              {gifOf(t, loudGIF), 0},
		"a large photo":      {jpegOf(t, calm, 95), tight},
		"a grainy picture":   {pngOf(t, grainy), tight},
		"a large board":      {jpegOf(t, board, 95), tight},
		"a large screenshot": {pngOf(t, opaqueRGB(calm)), tight},
		"a large logo":       {pngOf(t, soft), tight},
		"a larger logo":      {small.Bytes(), packed},
		"a larger photo":     {pngOf(t, soft), packed},
		"a larger mist":      {pngOf(t, loud), packed},
	} {
		t.Run(name, func(t *testing.T) {
			m, err := open(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			if tc.room != 0 {
				p, _, err := m.decode()
				if err != nil {
					t.Fatal(err)
				}
				need, least := int64(0), m.most()
				if whole, beside := p.needs(); tc.room == tight {
					need = whole
				} else {
					need, least = beside+int64(len(packAlpha(p.alpha, p.Rect.Max.X, m.size))), whole+m.size
				}
				if m.give(max(need+m.size, m.decoded())); m.limit >= least {
					t.Fatalf("it needs %d bytes, which is no less than %d", m.limit, least)
				}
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
			f, err := m.Encode(false)
			close(stop)
			<-stopped
			if err != nil || f.WebP == nil {
				t.Fatalf("no WebP (%v)", err)
			}
			t.Logf("%.1f MiB of %.1f", float64(peak)/(1<<20), float64(m.Memory())/(1<<20))
			if peak > m.Memory() {
				t.Errorf("the encode held %d bytes, Memory says %d", peak, m.Memory())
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
// the file, no WebP the Go project's decoder cannot read, and no form of a GIF
// that shows something else to decoders this package does not use.
func FuzzEncode(f *testing.F) {
	small := picture(40, 30, round(40, 30))
	paletted := image.NewPaletted(image.Rect(0, 0, 20, 20), color.Palette{color.NRGBA{}, color.White})
	f.Add(pngOf(f, small))
	f.Add(with(pngOf(f, opaqueRGB(small)), iccp([]byte("profile"))))
	f.Add(pngOf(f, paletted))
	f.Add(with(jpegOf(f, small, 90), segment(0xe1, exif(6)), segment(0xe2, "ICC_PROFILE\x00\x01\x01x")))
	for _, g := range gifs() {
		f.Add(gifOf(f, g))
	}
	f.Fuzz(func(t *testing.T, file []byte) {
		m, err := Open(bytes.NewReader(file), int64(len(file)), 64<<20, 64<<20)
		if err != nil || m.tight() {
			return
		}
		if a := m.animation; a != nil && int64(len(a.frames))*area(a.size) > 1<<20 {
			return // it would take seconds
		}
		forms, err := m.Encode(false)
		if err != nil {
			return
		}
		if a := m.animation; a != nil {
			// Go's decoder reads fewer extensions than a browser, and has a
			// frame that names no disposal take the last one's.
			g, err := gif.DecodeAll(bytes.NewReader(file))
			same := err == nil
			for i := range a.frames {
				same = same && a.frames[i].undo == map[byte]undo{0: undoNone, 1: undoNone, 2: undoClear, 3: undoRestore, 4: undoRestore}[g.Disposal[i]]
			}
			if same {
				assertShows(t, file, forms)
			}
		} else if forms.WebP != nil {
			if _, err := webp.Decode(bytes.NewReader(forms.WebP)); err != nil {
				t.Errorf("the WebP cannot be read: %v", err)
			}
		}
		if len(forms.WebP) >= len(file) || len(forms.Own) >= len(file) {
			t.Errorf("forms of %d and %d bytes for a file of %d", len(forms.WebP), len(forms.Own), len(file))
		}
	})
}
