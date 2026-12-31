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
	// default, and ownProfile the same as the image's own format holds it.
	profile, ownProfile []byte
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

// sRGB's gamma and primaries as a PNG's gAMA and cHRM chunks write them.
var (
	srgbGamma, _     = binary.Append(nil, binary.BigEndian, []uint32{45455})
	srgbPrimaries, _ = binary.Append(nil, binary.BigEndian, []uint32{31270, 32900, 64000, 33000, 30000, 60000, 15000, 6000})
)

// readPNGHeader reads the chunks ahead of a PNG's pixels.
func readPNGHeader(r *sections) (header, error) {
	h := header{orientation: upright}
	var srgb, otherColors bool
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
		switch name {
		case "IHDR":
			b := body()
			if r.err != nil {
				return h, r.err
			}
			h.width, h.height = int(binary.BigEndian.Uint32(b)), int(binary.BigEndian.Uint32(b[4:]))
			if b[8] > 8 {
				return h, asPublished("a PNG of %d bits a channel", b[8])
			}
			h.transparent = b[9]&4 != 0
		case "tRNS":
			h.transparent = true
		case "acTL":
			return h, asPublished("an animated PNG")
		case "cICP":
			return h, asPublished("a PNG in a video's colors")
		case "eXIf":
			o, err := exifOrientation(body())
			if err != nil || o != upright {
				return h, asPublished("a PNG with an orientation")
			}
		case "sRGB":
			srgb = true
		case "gAMA":
			otherColors = otherColors || !bytes.Equal(body(), srgbGamma)
		case "cHRM":
			otherColors = otherColors || !bytes.Equal(body(), srgbPrimaries)
		case "iCCP":
			profile, err := pngProfile(body())
			if err != nil {
				return h, err
			}
			h.profile, h.ownProfile = profile, r.bytes(at, int(length)+pngChunkFrame)
		case "IDAT":
			// A profile stands ahead of an sRGB chunk, and either ahead of
			// a gamma and primaries.
			if otherColors && !srgb && h.profile == nil {
				return h, asPublished("a PNG with a gamma or primaries of its own")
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
		case 0xe1:
			if exif, ok := bytes.CutPrefix(body(), []byte("Exif\x00\x00")); ok {
				var err error
				if h.orientation, err = exifOrientation(exif); err != nil {
					return h, err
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
			h.ownProfile = append(h.ownProfile, r.bytes(at, 2+length)...)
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

// exifOrientation is the orientation the first directory of exif, a TIFF
// file, holds: upright for none.
func exifOrientation(exif []byte) (orientation, error) {
	const tag, short, entry = 0x0112, 3, 12
	unreadable := asPublished("unreadable Exif")
	if len(exif) < 8 {
		return upright, unreadable
	}
	var order binary.ByteOrder = binary.BigEndian
	switch string(exif[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
	default:
		return upright, unreadable
	}
	at := int64(order.Uint32(exif[4:]))
	if at+2 > int64(len(exif)) {
		return upright, unreadable
	}
	entries := exif[at+2:]
	for range order.Uint16(exif[at:]) {
		if len(entries) < entry {
			return upright, unreadable
		}
		if order.Uint16(entries) == tag {
			o := orientation(order.Uint16(entries[8:]))
			if order.Uint16(entries[2:]) != short || o < upright || o > maxOrientation {
				return upright, nil // as a browser reads one it does not know
			}
			return o, nil
		}
		entries = entries[entry:]
	}
	return upright, nil
}
