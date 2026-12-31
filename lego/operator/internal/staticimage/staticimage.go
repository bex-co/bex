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

// Package staticimage re-encodes a static site's PNG and JPEG images smaller,
// as the edge in front of Render's static sites does (w8-routine/m1002,
// docs/ADR029-static-sites.md § Images): to WebP, and in their own format.
//
// The images are tenant input. Every decoder here is Go's own or bex's, and
// none allocates for an image before Open has read its header and Memory has
// said what it will take. The WebP encoder (github.com/gen2brain/vpx) sees
// only pixels decoded here, and what it writes is read back by another
// decoder before anyone is sent it (faithful). The package bounds neither time
// nor the images in hand at once: its caller does (cmd/static-variants).
package staticimage

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"slices"

	vpxwebp "github.com/gen2brain/vpx/webp"
)

const (
	// webpQuality and webpMethod give Render's WebP: over seven images its
	// edge's (libwebp at quality 85) weigh 1.04 times these at the same
	// signal-to-noise ratio, as this encoder's scale runs higher.
	webpQuality = 80
	webpMethod  = 4
	// A JPEG of more than largePixels, just over a 1920 by 1080 screen's,
	// takes a third of the time with largeMethod, and comes out about a tenth
	// larger. A screenshot would by a third.
	largePixels = 2 << 20
	largeMethod = 2
	// jpegQuality is the one Render's edge names (cf-bgj: imgq:85).
	jpegQuality = 85
	// maxWebPSide is the longest side a WebP can have.
	maxWebPSide = 1<<14 - 1
)

// What an image takes in memory while it is encoded, in bytes a pixel, decoded
// pixels and encoder state included. It is what noise takes
// (TestMemoryCoversTheEncode); a photo takes about a third.
const (
	planarBytes      = 37 // a JPEG in color, whose planes the encoder takes
	opaqueBytes      = 52
	transparentBytes = 100 // its transparency is a second, lossless image
)

// errAsPublished is why an image is left as published: Render's edge might
// re-encode it, this package does not.
var errAsPublished = errors.New("staticimage: served as published")

// Image is an image whose header has been read and none of whose pixels have.
type Image struct {
	src    io.ReaderAt
	size   int64
	header header
}

// Forms are the encodings of an image that are worth storing, nil for one
// that is not smaller than what it would be sent in place of: the published
// file, and for WebP the image's own format too.
type Forms struct {
	WebP []byte
	Own  []byte
}

// Open reads the header of the PNG or JPEG of size bytes in src. It refuses an
// image it could not re-encode as a browser draws it: an animated one, one of
// more than 8 bits a channel, a CMYK one, or one whose colors a profile it
// does not carry over defines.
func Open(src io.ReaderAt, size int64) (*Image, error) {
	h, err := readHeader(src, size)
	if err != nil {
		return nil, err
	}
	if h.width <= 0 || h.height <= 0 || h.width > maxWebPSide || h.height > maxWebPSide {
		return nil, asPublished("%d x %d pixels", h.width, h.height)
	}
	// The decoder allocates by its own reading of the header, so Memory holds
	// only where that is this one.
	readConfig := png.DecodeConfig
	if h.jpeg {
		readConfig = jpeg.DecodeConfig
	}
	config, err := readConfig(io.NewSectionReader(src, 0, size))
	if err != nil {
		return nil, err
	}
	if config.Width != h.width || config.Height != h.height {
		return nil, asPublished("%d x %d pixels, or %d x %d", h.width, h.height, config.Width, config.Height)
	}
	return &Image{src: src, size: size, header: h}, nil
}

// Memory is the most Encode holds for the image, in bytes.
func (m *Image) Memory() int64 {
	per := int64(opaqueBytes)
	switch {
	case m.header.transparent:
		per = transparentBytes
	case m.header.planar:
		per = planarBytes
	}
	return int64(m.header.width) * int64(m.header.height) * per
}

// Encode decodes the image and returns the forms of it worth storing.
func (m *Image) Encode() (Forms, error) {
	decode := png.Decode
	if m.header.jpeg {
		decode = jpeg.Decode
	}
	pixels, err := decode(io.NewSectionReader(m.src, 0, m.size))
	if err != nil {
		return Forms{}, err
	}
	if m.header.planar {
		if pixels, err = halved(pixels); err != nil {
			return Forms{}, err
		}
	}
	pixels = m.header.orientation.apply(pixels)
	forms := Forms{Own: m.own(pixels)}
	limit := m.size
	if forms.Own != nil {
		limit = int64(len(forms.Own))
	}
	if forms.WebP, err = m.webp(pixels, limit); err != nil {
		return Forms{}, err
	}
	return forms, nil
}

