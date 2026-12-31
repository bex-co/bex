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
	"fmt"
	"io"
)

const (
	pngStart  = "\x89PNG\r\n\x1a\n"
	jpegStart = "\xff\xd8"
	// pngChunkFrame is a chunk's length, name and checksum, and
	// pngHeaderBytes what the first, IHDR, holds.
	pngChunkFrame  = 12
	pngHeaderBytes = 13
	// maxSections bounds the chunks or segments read ahead of the pixels, and
	// maxMetadata the bytes of one that is read: a screen's or a camera's
	// color profile has a few thousand.
	maxSections = 1000
	maxMetadata = 64 << 10
)

// header is what an image says of itself ahead of its pixels.
type header struct {
	jpeg          bool
	width, height int
	// transparent is whether some pixel may be.
	transparent bool
	// planar is whether it is decoded to a plane of brightness and two of
	// color, as a JPEG in color is.
	planar bool
	// orientation is how a browser turns the image before it draws it.
	orientation orientation
	// profile is the ICC profile its colors are in, nil for a browser's
	// default, and exif whom the copyright belongs to, nil for no word of it.
	// ownExtra is both as the image's own format holds them.
	profile, exif, ownExtra []byte
	// decodedBytes is what a pixel takes until the image is in planes.
	decodedBytes float64
}

// asPublished is an errAsPublished with its cause.
func asPublished(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{errAsPublished}, args...)...)
}

// readHeader reads the header of the PNG or JPEG of size bytes in src, by
// what the bytes are, whatever the file is called.
func readHeader(src io.ReaderAt, size int64) (header, error) {
	r := &sections{src: src, size: size}
	switch start := r.bytes(0, len(pngStart)); {
	case string(start) == pngStart:
		return readPNGHeader(r)
	case bytes.HasPrefix(start, []byte(jpegStart)):
		return readJPEGHeader(r)
	}
	return header{}, asPublished("neither a PNG nor a JPEG")
}

// sections reads parts of a file, keeping the first error.
type sections struct {
	src  io.ReaderAt
	size int64
	err  error
}

// bytes returns the n bytes at offset at, or nil once a read has failed.
func (s *sections) bytes(at int64, n int) []byte {
	if s.err == nil && (n > maxMetadata || at+int64(n) > s.size) {
		s.err = asPublished("%d bytes of metadata at %d of %d", n, at, s.size)
	}
	if s.err != nil {
		return nil
	}
	b := make([]byte, n)
	if _, err := s.src.ReadAt(b, at); err != nil {
		s.err = err
		return nil
	}
	return b
}

// srgbGamma is sRGB's gamma as a PNG's gAMA chunk writes it.
const srgbGamma = 45455

var (
	// srgbPrimaries are sRGB's as a PNG's cHRM chunk writes them.
	srgbPrimaries, _ = binary.Append(nil, binary.BigEndian, []uint32{31270, 32900, 64000, 33000, 30000, 60000, 15000, 6000})
	// displayP3 is that color space as a PNG's cICP chunk writes it.
	displayP3 = []byte{12, 13, 0, 1}
)

// readPNGHeader reads the chunks ahead of a PNG's pixels.
func readPNGHeader(r *sections) (header, error) {
	h := header{orientation: upright}
	var colors pngColors
	at := int64(len(pngStart))
	for n := range maxSections {
		frame := r.bytes(at, 8)
		if r.err != nil {
			return h, r.err
		}
		length, name := int64(binary.BigEndian.Uint32(frame)), string(frame[4:])
		if (n == 0) != (name == "IHDR") || n == 0 && length != pngHeaderBytes {
			return h, asPublished("a PNG that does not start with its header")
		}
		body := func() []byte { return r.bytes(at+8, int(min(length, maxMetadata+1))) }
		keep := func() { h.ownExtra = append(h.ownExtra, r.bytes(at, int(length)+pngChunkFrame)...) }
		switch name {
		case "IHDR":
			b := body()
			if r.err != nil {
				return h, r.err
			}
			h.width, h.height = int(binary.BigEndian.Uint32(b)), int(binary.BigEndian.Uint32(b[4:]))
			h.transparent = b[9]&4 != 0
			h.decodedBytes = pngDecodedBytes(b[8], b[12] != 0)
		case "tRNS":
			h.transparent = true
		case "acTL":
			return h, asPublished("an animated PNG")
		case "eXIf":
			o, _, err := readExif(body())
			if err != nil || o != upright {
				return h, asPublished("a PNG with an orientation")
			}
		case "sRGB", "gAMA", "cHRM", "cICP":
			if colors.read(name, body()) {
				keep()
			}
		case "iCCP":
			profile, err := pngProfile(body())
			if err != nil {
				return h, err
			}
			h.profile = profile
			keep()
		case "IDAT":
			if r.err == nil && !colors.known(h.profile != nil) {
				return h, asPublished("a PNG in colors of its own")
			}
			return h, r.err
		}
		if r.err != nil {
			return h, r.err
		}
		at += pngChunkFrame + length
	}
	return h, asPublished("a PNG with over %d chunks ahead of its pixels", maxSections)
}

