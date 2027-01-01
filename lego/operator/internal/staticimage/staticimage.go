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

// Package staticimage re-encodes a static site's PNG, JPEG and GIF images
// smaller, as the edge in front of Render's static sites does (w8-routine/m1002,
// w8-routine/m1005, docs/ADR029-static-sites.md § Images): to WebP, and in
// their own format.
//
// The images are tenant input. Every decoder here is Go's own or bex's, and
// none allocates for an image before Open has read its header, or all blocks of
// a GIF, and Memory has said what it will take. The WebP encoder
// (github.com/gen2brain/vpx) sees only pixels decoded here. What it writes, and
// the transparencies and animations written here, are read back by another
// decoder before anyone is sent them (faithful, animation.shows). The package
// bounds neither the time nor the images in hand at once: its caller does
// (cmd/static-variants).
package staticimage

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"slices"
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
	// quickPixels is what an animation's frames may have together, each as
	// large as the canvas, to take well under a second.
	quickPixels = 1 << 20
	// maxWebPSide is the longest side a WebP can have.
	maxWebPSide = 1<<14 - 1
)

// What an image takes in memory while it is encoded, in bytes a pixel, decoded
// pixels and encoder state included. It is what noise takes
// (TestMemoryCoversTheEncode); a photo takes about a third.
const (
	planarBytes      = 37 // a JPEG in color
	opaqueBytes      = 42
	transparentBytes = 96 // its transparency is a second, lossless image
	// fixedBytes is what an encode takes whatever the size.
	fixedBytes = 4 << 20
	// canvasBytes is of an animation's canvas, beside the frame in hand.
	canvasBytes = 24
)

// errAsPublished is why an image is left as published: Render's edge might
// re-encode it, this package does not.
var errAsPublished = errors.New("staticimage: served as published")

// Image is an image whose header has been read and none of whose pixels have.
type Image struct {
	src  io.ReaderAt
	size int64
	// limit is the memory it may take beside other images, and alone, which is
	// no less, what it may take with no other in hand.
	limit, alone int64
	// header is a still's, and animation a GIF's.
	header    header
	animation *animation
}

// Forms are the encodings of an image that are worth storing, nil for one
// that is not smaller than what it would be sent in place of: the published
// file, and for WebP the image's own format too.
type Forms struct {
	WebP []byte
	Own  []byte
}

// Open reads what the PNG, the JPEG or the GIF of size bytes in src says of
// itself. It refuses an image it could not re-encode as a browser draws it, and
// one that takes too much memory only to be decoded: a GIF over limit bytes, a
// still over alone. A still that may need over limit gets alone, as it is the
// only image in hand (Memory).
func Open(src io.ReaderAt, size, limit, alone int64) (*Image, error) {
	m := &Image{src: src, size: size, limit: limit, alone: alone}
	start := make([]byte, len(gifStart))
	if _, err := io.ReadFull(io.NewSectionReader(src, 0, size), start); err != nil {
		return nil, err
	}
	var err error
	if s := string(start); s == gifStart || s == gifOlderStart {
		if m.animation, err = readGIF(src, size); err != nil {
			return nil, err
		}
		if m.animation.canvases()+2*size > limit {
			return nil, asPublished("a GIF of %v pixels", m.animation.size)
		}
		return m, nil
	}
	if m.header, err = readHeader(src, size); err != nil {
		return nil, err
	}
	h := &m.header
	if h.width <= 0 || h.height <= 0 || h.width > maxWebPSide || h.height > maxWebPSide || m.decoded() > alone {
		return nil, asPublished("%d x %d pixels", h.width, h.height)
	}
	// The decoder allocates by its own reading of the header, so the memory is
	// as said only where that is this one.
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
	return m, nil
}

// most is what the image may take at most, were it noise.
func (m *Image) most() int64 {
	if a := m.animation; a != nil {
		return a.canvases() + area(a.size)*transparentBytes + 2*m.size
	}
	per := int64(opaqueBytes)
	switch {
	case m.header.transparent:
		per = transparentBytes
	case m.header.planar:
		per = planarBytes
	}
	return max(m.pixels()*per, m.decoded())
}

func (m *Image) pixels() int64 { return area(image.Pt(m.header.width, m.header.height)) }

func area(size image.Point) int64 { return int64(size.X) * int64(size.Y) }

