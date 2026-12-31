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
	"bufio"
	"bytes"
	"encoding/binary"
	"image"
	"image/gif"
	"io"
)

// The parts of a GIF.
const (
	gifStart      = "GIF89a"
	gifOlderStart = "GIF87a"
	// gifHeaderBytes is the start and the size of the canvas.
	gifHeaderBytes = 13
	gifExtension   = 0x21
	gifControl     = 0xf9 // an extension: how the next frame is drawn
	gifApplication = 0xff // an extension: here, how often it plays
	gifFrameStart  = 0x2c
	gifEnd         = 0x3b
	// gifHasTable is the flag of a color table, whose size the lowest three
	// bits have.
	gifHasTable = 0x80
)

// What bounds an animation beside its memory (Image.Memory), all read before a
// pixel is decoded (docs/ADR029-static-sites.md § Images has the times).
const (
	// maxFrames bounds the frames, each of which costs a little however few
	// pixels it has.
	maxFrames = 5000
	// maxFramePixels bounds the pixels of all frames together, which are
	// encoded, and maxCanvasPixels the same with each frame as large as the
	// canvas, which is compared after every one.
	maxFramePixels  = 250 << 20
	maxCanvasPixels = 1 << 30
)

// animation is a GIF as its blocks describe it. A still has one frame.
type animation struct {
	size image.Point
	// colors is the color table of the frames without one, nil for none.
	colors []byte
	// plays is how often it is shown, 0 for without end.
	plays  int
	frames []gifFrame
}

// gifFrame is a frame of a GIF.
type gifFrame struct {
	rect image.Rectangle
	// at and end are where the file has it, from its rectangle to its last
	// pixel.
	at, end int64
	delay   int // in hundredths of a second
	// undo is what happens to the canvas before the next frame.
	undo undo
	// transparent is the color that does not draw, or -1.
	transparent int
}

// undo is what becomes of a frame before the next one is drawn, by the names
// of a GIF's disposal methods.
type undo byte

const (
	undoNone    undo = 1
	undoClear   undo = 2 // its rectangle shows nothing
	undoRestore undo = 3 // its rectangle shows what it did before the frame
)

// readGIF reads the blocks of the GIF of size bytes in src, up to its end. It
// refuses one past the bounds, and one no browser draws alike.
func readGIF(src io.ReaderAt, size int64) (*animation, error) {
	r := &gifReader{r: bufio.NewReader(io.NewSectionReader(src, 0, size))}
	head := r.bytes(gifHeaderBytes)
	if r.err != nil {
		return nil, r.err
	}
	a := &animation{plays: 1, size: pointAt(head[6:])}
	if a.size.X == 0 || a.size.Y == 0 || a.size.X > maxWebPSide || a.size.Y > maxWebPSide {
		return nil, asPublished("a GIF of %v pixels", a.size)
	}
	if head[10]&gifHasTable != 0 {
		a.colors = r.bytes(tableBytes(head[10]))
	}
	next, pixels := gifFrame{transparent: -1, undo: undoNone}, int64(0)
	for {
		block := r.byte()
		switch block {
		case gifExtension:
			r.extension(a, &next)
		case gifFrameStart:
			r.frame(a, &next)
			a.frames = append(a.frames, next)
			pixels += area(next.rect.Size())
			if len(a.frames) > maxFrames || pixels > maxFramePixels || int64(len(a.frames))*area(a.size) > maxCanvasPixels {
				r.refuse("a GIF of over %d frames on %v pixels", len(a.frames)-1, a.size)
			}
			next = gifFrame{transparent: -1, undo: undoNone}
		case gifEnd:
			if len(a.frames) == 0 {
				r.refuse("a GIF with no frame")
			}
		default:
			r.refuse("a GIF with an unknown block")
		}
		if r.err != nil {
			return nil, r.err
		}
		if block == gifEnd {
			return a, nil
		}
	}
}

// pointAt is two numbers of two bytes each.
func pointAt(b []byte) image.Point {
	return image.Pt(int(binary.LittleEndian.Uint16(b)), int(binary.LittleEndian.Uint16(b[2:])))
}

// canvases is what the canvases of a take, and what draws on them, while its
// forms are made or checked.
func (a *animation) canvases() int64 { return fixedBytes + area(a.size)*canvasBytes }

// tableBytes is the length of the color table flags describe.
func tableBytes(flags byte) int { return 3 << (flags&7 + 1) }

// gifReader reads a GIF from its start, keeping the first error, after which
// it returns zeros and no bytes.
type gifReader struct {
	r   *bufio.Reader
	at  int64
	err error
	b   [255]byte
}