// pngDecodedBytes is what a pixel of a PNG takes until the image is in planes.
// Go keeps it in four bytes, twice as many for 16 bits, and an interlaced image
// a second time in parts. The planes come beside them.
func pngDecodedBytes(bits byte, interlaced bool) float64 {
	per := 4.0
	if bits == 16 {
		per *= 2
	}
	if interlaced {
		per *= 2
	}
	return per + 2.5
}

// pngColors is what a PNG says of the space its colors are in, beside a
// profile.
type pngColors struct {
	srgb  bool
	other bool // a gamma or primaries that are not sRGB's
	p3    bool // Display P3, as a Mac's screenshot says beside its profile
	video bool // any other space of a video's
}

// read reads one of its chunks, and reports whether the PNG has to keep it.
func (c *pngColors) read(name string, body []byte) bool {
	switch name {
	case "sRGB":
		c.srgb = true
	case "cHRM":
		c.other = c.other || !bytes.Equal(body, srgbPrimaries)
	case "gAMA":
		if len(body) != 4 {
			c.other = true
			return false
		}
		// One no more than a twentieth off sRGB's looks the same, and stays.
		gamma := int(binary.BigEndian.Uint32(body))
		c.other = c.other || max(gamma-srgbGamma, srgbGamma-gamma) > srgbGamma/20
		return gamma != srgbGamma
	case "cICP":
		c.p3 = bytes.Equal(body, displayP3)
		c.video = c.video || !c.p3
		return c.p3
	}
	return false
}

// known reports whether the forms can say the space the colors are in: sRGB,
// or the one of a profile, which stands ahead of an sRGB chunk, and either
// ahead of a gamma and primaries.
func (c *pngColors) known(profile bool) bool {
	return !c.video && (profile || !c.p3 && (c.srgb || !c.other))
}

// pngProfile is the ICC profile of an iCCP chunk: a name, a zero, the
// compression method (0, zlib) and the compressed profile.
func pngProfile(chunk []byte) ([]byte, error) {
	_, packed, ok := bytes.Cut(chunk, []byte{0})
	if !ok || len(packed) == 0 || packed[0] != 0 {
		return nil, asPublished("a PNG with an unreadable color profile")
	}
	zr, err := zlib.NewReader(bytes.NewReader(packed[1:]))
	if err != nil {
		return nil, asPublished("a PNG with an unreadable color profile")
	}
	profile, err := io.ReadAll(io.LimitReader(zr, maxMetadata+1))
	if err != nil || len(profile) == 0 || len(profile) > maxMetadata {
		return nil, asPublished("a PNG with an unreadable color profile")
	}
	return profile, nil
}