// decoded is what the image takes until it is in planes and in its own format,
// whose file grows by being copied.
func (m *Image) decoded() int64 {
	return int64(m.header.decodedBytes*float64(m.pixels())) + 3*m.size
}

// Memory is the share of Open's limit the image takes while it is encoded, in
// bytes: what noise of its size holds, or all of it where that is less. One that
// takes all of it may hold as much as Open's alone.
func (m *Image) Memory() int64 { return min(m.most(), m.limit) }

// Slow reports whether the image is one to take when no deploy waits for it: it
// may need all the memory, or its frames have over quickPixels.
func (m *Image) Slow() bool {
	a := m.animation
	return m.tight() || a != nil && int64(len(a.frames))*area(a.size) > quickPixels
}

// tight reports whether the image would not fit its limit were it noise.
func (m *Image) tight() bool { return m.most() > m.limit }

// Encode decodes the image and returns the forms of it worth storing. With
// ownOnly it leaves out the WebP, which takes the most memory.
func (m *Image) Encode(ownOnly bool) (Forms, error) {
	if m.animation != nil {
		return m.encodeGIF(ownOnly)
	}
	p, own, err := m.decode()
	if err != nil || ownOnly {
		return Forms{Own: own}, err
	}
	limit := m.size
	if own != nil {
		limit = int64(len(own))
	}
	webp, err := m.webp(p, limit)
	if err != nil {
		return Forms{}, err
	}
	return Forms{WebP: webp, Own: own}, nil
}

// decode is the pixels of a still as a browser draws them, in planes, and the
// image in its own format, or nil when that is not smaller than the published
// file.
func (m *Image) decode() (*planes, []byte, error) {
	file := io.NewSectionReader(m.src, 0, m.size)
	if !m.header.jpeg {
		pixels, err := png.Decode(file)
		if err != nil {
			return nil, nil, err
		}
		pixels = eightBits(pixels)
		return planesOf(pixels.Bounds().Size(), rowsOf(pixels)), m.own(pixels), nil
	}
	pixels, err := jpeg.Decode(file)
	if err != nil {
		return nil, nil, err
	}
	if !m.header.planar {
		pixels = m.header.orientation.apply(pixels)
		return planesOf(pixels.Bounds().Size(), rowsOf(pixels)), m.own(pixels), nil
	}
	half, err := halved(pixels)
	if err != nil {
		return nil, nil, err
	}
	half = m.header.orientation.apply(half).(*image.YCbCr)
	own := m.own(half)
	toVideo(half)
	return &planes{YCbCr: *half}, own, nil
}

// own is pixels in the image's own format, or nil when that is not smaller
// than the published file.
func (m *Image) own(pixels image.Image) []byte {
	out := &smaller{limit: m.size - int64(len(m.header.ownExtra))}
	var err error
	if m.header.jpeg {
		err = jpeg.Encode(out, pixels, &jpeg.Options{Quality: jpegQuality})
	} else {
		err = png.Encode(out, pixels)
	}
	if err != nil {
		return nil
	}
	// What it says beside its pixels goes where its format has it: after a
	// JPEG's first marker, after a PNG's first chunk.
	at := len(jpegStart)
	if !m.header.jpeg {
		at = len(pngStart) + pngChunkFrame + pngHeaderBytes
	}
	file := slices.Concat(out.b.Bytes()[:at], m.header.ownExtra, out.b.Bytes()[at:])
	// Go wrote the rest: what was added has to leave a file it can be read
	// from.
	if _, err := Open(bytes.NewReader(file), int64(len(file)), math.MaxInt64, math.MaxInt64); err != nil {
		return nil
	}
	return file
}

// webp is p as a lossy WebP, or nil when that is not smaller than limit, or
// takes more memory than there is.
func (m *Image) webp(p *planes, limit int64) (file []byte, err error) {
	method := webpMethod
	if m.header.planar && m.pixels() > largePixels {
		method = largeMethod
	}
	tight := m.tight()
	var alpha []byte
	if tight {
		// Whatever goes wrong with a WebP this large, the image in its own
		// format stays.
		defer func() {
			if recover() != nil || err != nil {
				file, err = nil, nil
			}
		}()
		room := m.alone - m.size // beside the image in its own format
		if whole, packed := p.needs(); whole > room {
			if packed > room {
				return nil, nil
			}
			if alpha = packAlpha(p.alpha, p.Rect.Max.X, min(limit, room-packed+1)); alpha == nil {
				return nil, nil
			}
		}
	}
	picture, err := lossy(p, alpha, method, tight)
	if err != nil {
		return nil, err
	}
	file = stillWebP(p.Rect.Max, picture, m.header.profile, m.header.exif)
	if int64(len(file)) >= limit {
		return nil, nil
	}
	if err := faithful(file, p); err != nil {
		return nil, err
	}
	return file, nil
}