// own is pixels in the image's own format, or nil when that is not smaller
// than the published file.
func (m *Image) own(pixels image.Image) []byte {
	out := &smaller{limit: m.size - int64(len(m.header.ownProfile))}
	var err error
	if m.header.jpeg {
		err = jpeg.Encode(out, pixels, &jpeg.Options{Quality: jpegQuality})
	} else {
		err = png.Encode(out, pixels)
	}
	if err != nil {
		return nil
	}
	// The color profile goes where its format has it: after a JPEG's first
	// marker, after a PNG's first chunk.
	at := len(jpegStart)
	if !m.header.jpeg {
		at = len(pngStart) + pngChunkFrame + pngHeaderBytes
	}
	file := out.b.Bytes()
	return slices.Concat(file[:at], m.header.ownProfile, file[at:])
}

// encodeWebP is a variable for the tests, which have it go wrong.
var encodeWebP = vpxwebp.Encode

// webp is pixels as a lossy WebP, or nil when that is not smaller than limit.
// It overwrites the pixels of a planar image.
func (m *Image) webp(pixels image.Image, limit int64) ([]byte, error) {
	pixels = videoRange(pixels)
	size := pixels.Bounds().Size()
	// One thread: a panic in one the encoder starts could not be recovered.
	options := vpxwebp.EncodeOptions{Quality: webpQuality, Method: webpMethod, Threads: 1}
	if m.header.planar && size.X*size.Y > largePixels {
		options.Method = largeMethod
	}
	var out bytes.Buffer
	if err := encodeWebP(&out, pixels, options); err != nil {
		return nil, err
	}
	file := withProfile(out.Bytes(), m.header.profile, size)
	if int64(len(file)) >= limit {
		return nil, nil
	}
	if err := faithful(out.Bytes(), pixels); err != nil {
		return nil, err
	}
	return file, nil
}

// halved is pixels, a color JPEG's, with one color sample for two by two
// pixels, 4:2:0, as both encoders store them whatever they are given.
func halved(pixels image.Image) (image.Image, error) {
	src, ok := pixels.(*image.YCbCr)
	if !ok {
		return nil, asPublished("a JPEG that is not in YCbCr")
	}
	if src.SubsampleRatio == image.YCbCrSubsampleRatio420 {
		return src, nil
	}
	size := src.Rect.Size()
	dst := image.NewYCbCr(src.Rect, image.YCbCrSubsampleRatio420)
	for y := range size.Y {
		copy(dst.Y[y*dst.YStride:][:size.X], src.Y[y*src.YStride:])
	}
	for y := 0; y < size.Y; y += 2 {
		row, below := src.COffset(0, y), src.COffset(0, min(y+1, size.Y-1))
		for x := 0; x < size.X; x += 2 {
			left, right := src.COffset(x, 0), src.COffset(min(x+1, size.X-1), 0)
			at := dst.COffset(x, y)
			for _, plane := range [][2][]uint8{{dst.Cb, src.Cb}, {dst.Cr, src.Cr}} {
				to, from := plane[0], plane[1]
				to[at] = uint8((int(from[row+left]) + int(from[row+right]) + int(from[below+left]) + int(from[below+right]) + 2) / 4)
			}
		}
	}
	return dst, nil
}

// videoRange is pixels as the WebP encoder reads them. It takes a JPEG's
// planes for a video's, whose levels run from 16 to 235 (240 for color), where
// a JPEG's run from 0 to 255: they are scaled in place, or the picture would
// come out with its contrast stretched. Any other image it converts itself, but
// reads a palette's pixels one call at a time.
func videoRange(pixels image.Image) image.Image {
	switch src := pixels.(type) {
	case *image.YCbCr:
		rescale(src.Y, &videoLuma)
		rescale(src.Cb, &videoChroma)
		rescale(src.Cr, &videoChroma)
	case *image.Paletted:
		var palette [256][4]uint8
		for i, c := range src.Palette {
			n := color.NRGBAModel.Convert(c).(color.NRGBA)
			palette[i] = [4]uint8{n.R, n.G, n.B, n.A}
		}
		dst := image.NewNRGBA(src.Rect)
		for i, v := range src.Pix {
			copy(dst.Pix[4*i:], palette[v][:])
		}
		return dst
	}
	return pixels
}

// videoLuma and videoChroma are a video's levels for a JPEG's.
var videoLuma, videoChroma = func() (luma, chroma [256]uint8) {
	for v := range 256 {
		luma[v] = uint8(16 + (v*219+127)/255)
		chroma[v] = uint8(16 + (v*224+127)/255)
	}
	return luma, chroma
}()

func rescale(plane []uint8, levels *[256]uint8) {
	for i, v := range plane {
		plane[i] = levels[v]
	}
}

// errNotSmaller ends an encode whose output has reached its limit.
var errNotSmaller = errors.New("staticimage: not smaller")

// smaller collects an encode's output for as long as it is under limit.
type smaller struct {
	b     bytes.Buffer
	limit int64
}

func (s *smaller) Write(p []byte) (int, error) {
	if int64(s.b.Len()+len(p)) >= s.limit {
		return 0, errNotSmaller
	}
	return s.b.Write(p)
}
