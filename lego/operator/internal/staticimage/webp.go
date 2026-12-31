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
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"

	"golang.org/x/image/webp"
)

// withProfile is the WebP file of an image of size with the ICC profile
// added, or file itself for none. The encoder writes no profile, and a WebP
// that has one is an extended file: its first chunk, VP8X, says so, and the
// profile is the second.
func withProfile(file, profile []byte, size image.Point) []byte {
	if len(profile) == 0 {
		return file
	}
	const riff, chunk, extended = 12, 8, 10
	const hasProfile = 0x20
	rest, flags := file[riff:], byte(hasProfile)
	if string(rest[:4]) == "VP8X" { // the image is transparent
		flags |= rest[chunk]
		rest = rest[chunk+extended:]
	}
	out := make([]byte, 0, len(file)+2*chunk+extended+len(profile)+1)
	out = append(out, file[:riff]...)
	out = append(out, "VP8X\x0a\x00\x00\x00"...)
	out = append(out, flags, 0, 0, 0)
	for _, side := range []int{size.X - 1, size.Y - 1} {
		out = append(out, byte(side), byte(side>>8), byte(side>>16))
	}
	out = append(out, "ICCP"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(profile)))
	out = append(out, profile...)
	if len(profile)%2 == 1 {
		out = append(out, 0)
	}
	out = append(out, rest...)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-chunk))
	return out
}

// How far a macroblock of a WebP may be from the image it was made of, in
// levels of its average, before faithful refuses it: three times the most
// quality 80 did to photos, screenshots, logos, noise and one-pixel stripes of
// opposite colors, and less than a picture's levels read in the wrong range.
const (
	maxLumaDrift   = 12
	maxChromaDrift = 30
)

// faithful reads file, a WebP made of pixels as videoRange left them, with
// the Go project's decoder, and reports a file that is not that image: one it
// cannot read, of another size, or with a macroblock whose average brightness,
// color or transparency has drifted. The encoder is young, and no visitor may
// be sent what only it takes for an image. Each macroblock is read at 16 of
// its 64 blocks of two by two pixels.
func faithful(file []byte, pixels image.Image) error {
	decoded, err := webp.Decode(bytes.NewReader(file))
	if err != nil {
		return fmt.Errorf("staticimage: the WebP written cannot be read: %w", err)
	}
	size := pixels.Bounds().Size()
	if got := decoded.Bounds().Size(); got != size {
		return fmt.Errorf("staticimage: the WebP written is %v, the image %v", got, size)
	}
	want, got := sampler(pixels), sampler(decoded)
	for top := 0; top < size.Y; top += 16 {
		for left := 0; left < size.X; left += 16 {
			var drift [3]float64
			n := 0.0
			for y := top; y < min(top+16, size.Y); y += 4 {
				for x := left; x < min(left+16, size.X); x += 4 {
					w, g := want(x, y), got(x, y)
					if math.Abs(w.alpha-g.alpha) > 1 {
						return fmt.Errorf("staticimage: the WebP written has another transparency at %d, %d", x, y)
					}
					if w.hidden {
						continue // a pixel that does not show may take any color
					}
					for i := range drift {
						drift[i] += g.level[i] - w.level[i]
					}
					n++
				}
			}
			if n > 0 && (math.Abs(drift[0]/n) > maxLumaDrift || math.Abs(drift[1]/n) > maxChromaDrift || math.Abs(drift[2]/n) > maxChromaDrift) {
				return fmt.Errorf("staticimage: the WebP written is not the image at %d, %d", left, top)
			}
		}
	}
	return nil
}

// sample is two by two pixels: their average brightness and two colors, in a
// video's levels (videoRange), their average transparency, and whether any
// does not show at all.
type sample struct {
	level  [3]float64
	alpha  float64
	hidden bool
}

// sampler reads pixels, a decoded WebP's or videoRange's, two by two. The
// planes of either are 4:2:0 and in a video's levels.
func sampler(pixels image.Image) func(x, y int) sample {
	planes, alpha := (*image.YCbCr)(nil), (*image.NYCbCrA)(nil)
	switch src := pixels.(type) {
	case *image.NYCbCrA:
		planes, alpha = &src.YCbCr, src
	case *image.YCbCr:
		planes = src
	}
	bounds := pixels.Bounds()
	four := func(x, y int, add func(x, y int)) {
		for dy := range 2 {
			for dx := range 2 {
				add(min(x+dx, bounds.Max.X-1), min(y+dy, bounds.Max.Y-1))
			}
		}
	}
	if planes != nil {
		return func(x, y int) sample {
			at := planes.COffset(x, y)
			s := sample{level: [3]float64{0, float64(planes.Cb[at]), float64(planes.Cr[at])}, alpha: 255}
			if alpha != nil {
				s.alpha = 0
			}
			four(x, y, func(x, y int) {
				s.level[0] += float64(planes.Y[planes.YOffset(x, y)]) / 4
				if alpha != nil {
					s.alpha += float64(alpha.A[alpha.AOffset(x, y)]) / 4
				}
			})
			return s
		}
	}
	at := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(pixels.At(x, y)).(color.NRGBA) }
	if src, ok := pixels.(*image.NRGBA); ok {
		at = src.NRGBAAt
	}
	return func(x, y int) sample {
		var r, g, b, a float64
		hidden := false
		four(x, y, func(x, y int) {
			c := at(x, y)
			r, g, b, a = r+float64(c.R)/4, g+float64(c.G)/4, b+float64(c.B)/4, a+float64(c.A)/4
			hidden = hidden || c.A == 0
		})
		// BT.601's, as WebP has them.
		return sample{alpha: a, hidden: hidden, level: [3]float64{
			16 + 0.257*r + 0.504*g + 0.098*b,
			128 - 0.148*r - 0.291*g + 0.439*b,
			128 + 0.439*r - 0.368*g - 0.071*b,
		}}
	}
}
