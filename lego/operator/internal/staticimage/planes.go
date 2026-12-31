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
	"image"
	"image/color"
)

// planes is an image as a lossy WebP holds it: its brightness, one sample of
// two colors for two by two pixels, all in a video's levels, which run from 16
// to 235 (240 for color), and its transparency, nil for none.
type planes struct {
	image.YCbCr
	alpha []uint8 // a row is as long as the image is wide
}

// rows writes row y of an image to px, each pixel as 0xaarrggbb.
type rows func(y int, px []uint32)

// planesOf is an image of size in planes. A pixel that does not show gets the
// color of those around it that do, which takes the fewest bytes.
func planesOf(size image.Point, read rows) *planes {
	p := &planes{YCbCr: *image.NewYCbCr(image.Rectangle{Max: size}, image.YCbCrSubsampleRatio420)}
	pair := [2][]uint32{make([]uint32, size.X), make([]uint32, size.X)}
	for top := 0; top < size.Y; top += 2 {
		read(top, pair[0])
		if top+1 < size.Y {
			read(top+1, pair[1])
		} else {
			copy(pair[1], pair[0])
		}
		for i, px := range pair {
			y := top + i
			if y == size.Y {
				break
			}
			luma := p.Y[y*p.YStride:][:size.X]
			for x, c := range px {
				if c < 0xff<<24 && p.alpha == nil {
					p.alpha = opaqueUpTo(size, y*size.X+x)
				}
				if p.alpha != nil {
					p.alpha[y*size.X+x] = uint8(c >> 24)
				}
				// BT.601's weights, in 65536ths.
				luma[x] = uint8((16839*(c>>16&0xff) + 33059*(c>>8&0xff) + 6420*(c&0xff) + 16<<16 + 1<<15) >> 16)
			}
		}
		at := top / 2 * p.CStride
		for x := 0; x < size.X; x += 2 {
			var r, g, b, n int
			right := min(x+1, size.X-1)
			for _, c := range [4]uint32{pair[0][x], pair[0][right], pair[1][x], pair[1][right]} {
				if c>>24 != 0 {
					r, g, b, n = r+int(c>>16&0xff), g+int(c>>8&0xff), b+int(c&0xff), n+1
				}
			}
			if n > 0 {
				p.Cb[at+x/2] = uint8(((-9719*r-19081*g+28800*b)/n+1<<15)>>16 + 128)
				p.Cr[at+x/2] = uint8(((28800*r-24116*g-4684*b)/n+1<<15)>>16 + 128)
			}
		}
	}
	if p.alpha != nil {
		p.fillHidden()
	}
	return p
}

// fillHidden gives the samples that do not show the average of those in their
// macroblock that do, or of the last macroblock that had any.
func (p *planes) fillHidden() {
	size := p.Rect.Max
	last := [3]uint8{16, 128, 128}
	for top := 0; top < size.Y; top += 16 {
		for left := 0; left < size.X; left += 16 {
			for i, plane := range [3][]uint8{p.Y, p.Cb, p.Cr} {
				step, stride := 1, p.YStride
				if i > 0 {
					step, stride = 2, p.CStride
				}
				each := func(do func(at int, shown bool)) {
					for y := top; y < min(top+16, size.Y); y += step {
						for x := left; x < min(left+16, size.X); x += step {
							do(y/step*stride+x/step, p.shows(x, y, step))
						}
					}
				}
				sum, n := 0, 0
				each(func(at int, shown bool) {
					if shown {
						sum, n = sum+int(plane[at]), n+1
					}
				})
				if n > 0 {
					last[i] = uint8(sum / n)
				}
				each(func(at int, shown bool) {
					if !shown {
						plane[at] = last[i]
					}
				})
			}
		}
	}
}

// shows reports whether any of the step by step pixels at x, y does.
func (p *planes) shows(x, y, step int) bool {
	size := p.Rect.Max
	for dy := range step {
		for dx := range step {
			if p.alpha[min(y+dy, size.Y-1)*size.X+min(x+dx, size.X-1)] != 0 {
				return true
			}
		}
	}
	return false
}

// opaqueUpTo is the transparency of an image whose first n pixels have none.
func opaqueUpTo(size image.Point, n int) []uint8 {
	alpha := make([]uint8, size.X*size.Y)
	for i := range alpha[:n] {
		alpha[i] = 255
	}
	return alpha
}

// rowsOf reads what Go's PNG decoder returns for 8 bits a channel, its JPEG
// decoder for a gray image and its WebP decoder for any.
func rowsOf(m image.Image) rows {
	b := m.Bounds()
	four := func(pix []uint8, stride int) rows {
		return func(y int, px []uint32) {
			row := pix[y*stride:][:4*len(px)]
			for x := range px {
				c := row[4*x:][:4]
				px[x] = uint32(c[3])<<24 | uint32(c[0])<<16 | uint32(c[1])<<8 | uint32(c[2])
			}
		}
	}
	switch m := m.(type) {
	case *image.NRGBA:
		return four(m.Pix, m.Stride)
	case *image.RGBA: // with no transparency: that is an NRGBA
		return four(m.Pix, m.Stride)
	case *image.Paletted:
		colors := packed(m.Palette)
		return func(y int, px []uint32) {
			for x, v := range m.Pix[y*m.Stride:][:len(px)] {
				px[x] = colors[v]
			}
		}
	case *image.Gray:
		return func(y int, px []uint32) {
			for x, v := range m.Pix[y*m.Stride:][:len(px)] {
				px[x] = 0xff<<24 | uint32(v)*0x010101
			}
		}
	case *image.YCbCr:
		return videoRows(m, nil)
	case *image.NYCbCrA:
		return videoRows(&m.YCbCr, m.A)
	}
	return func(y int, px []uint32) {
		for x := range px {
			px[x] = pack(color.NRGBAModel.Convert(m.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
}

// videoRows reads planes in a video's levels, as a WebP has them.
func videoRows(m *image.YCbCr, alpha []uint8) rows {
	level := func(v int) uint32 { return uint32(min(max(v>>16, 0), 255)) }
	return func(y int, px []uint32) {
		for x := range px {
			at := m.COffset(x, y)
			luma, cb, cr := 76309*(int(m.Y[y*m.YStride+x])-16)+1<<15, int(m.Cb[at])-128, int(m.Cr[at])-128
			a := uint32(255)
			if alpha != nil {
				a = uint32(alpha[y*len(px)+x])
			}
			px[x] = a<<24 | level(luma+104597*cr)<<16 | level(luma-25674*cb-53278*cr)<<8 | level(luma+132201*cb)
		}
	}
}
