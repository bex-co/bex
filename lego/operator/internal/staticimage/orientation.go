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

import "image"

// orientation is an Exif orientation: how a camera held the picture it wrote,
// which a browser undoes as it draws it. The encoders write none, so the
// pixels are turned instead.
type orientation uint16

const (
	upright        orientation = 1
	maxOrientation orientation = 8
)

// apply is pixels, a JPEG's, turned as a browser draws them.
func (o orientation) apply(pixels image.Image) image.Image {
	if o == upright {
		return pixels
	}
	size := pixels.Bounds().Size()
	if o.swaps() {
		size.X, size.Y = size.Y, size.X
	}
	turned := image.Rectangle{Max: size}
	switch src := pixels.(type) {
	case *image.Gray:
		dst := image.NewGray(turned)
		o.turn(dst.Pix, size, src.Pix, src.Stride)
		return dst
	case *image.YCbCr:
		dst := image.NewYCbCr(turned, image.YCbCrSubsampleRatio420)
		o.turn(dst.Y, size, src.Y, src.YStride)
		half := image.Pt((size.X+1)/2, (size.Y+1)/2)
		o.turn(dst.Cb, half, src.Cb, src.CStride)
		o.turn(dst.Cr, half, src.Cr, src.CStride)
		return dst
	}
	return pixels
}

// swaps reports whether a turned picture's width was its height.
func (o orientation) swaps() bool { return o >= 5 }

// turn writes the turned plane dst, of size with no space between its rows,
// from src, whose rows are stride apart. In the turned plane, x runs backward
// in 2, 3, 6 and 7, and y in 3, 4, 7 and 8.
func (o orientation) turn(dst []uint8, size image.Point, src []uint8, stride int) {
	backX := o == 2 || o == 3 || o == 6 || o == 7
	backY := o == 3 || o == 4 || o == 7 || o == 8
	for y := range size.Y {
		row := dst[y*size.X:][:size.X]
		for x := range row {
			sx, sy := x, y
			if backX {
				sx = size.X - 1 - x
			}
			if backY {
				sy = size.Y - 1 - y
			}
			if o.swaps() {
				sx, sy = sy, sx
			}
			row[x] = src[sy*stride+sx]
		}
	}
}
