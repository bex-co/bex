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
	"errors"
	"image"
	"io"
	"math/rand/v2"
	"testing"

	vpxwebp "github.com/gen2brain/vpx/webp"
)

// asDrawn is the transparency a decoder reads of chunk, an ALPH chunk, in a
// WebP of size.
func asDrawn(t testing.TB, size image.Point, chunk []byte) []uint8 {
	t.Helper()
	flat := &planes{YCbCr: *image.NewYCbCr(image.Rectangle{Max: size}, image.YCbCrSubsampleRatio420)}
	picture, err := lossy(flat, nil, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := decodeWebP(stillWebP(size, []webpChunk{{webpTransparency, chunk}, picture[0]}, nil, nil), size)
	if err != nil {
		t.Fatal(err)
	}
	return m.(*image.NYCbCrA).A
}

// transparencies is one of each kind of transparency, of an image w by h.
func transparencies(w, h int) map[string]func(x, y int) uint8 {
	noise := rand.New(rand.NewPCG(7, 8))
	// 24 levels, each as frequent as the two before together, whose codes
	// would be of up to 23 bits.
	rare := func(int, int) uint8 {
		v := uint8(0)
		for v < 23 && noise.Float64() < 0.382 {
			v++
		}
		return 10 * v
	}
	return map[string]func(x, y int) uint8{
		"none to see":      func(int, int) uint8 { return 0 },
		"one pixel":        func(x, y int) uint8 { return uint8(255 * min(1, x+y*w)) },
		"a disc":           round(w, h),
		"a hard edge":      func(x, y int) uint8 { return 255 * (round(w, h)(x, y) / 255) },
		"fading right":     func(x, _ int) uint8 { return uint8(x) },
		"fading down":      func(_, y int) uint8 { return uint8(y) },
		"a slope":          func(x, y int) uint8 { return uint8(3*x + 5*y) },
		"a bump":           func(x, y int) uint8 { return uint8(x * y * 200 / (w * h)) },
		"slanted stripes":  func(x, y int) uint8 { return uint8((x + y) % 7 * 40) },
		"stripes back":     func(x, y int) uint8 { return uint8((x + 6*y) % 7 * 40) },
		"scattered marks":  func(x, y int) uint8 { return uint8((x*x/5 + (y%23)*(x%37)*9) % 251) },
		"noise":            func(int, int) uint8 { return uint8(noise.Uint32()) },
		"two levels":       func(int, int) uint8 { return uint8(noise.IntN(2) * 255) },
		"levels ever rare": rare,
	}
}

// Every transparency is read back to the pixel by a decoder that is not ours,
// at odd sizes and along one edge too, and each way of writing one is the
// shortest for some.
func TestATransparencyIsReadBackToThePixel(t *testing.T) {
	ways := map[byte]string{}
	for _, size := range []image.Point{{1, 1}, {1, 300}, {300, 1}, {2, 5}, {211, 163}, {maxWebPSide, 3}, {640, 400}} {
		for name, at := range transparencies(size.X, size.Y) {
			alpha := make([]uint8, size.X*size.Y)
			for i := range alpha {
				alpha[i] = at(i%size.X, i/size.X)
			}
			published := bytes.Clone(alpha)
			chunk := packAlpha(alpha, size.X, 1<<20)
			if !bytes.Equal(alpha, published) {
				t.Fatalf("%s of %v was written over", name, size)
			}
			if !bytes.Equal(asDrawn(t, size, chunk), alpha) {
				t.Errorf("%s of %v reads back as another", name, size)
			}
			ways[chunk[0]] = name
			if n := int64(len(chunk)); packAlpha(alpha, size.X, n) != nil || len(packAlpha(alpha, size.X, n+1)) != len(chunk) {
				t.Errorf("%s of %v, %d bytes, is not kept just under its limit", name, size, n)
			}
		}
	}
	for by := range byte(4) {
		if ways[alphaCompressed|by<<2] == "" {
			t.Errorf("no transparency is the shortest by guess %d: %v", by, ways)
		}
	}
}

// What repeats far from where it was costs little, as in a sheet of sprites.
func TestARepeatedShapeIsStoredOnce(t *testing.T) {
	const w, h = 512, 256
	noise := rand.New(rand.NewPCG(7, 8))
	shape := make([]uint8, 64*64)
	for i := range shape {
		shape[i] = uint8(noise.Uint32())
	}
	sheet := func(shapes int) []byte {
		alpha := make([]uint8, w*h)
		for n := range shapes {
			for y := range 64 {
				copy(alpha[(n/4*100+y)*w+n%4*130:][:64], shape[64*y:])
			}
		}
		return packAlpha(alpha, w, 1<<20)
	}
	if one, eight := len(sheet(1)), len(sheet(8)); one < len(shape) || eight > one*3/2 {
		t.Errorf("a shape takes %d bytes, and eight of it %d", one, eight)
	}
}

// A code is none of more bits than a decoder reads, shorter for what occurs
// more, and leaves no bits unused, for which a browser refuses an image and the
// Go project's decoder does not.
func TestACodeIsComplete(t *testing.T) {
	noise := rand.New(rand.NewPCG(7, 8))
	for name, count := range map[string]func(s int) int{
		"each once":      func(int) int { return 1 },
		"at random":      func(int) int { return noise.IntN(1000) },
		"few":            func(int) int { return max(0, noise.IntN(40)-36) },
		"ever rarer":     func(s int) int { return 1 << max(0, 40-s) },
		"one":            func(s int) int { return max(0, 1-s) },
		"two, far apart": func(s int) int { return (s % 18) / 17 * (s + 1) },
	} {
		for _, n := range []int{19, distanceSymbols, alphaSymbols} {
			for _, most := range []uint8{7, maxCodeBits} {
				if n > 1<<most {
					continue
				}
				counts := make([]int, n)
				for s := range counts {
					counts[s] = count(s)
				}
				h := huffmanOf(counts, most)
				used := 0 // of 1<<most places
				for s, l := range h.lengths {
					if l > most || !h.only && (l == 0) != (counts[s] == 0) {
						t.Fatalf("%s: %d occurs %d times and has %d bits", name, s, counts[s], l)
					}
					if l == 0 {
						continue
					}
					used += 1 << (most - l)
					for more := range h.lengths {
						if counts[more] > counts[s] && h.lengths[more] > l {
							t.Fatalf("%s: %d occurs more than %d and is longer", name, more, s)
						}
					}
				}
				want := 1 << most
				if h.only {
					want /= 2 // its one bit is not written
				}
				if used != want {
					t.Errorf("%s: the codes of %d symbols fill %d of %d", name, n, used, want)
				}
			}
		}
	}
}

// One pixel of another transparency, by one level, is another picture.
func TestFaithfulComparesEveryPixelsTransparency(t *testing.T) {
	m := picture(200, 160, round(200, 160))
	p := planesOf(m.Rect.Max, rowsOf(m))
	other := bytes.Clone(p.alpha)
	other[83*200+101]--
	for _, tc := range []struct {
		alpha []uint8
		same  bool
	}{{p.alpha, true}, {other, false}} {
		picture, err := lossy(p, packAlpha(tc.alpha, 200, 1<<20), webpMethod, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := faithful(stillWebP(p.Rect.Max, picture, nil, nil), p); (err == nil) != tc.same {
			t.Errorf("the same transparency: %t, but %v", tc.same, err)
		}
	}
}

// The encoder writes a transparency it has the memory for. One too large for
// it has its WebP from packAlpha, and where anything goes wrong with that, the
// image keeps the form it has without.
func TestALargeLogoKeepsItsPNG(t *testing.T) {
	file := pngOf(t, picture(1200, 800, round(1200, 800)))
	defer func(encode func(io.Writer, image.Image, ...vpxwebp.EncodeOptions) error) { encodeWebP = encode }(encodeWebP)
	lossless := 0
	good := func(w io.Writer, m image.Image, o ...vpxwebp.EncodeOptions) error {
		if o[0].Lossless {
			lossless++
		}
		return vpxwebp.Encode(w, m, o...)
	}
	for name, tc := range map[string]struct {
		perPixel  int64 // the memory beside the file
		encode    func(io.Writer, image.Image, ...vpxwebp.EncodeOptions) error
		webp, own bool
		lossless  int
	}{
		"with memory":          {40, good, true, true, 1},
		"without":              {17, good, true, true, 0},
		"an error with memory": {40, func(io.Writer, image.Image, ...vpxwebp.EncodeOptions) error { return errors.New("no") }, false, true, 0},
		"an error":             {17, func(io.Writer, image.Image, ...vpxwebp.EncodeOptions) error { return errors.New("no") }, false, true, 0},
		"a panic":              {17, func(io.Writer, image.Image, ...vpxwebp.EncodeOptions) error { panic("no") }, false, true, 0},
		"a black WebP": {17, func(w io.Writer, m image.Image, o ...vpxwebp.EncodeOptions) error {
			return good(w, image.NewGray(m.Bounds()), o...)
		}, false, true, 0},
		"half the bytes": {17, func(w io.Writer, m image.Image, o ...vpxwebp.EncodeOptions) error {
			return good(&halfWriter{w}, m, o...)
		}, false, true, 0},
	} {
		m, err := open(file)
		if err != nil {
			t.Fatal(err)
		}
		m.give(m.pixels()*tc.perPixel + m.size)
		encodeWebP, lossless = tc.encode, 0
		f, err := m.Encode(false)
		if err != nil || (f.WebP != nil) != tc.webp || (f.Own != nil) != tc.own || lossless != tc.lossless {
			t.Errorf("%s: forms of %d and %d bytes (%v), %d of the encoder's lossless images", name, len(f.WebP), len(f.Own), err, lossless)
		}
	}
}

// halfWriter drops the second half of what it is given.
type halfWriter struct{ io.Writer }

func (w *halfWriter) Write(b []byte) (int, error) {
	_, err := w.Writer.Write(b[:len(b)/2])
	return len(b), err
}

// Whatever the transparency, packAlpha returns, and what it writes reads back
// to the pixel.
func FuzzPackAlpha(f *testing.F) {
	for _, size := range []image.Point{{1, 1}, {40, 30}, {300, 2}} {
		for _, at := range transparencies(size.X, size.Y) {
			alpha := make([]uint8, size.X*size.Y)
			for i := range alpha {
				alpha[i] = at(i%size.X, i/size.X)
			}
			f.Add(alpha, size.X)
		}
	}
	f.Fuzz(func(t *testing.T, alpha []byte, width int) {
		if width < 1 || width > maxWebPSide || len(alpha) < width || len(alpha)/width > maxWebPSide {
			return
		}
		alpha = alpha[:len(alpha)/width*width]
		if !bytes.Equal(asDrawn(t, image.Pt(width, len(alpha)/width), packAlpha(alpha, width, 1<<30)), alpha) {
			t.Error("it reads back as another")
		}
	})
}
