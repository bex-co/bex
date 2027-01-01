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
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"runtime"
	"slices"

	vpxwebp "github.com/gen2brain/vpx/webp"
	"golang.org/x/image/riff"
	"golang.org/x/image/webp"
)

// webpChunk is a part of a WebP file.
type webpChunk struct {
	name string
	body []byte
}

const (
	webpLossy        = "VP8 "
	webpLossless     = "VP8L"
	webpTransparency = "ALPH"
	// webpExtended comes first in a file of more than an opaque still, and
	// says what else there is.
	webpExtended  = "VP8X"
	webpProfile   = "ICCP"
	webpExif      = "EXIF"
	webpAnimation = "ANIM"
	webpFrame     = "ANMF"

	hasAnimation    = 0x02
	hasExif         = 0x08
	hasTransparency = 0x10
	hasProfile      = 0x20
)

// webpFile is the file of chunks.
func webpFile(chunks ...webpChunk) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WEBP")
	for _, c := range chunks {
		b = appendChunk(b, c)
	}
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b
}

func appendChunk(b []byte, c webpChunk) []byte {
	b = binary.LittleEndian.AppendUint32(append(b, c.name...), uint32(len(c.body)))
	b = append(b, c.body...)
	if len(c.body)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

// extended is the first chunk of a file of more than an opaque still.
func extended(size image.Point, flags byte) webpChunk {
	return webpChunk{webpExtended, appendSides([]byte{flags, 0, 0, 0}, size)}
}

// appendSides appends a size, or a place, as a WebP has one: each number less
// one, in three bytes.
func appendSides(b []byte, size image.Point) []byte {
	for _, side := range [2]int{size.X - 1, size.Y - 1} {
		b = append(b, byte(side), byte(side>>8), byte(side>>16))
	}
	return b
}

// stillWebP is the file of one image: its chunks (lossy, lossless), and the
// color profile and the Exif that go with it, nil for none.
func stillWebP(size image.Point, picture []webpChunk, profile, exif []byte) []byte {
	flags := byte(0)
	if picture[0].name == webpTransparency {
		flags |= hasTransparency
	}
	if profile != nil {
		flags |= hasProfile
		picture = slices.Insert(picture, 0, webpChunk{webpProfile, profile})
	}
	if exif != nil {
		flags |= hasExif
		picture = append(picture, webpChunk{webpExif, exif})
	}
	if flags != 0 {
		picture = slices.Insert(picture, 0, extended(size, flags))
	}
	return webpFile(picture...)
}

// encodeWebP is a variable for the tests, which have it go wrong.
var encodeWebP = vpxwebp.Encode

// encodeChunk has the encoder write m, which has no transparency or is encoded
// lossless, and returns the one chunk of its file.
func encodeChunk(name string, m image.Image, o vpxwebp.EncodeOptions) ([]byte, error) {
	o.Quality = webpQuality
	o.Threads = 1 // a panic in a thread the encoder starts could not be recovered
	var out bytes.Buffer
	if err := encodeWebP(&out, m, o); err != nil {
		return nil, err
	}
	const head = len("RIFF....WEBP") + len("VP8 ....")
	file := out.Bytes()
	if len(file) < head || string(file[head-8:head-4]) != name {
		return nil, errors.New("staticimage: the encoder wrote no " + name)
	}
	n := binary.LittleEndian.Uint32(file[head-4:])
	if int64(n) > int64(len(file)-head) {
		return nil, errors.New("staticimage: the encoder wrote part of a file")
	}
	return file[head:][:n], nil
}

// lossy is p as a WebP has a picture, its transparency lossless: packed, or what
// the encoder makes of it where that is nil. With tight it gives back the
// memory of each step before the next.
func lossy(p *planes, packed []byte, method int, tight bool) ([]webpChunk, error) {
	body, err := encodeChunk(webpLossy, &p.YCbCr, vpxwebp.EncodeOptions{Method: method})
	if err != nil || p.alpha == nil {
		return []webpChunk{{webpLossy, body}}, err
	}
	if tight {
		// The encoder keeps its buffers for the next image, for two
		// collections.
		defer collect()
		collect()
	}
	if packed == nil {
		// The transparency is a lossless image of gray without its first five
		// bytes, its size, and with one that says how it is compressed.
		gray, err := encodeChunk(webpLossless, &image.Gray{Pix: p.alpha, Stride: p.Rect.Max.X, Rect: p.Rect},
			vpxwebp.EncodeOptions{Lossless: true, Method: webpMethod})
		if err != nil {
			return nil, err
		}
		packed = append([]byte{alphaCompressed}, gray[5:]...)
	}
	return []webpChunk{{webpTransparency, packed}, {webpLossy, body}}, nil
}

func collect() {
	runtime.GC()
	runtime.GC()
}

// lossless is an image of size as a WebP has a picture, with the very colors
// of the pixels that show.
func lossless(size image.Point, read rows) ([]webpChunk, error) {
	m := image.NewNRGBA(image.Rectangle{Max: size})
	px := make([]uint32, size.X)
	for y := range size.Y {
		read(y, px)
		row := m.Pix[y*m.Stride:][:4*size.X]
		for x, c := range px {
			// In memory as red, green, blue and transparency.
			binary.BigEndian.PutUint32(row[4*x:], c<<8|c>>24)
		}
	}
	body, err := encodeChunk(webpLossless, m, vpxwebp.EncodeOptions{Lossless: true, Method: webpMethod})
	return []webpChunk{{webpLossless, body}}, err
}

// decodeWebP reads a still with the Go project's decoder. The encoder is
// young, and no visitor may be sent what only it takes for an image.
func decodeWebP(file []byte, size image.Point) (image.Image, error) {
	m, err := webp.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, fmt.Errorf("staticimage: the WebP written cannot be read: %w", err)
	}
	if got := m.Bounds().Size(); got != size {
		return nil, fmt.Errorf("staticimage: the WebP written is %v, the image %v", got, size)
	}
	return m, nil
}