// needs is the most an image too large to be taken for noise holds while it is
// encoded with nothing to spare (lossy), and the most where packAlpha writes its
// transparency, beside what that writes. It is more the more there is in the
// picture, which a JPEG of it tells, and in its transparency, by the pixels
// that are not as the last one.
//
// For the picture the encoder keeps two planes, in three and a half bytes a
// pixel, and every bit it is going to write, in two bytes each. Those take up to
// 25 for each byte of the JPEG, or two a pixel where there is little in it, and
// two and a quarter times that while their buffer grows.
func (p *planes) needs() (whole, packed int64) {
	var size counter
	_ = jpeg.Encode(&size, &p.YCbCr, &jpeg.Options{Quality: jpegQuality})
	pixels := area(p.Rect.Max)
	picture := fixedBytes + 7*pixels/2 + max(56*int64(size), 4*pixels)
	if p.alpha == nil {
		return picture, picture
	}
	picture += pixels
	var levels [256]bool
	changes, last := int64(0), p.alpha[0]
	for _, a := range p.alpha {
		if a != last {
			changes, last = changes+1, a
		}
		levels[a] = true
	}
	n := 0
	for _, seen := range levels {
		if seen {
			n++
		}
	}
	// The encoder brings pixels together where there are few levels.
	together := int64(1)
	switch {
	case n <= 2:
		together = 8
	case n <= 4:
		together = 4
	case n <= 16:
		together = 2
	}
	whole = max(picture, fixedBytes+13*pixels/2+18*pixels/together+36*min(2*changes, pixels))
	// Without the encoder's part, reading the WebP back may take the most: five
	// bytes a pixel for the transparency, beside the planes and the file.
	packed = max(picture, fixedBytes+15*pixels/2+int64(size))
	return whole, packed
}

// counter counts the bytes written to it.
type counter int64

func (c *counter) Write(b []byte) (int, error) {
	*c += counter(len(b))
	return len(b), nil
}

// eightBits is pixels, a PNG's, with each channel rounded to 8 bits, as
// Render's edge does, in the memory they are in.
func eightBits(pixels image.Image) image.Image {
	narrow := func(pix []uint8) []uint8 {
		n := len(pix) / 2
		for i := range n {
			v := uint32(pix[2*i])<<8 | uint32(pix[2*i+1])
			pix[i] = uint8((v*255 + 32895) >> 16) // the nearest, for every v
		}
		return pix[:n]
	}
	switch m := pixels.(type) {
	case *image.Gray16:
		return &image.Gray{Pix: narrow(m.Pix), Stride: m.Stride / 2, Rect: m.Rect}
	case *image.RGBA64:
		return &image.RGBA{Pix: narrow(m.Pix), Stride: m.Stride / 2, Rect: m.Rect}
	case *image.NRGBA64:
		return &image.NRGBA{Pix: narrow(m.Pix), Stride: m.Stride / 2, Rect: m.Rect}
	}
	return pixels
}

// halved is pixels, a color JPEG's, with one color sample for two by two
// pixels, 4:2:0, as both encoders store them whatever they are given.
func halved(pixels image.Image) (*image.YCbCr, error) {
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

// toVideo brings a JPEG's planes, whose levels run from 0 to 255, to a
// video's, which run from 16 to 235 (240 for color), as a WebP has them.
func toVideo(m *image.YCbCr) {
	rescale(m.Y, &videoLuma)
	rescale(m.Cb, &videoChroma)
	rescale(m.Cr, &videoChroma)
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

// errNoForm ends an encode whose output has reached its limit, or that nothing
// smaller can come of.
var errNoForm = errors.New("staticimage: no form worth storing")

// smaller collects an encode's output for as long as it is under limit.
type smaller struct {
	b     bytes.Buffer
	limit int64
}

func (s *smaller) Write(p []byte) (int, error) {
	if int64(s.b.Len()+len(p)) >= s.limit {
		return 0, errNoForm
	}
	return s.b.Write(p)
}