// readJPEGHeader reads the segments ahead of a JPEG's pixels.
func readJPEGHeader(r *sections) (header, error) {
	h := header{jpeg: true, orientation: upright}
	parts := 0 // of the profile, which may take several segments
	at := int64(len(jpegStart))
	for range maxSections {
		frame := r.bytes(at, 4)
		if r.err != nil {
			return h, r.err
		}
		marker, length := frame[1], int(binary.BigEndian.Uint16(frame[2:]))
		// Nor a marker with no length, or one more 0xff ahead of it.
		if frame[0] != 0xff || marker < 0xc0 || marker >= 0xd0 && marker <= 0xd9 || marker == 0xff || length < 2 {
			return h, asPublished("a JPEG with an unreadable segment")
		}
		body := func() []byte { return r.bytes(at+4, length-2) }
		switch marker {
		case 0xc0, 0xc1, 0xc2: // baseline, extended and progressive
			b := body()
			if r.err != nil {
				return h, r.err
			}
			if len(b) < 6 || b[0] != 8 || b[5] != 1 && b[5] != 3 || len(b) != 6+3*int(b[5]) {
				return h, asPublished("a JPEG that is neither gray nor three colors of 8 bits")
			}
			h.height, h.width = int(binary.BigEndian.Uint16(b[1:])), int(binary.BigEndian.Uint16(b[3:]))
			h.planar = b[5] == 3
			// The planes, as large as their share of the largest, and beside
			// them the ones made of them. A progressive image is first
			// decoded to numbers of four bytes.
			samples, most := 0, 0
			for i := range int(b[5]) {
				n := int(b[7+3*i]>>4) * int(b[7+3*i]&15)
				samples, most = samples+n, max(most, n)
			}
			h.decodedBytes = float64(samples) / float64(max(most, 1))
			if marker == 0xc2 {
				h.decodedBytes *= 5
			}
			h.decodedBytes += 1.5
		case 0xe1:
			if exif, ok := bytes.CutPrefix(body(), []byte("Exif\x00\x00")); ok {
				var copyright []byte
				var err error
				if h.orientation, copyright, err = readExif(exif); err != nil {
					return h, err
				}
				if copyright != nil {
					h.exif = exifOf(copyright)
					extra := "Exif\x00\x00" + string(h.exif)
					h.ownExtra = binary.BigEndian.AppendUint16(append(h.ownExtra, 0xff, 0xe1), uint16(len(extra)+2))
					h.ownExtra = append(h.ownExtra, extra...)
				}
			}
		case 0xe2:
			part, ok := bytes.CutPrefix(body(), []byte("ICC_PROFILE\x00"))
			if !ok {
				break
			}
			parts++
			if len(part) < 2 || int(part[0]) != parts || len(h.profile)+len(part) > maxMetadata {
				return h, asPublished("a JPEG with an unreadable color profile")
			}
			h.profile = append(h.profile, part[2:]...)
			h.ownExtra = append(h.ownExtra, r.bytes(at, 2+length)...)
		case 0xda: // the pixels
			if h.width == 0 {
				return h, asPublished("a JPEG with no frame ahead of its pixels")
			}
			return h, r.err
		}
		if r.err != nil {
			return h, r.err
		}
		at += 2 + int64(length)
	}
	return h, asPublished("a JPEG with over %d segments ahead of its pixels", maxSections)
}

// The parts of Exif, a TIFF file, that an image's forms keep, as on Render.
const (
	exifOrientation = 0x0112 // a number, turned into the pixels
	exifCopyright   = 0x8298 // text, ending in a zero
	exifEntry       = 12     // bytes
	maxCopyright    = 1 << 15
)

// readExif reads from the first directory of exif, a TIFF file, how the image
// is held, upright for no word of it, and whom its copyright belongs to, nil
// for no word of that.
func readExif(exif []byte) (orientation, []byte, error) {
	unreadable := asPublished("unreadable Exif")
	if len(exif) < 8 {
		return upright, nil, unreadable
	}
	var order binary.ByteOrder = binary.BigEndian
	switch string(exif[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
	default:
		return upright, nil, unreadable
	}
	at := int64(order.Uint32(exif[4:]))
	if at+2 > int64(len(exif)) {
		return upright, nil, unreadable
	}
	held, copyright := orientation(0), []byte(nil)
	entries := exif[at+2:]
	for range order.Uint16(exif[at:]) {
		if len(entries) < exifEntry {
			if held == 0 {
				return upright, nil, unreadable
			}
			break
		}
		kind, n := order.Uint16(entries[2:]), int64(order.Uint32(entries[4:]))
		switch order.Uint16(entries) {
		case exifOrientation:
			if held == 0 {
				held = orientation(order.Uint16(entries[8:]))
				if kind != 3 || held < upright || held > maxOrientation {
					held = upright // as a browser reads one it does not know
				}
			}
		case exifCopyright:
			from := int64(order.Uint32(entries[8:]))
			// Text of four bytes or fewer stands where the place of a longer
			// one does, and says as little as none. One too long would not fit
			// beside its own entry.
			if kind == 2 && n > 4 && n <= maxCopyright && from+n <= int64(len(exif)) {
				copyright = exif[from:][:n]
			}
		}
		entries = entries[exifEntry:]
	}
	return max(held, upright), copyright, nil
}

// exifOf is Exif that says whom the copyright belongs to and no more.
func exifOf(copyright []byte) []byte {
	b := []byte("II*\x00\x08\x00\x00\x00\x01\x00")
	b = binary.LittleEndian.AppendUint16(b, exifCopyright)
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(copyright)))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(b)+4+4))
	return append(append(b, 0, 0, 0, 0), copyright...)
}