// How far a macroblock of a WebP may be from the image it was made of, in
// levels of its average, before it is refused: three times the most quality 80
// did to photos, screenshots, logos, noise and one-pixel stripes of opposite
// colors, and less than a picture's levels read in the wrong range.
const (
	maxLumaDrift   = 12
	maxChromaDrift = 30
)

// faithful reports a file, a WebP made of p, that is not that image: one it
// cannot read, of another size, with any other transparency, or that alike
// refuses.
func faithful(file []byte, p *planes) error {
	m, err := decodeWebP(file, p.Rect.Max)
	if err != nil {
		return err
	}
	got := &planes{}
	switch m := m.(type) {
	case *image.YCbCr:
		got.YCbCr = *m
	case *image.NYCbCrA:
		got.YCbCr, got.alpha = m.YCbCr, m.A
	default:
		return errors.New("staticimage: the WebP written is not lossy")
	}
	if !bytes.Equal(got.alpha, p.alpha) {
		return errors.New("staticimage: the WebP written has another transparency")
	}
	return alike(p.Rect.Max, p.sample, got.sample)
}

// alike reports a macroblock whose average brightness, color or transparency
// is not the wanted one. Each is read at 16 of its 64 blocks of two by two
// pixels.
func alike(size image.Point, want, got func(x, y int) sample) error {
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
// video's levels, their average transparency, and whether any does not show
// at all.
type sample struct {
	level  [3]float64
	alpha  float64
	hidden bool
}

// sample is of what the canvas shows, in a video's levels by BT.601.
func (c *canvas) sample(x, y int) sample {
	var s sample
	var r, g, b float64
	for _, y := range [2]int{y, min(y+1, c.size.Y-1)} {
		for _, x := range [2]int{x, min(x+1, c.size.X-1)} {
			v := c.pix[y*c.size.X+x]
			r, g, b, s.alpha = r+float64(v>>16&0xff)/4, g+float64(v>>8&0xff)/4, b+float64(v&0xff)/4, s.alpha+float64(v>>24)/4
			s.hidden = s.hidden || v == 0
		}
	}
	s.level = [3]float64{
		16 + 0.257*r + 0.504*g + 0.098*b,
		128 - 0.148*r - 0.291*g + 0.439*b,
		128 + 0.439*r - 0.368*g - 0.071*b,
	}
	return s
}

func (p *planes) sample(x, y int) sample {
	at, size := p.COffset(x, y), p.Rect.Max
	s := sample{level: [3]float64{0, float64(p.Cb[at]), float64(p.Cr[at])}}
	for _, y := range [2]int{y, min(y+1, size.Y-1)} {
		for _, x := range [2]int{x, min(x+1, size.X-1)} {
			a := uint8(255)
			if p.alpha != nil {
				a = p.alpha[y*size.X+x]
			}
			s.level[0] += float64(p.Y[y*p.YStride+x]) / 4
			s.alpha += float64(a) / 4
			s.hidden = s.hidden || a == 0
		}
	}
	return s
}

// animatedWebP writes a WebP of an animation's cuts.
type animatedWebP struct {
	limit int64
	// spare is the memory there is for the frame in hand.
	spare  int64
	frames []byte
	n      int // pictures made
	// loser is the way, webpLossless or webpLossy, that takes far more room of
	// late, or none.
	loser string
}

const (
	// A frame of a WebP begins with its place, its size, how long it shows and
	// its flags.
	webpFrameHeader = 16
	// webpReplaces is a frame whose transparent pixels hide what was there.
	webpReplaces = 2
	// Each frame is encoded in two ways to keep the smaller, but where one was
	// farSmaller times the other the next frames get that alone: both again
	// every bothWaysEvery.
	farSmaller    = 0.8
	bothWaysEvery = 8
)

// picture is an image of size in the way that takes less room: lossless, which
// suits a drawing and may leave out the pixels that do not change, as changed
// does, or lossy and whole, which suits a photo.
func (w *animatedWebP) picture(size image.Point, shown, changed rows) ([]webpChunk, error) {
	if w.n < 2 || w.n%bothWaysEvery == 0 {
		w.loser = ""
	}
	w.n++
	room := area(size)*transparentBytes <= w.spare
	var drawn, whole []webpChunk
	var err error
	if room && w.loser != webpLossless {
		if drawn, err = lossless(size, changed); err != nil {
			return nil, err
		}
	}
	if drawn == nil || w.loser != webpLossy {
		p := planesOf(size, shown)
		if !room && (p.alpha != nil || area(size)*opaqueBytes > w.spare) {
			return nil, errNoForm
		}
		if whole, err = lossy(p, nil, webpMethod, false); err != nil {
			return nil, err
		}
	}
	switch a, b := float64(bodies(drawn)), float64(bodies(whole)); {
	case whole == nil:
		return drawn, nil
	case drawn == nil:
		return whole, nil
	case a <= b:
		if a < farSmaller*b {
			w.loser = webpLossy
		}
		return drawn, nil
	default:
		if b < farSmaller*a {
			w.loser = webpLossless
		}
		return whole, nil
	}
}

// frame adds a cut. It returns errNoForm once the file has reached its
// limit, or for a frame there is no memory for.
func (w *animatedWebP) frame(c cut) error {
	size := c.rect.Size()
	shown := func(y int, px []uint32) { copy(px, c.shown.row(c.rect, c.rect.Min.Y+y)) }
	changed, flags := shown, byte(webpReplaces)
	if c.under.where(c.shown, c.rect, hides).Empty() {
		changed, flags = func(y int, px []uint32) {
			shown(y, px)
			for x, v := range c.under.row(c.rect, c.rect.Min.Y+y) {
				if px[x] == v {
					px[x] = 0
				}
			}
		}, 0
	}
	picture, err := w.picture(size, shown, changed)
	if err != nil {
		return err
	}
	if picture[0].name != webpLossless {
		flags = webpReplaces
	}
	b := appendSides(nil, image.Pt(c.rect.Min.X/2+1, c.rect.Min.Y/2+1))
	b = appendSides(b, size)
	delay := 10 * c.delay
	b = append(b, byte(delay), byte(delay>>8), byte(delay>>16), flags)
	for _, chunk := range picture {
		b = appendChunk(b, chunk)
	}
	w.frames = appendChunk(w.frames, webpChunk{webpFrame, b})
	if int64(len(w.frames)) >= w.limit {
		return errNoForm
	}
	return nil
}

func bodies(chunks []webpChunk) int {
	n := 0
	for _, c := range chunks {
		n += len(c.body)
	}
	return n
}

// file is the whole WebP, on a canvas of size.
func (w *animatedWebP) file(size image.Point, plays int) []byte {
	// Four bytes of background, which no browser shows, and how often it plays.
	loop := binary.LittleEndian.AppendUint16(make([]byte, 4), uint16(min(plays, math.MaxUint16)))
	b := webpFile(extended(size, hasAnimation|hasTransparency), webpChunk{webpAnimation, loop})
	b = append(b, w.frames...)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b
}

// webpPlayer draws the frames of an animated WebP one after another, as a
// browser does, from what the Go project's decoders read of the file. Theirs
// for a WebP knows no animation, so it is given a file of each frame.
type webpPlayer struct {
	chunks *riff.Reader
	size   image.Point
	plays  int
	shown  *canvas
}

var errNoAnimation = errors.New("staticimage: the WebP written is no animation")

func playWebP(file []byte) (*webpPlayer, error) {
	kind, chunks, err := riff.NewReader(bytes.NewReader(file))
	if err != nil {
		return nil, err
	}
	p := &webpPlayer{chunks: chunks}
	head, err := p.chunk(webpExtended)
	if err != nil || string(kind[:]) != "WEBP" || len(head) != 10 || head[0]&hasAnimation == 0 {
		return nil, errors.Join(errNoAnimation, err)
	}
	p.size = sidesOf(head[4:])
	loop, err := p.chunk(webpAnimation)
	if err != nil || len(loop) != 6 {
		return nil, errors.Join(errNoAnimation, err)
	}
	p.plays = int(binary.LittleEndian.Uint16(loop[4:]))
	p.shown = newCanvas(p.size)
	return p, nil
}

// chunk is the body of the next chunk, which has to have that name: io.EOF at
// the end of the file.
func (p *webpPlayer) chunk(name string) ([]byte, error) {
	id, _, data, err := p.chunks.Next()
	if err != nil {
		return nil, err
	}
	if string(id[:]) != name {
		return nil, fmt.Errorf("staticimage: the WebP written has %q for %s", id, name)
	}
	return io.ReadAll(data)
}

// sidesOf reads what appendSides wrote.
func sidesOf(b []byte) image.Point {
	return image.Pt(int(b[0])|int(b[1])<<8|int(b[2])<<16, int(b[3])|int(b[4])<<8|int(b[5])<<16).Add(image.Pt(1, 1))
}

// next draws the next frame and returns how long it shows, in milliseconds,
// or io.EOF.
func (p *webpPlayer) next() (int, error) {
	b, err := p.chunk(webpFrame)
	if err != nil {
		return 0, err
	}
	if len(b) < webpFrameHeader {
		return 0, errNoAnimation
	}
	corner, size := sidesOf(b).Sub(image.Pt(1, 1)).Mul(2), sidesOf(b[6:])
	rect := image.Rectangle{Min: corner, Max: corner.Add(size)}
	if !rect.In(image.Rectangle{Max: p.size}) {
		return 0, errors.New("staticimage: the WebP written has a frame outside its canvas")
	}
	flags := b[15]
	if flags&^webpReplaces != 0 {
		return 0, errNoAnimation // no frame written clears its rectangle
	}
	file := webpFile(extended(size, hasTransparency))
	if string(b[webpFrameHeader:][:4]) == webpLossy {
		file = webpFile()
	}
	file = append(file, b[webpFrameHeader:]...)
	binary.LittleEndian.PutUint32(file[4:], uint32(len(file)-8))
	m, err := decodeWebP(file, size)
	if err != nil {
		return 0, err
	}
	p.shown.draw(rect, m, flags&webpReplaces != 0)
	return int(b[12]) | int(b[13])<<8 | int(b[14])<<16, nil
}