func (r *gifReader) read(b []byte) []byte {
	if r.err == nil {
		_, r.err = io.ReadFull(r.r, b)
		r.at += int64(len(b))
	}
	if r.err != nil {
		return nil
	}
	return b
}

func (r *gifReader) bytes(n int) []byte { return r.read(make([]byte, n)) }

func (r *gifReader) byte() byte {
	if b := r.read(r.b[:1]); b != nil {
		return b[0]
	}
	return 0
}

// block is the next block of an extension's or a frame's bytes, up to the next
// call: none at their end.
func (r *gifReader) block() []byte { return r.read(r.b[:r.byte()]) }

func (r *gifReader) refuse(format string, args ...any) {
	if r.err == nil {
		r.err = asPublished(format, args...)
	}
}

// extension reads an extension: how the next frame is drawn, how often a
// plays, or something else.
func (r *gifReader) extension(a *animation, next *gifFrame) {
	if label := r.byte(); label != gifControl {
		first := r.block()
		loops := label == gifApplication && (string(first) == "NETSCAPE2.0" || string(first) == "ANIMEXTS1.0")
		for more := len(first) > 0; more; {
			b := r.block()
			if more = len(b) > 0; loops && len(b) == 3 && b[0] == 1 {
				// So many times after the first, or without end.
				if a.plays = int(binary.LittleEndian.Uint16(b[1:])); a.plays > 0 {
					a.plays++
				}
			}
		}
		return
	}
	b := r.bytes(6)
	if r.err != nil {
		return
	}
	if b[0] != 4 || b[5] != 0 {
		r.refuse("a GIF with an unreadable frame control")
	}
	next.delay, next.transparent = int(binary.LittleEndian.Uint16(b[2:])), -1
	if b[1]&1 != 0 {
		next.transparent = int(b[4])
	}
	switch b[1] >> 2 & 7 {
	case 0, 1:
		next.undo = undoNone
	case 2:
		next.undo = undoClear
	case 3, 4: // 4 is what some writers have for 3, and browsers take it so
		next.undo = undoRestore
	default:
		r.refuse("a GIF with an unknown disposal")
	}
}

// frame reads where a frame is, past its pixels.
func (r *gifReader) frame(a *animation, f *gifFrame) {
	f.at = r.at - 1
	b := r.bytes(9)
	if r.err != nil {
		return
	}
	f.rect.Min = pointAt(b)
	f.rect.Max = f.rect.Min.Add(pointAt(b[4:]))
	if f.rect.Empty() || !f.rect.In(image.Rectangle{Max: a.size}) {
		r.refuse("a GIF with a frame outside its canvas")
	}
	if b[8]&gifHasTable != 0 {
		r.bytes(tableBytes(b[8]))
	} else if a.colors == nil {
		r.refuse("a GIF with a frame of no colors")
	}
	r.byte() // the length of the first codes
	for len(r.block()) > 0 {
	}
	f.end = r.at
}

// decode reads the pixels of f, a frame of a in src. Go's decoder reads the
// first frame of a file or all, so it is given a file of this one.
func (a *animation) decode(src io.ReaderAt, f gifFrame) (*image.Paletted, error) {
	head := []byte(gifStart)
	head = binary.LittleEndian.AppendUint16(head, uint16(a.size.X))
	head = binary.LittleEndian.AppendUint16(head, uint16(a.size.Y))
	head = append(append(head, tableFlags(len(a.colors)/3), 0, 0), a.colors...)
	head = appendControl(head, f.delay, f.undo, f.transparent)
	m, err := gif.Decode(io.MultiReader(bytes.NewReader(head), io.NewSectionReader(src, f.at, f.end-f.at)))
	if err != nil {
		return nil, err
	}
	return m.(*image.Paletted), nil
}

// tableFlags are the flags of a color table with room for n colors, or of none.
func tableFlags(n int) byte {
	if n == 0 {
		return 0
	}
	bits := byte(0)
	for 2<<bits < n {
		bits++
	}
	return gifHasTable | bits
}

// appendControl appends the block ahead of a frame that says how it is drawn.
func appendControl(b []byte, delay int, u undo, transparent int) []byte {
	flags := byte(u) << 2
	if transparent >= 0 {
		flags |= 1
	}
	b = append(b, gifExtension, gifControl, 4, flags)
	b = binary.LittleEndian.AppendUint16(b, uint16(delay))
	return append(b, byte(max(transparent, 0)), 0)
}
