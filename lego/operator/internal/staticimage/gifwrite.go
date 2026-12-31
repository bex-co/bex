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
	"encoding/binary"
	"image"
	"slices"
)

// gifWriter writes a GIF of an animation's cuts. Every pixel keeps its color:
// it is smaller for what the cuts leave out, for the pixels of a cut that do
// not change, which it may skip or draw as the codes fall shorter, and for one
// color table where the frames can share it.
type gifWriter struct {
	limit  int64
	colors colorTable // of the frames without one of their own
	body   []byte     // the frames
	codes  gifCodes
	pixels []gifPixel
}

// colorTable is up to 256 colors and the place of each. least is how many
// places it has at least.
type colorTable struct {
	list  []uint32
	place map[uint32]uint8
	least int
}

// add makes room for colors, and reports whether there was any for all: if
// not, it adds none.
func (t *colorTable) add(colors ...uint32) bool {
	missing := 0
	for _, c := range colors {
		if _, ok := t.place[c]; !ok {
			missing++
		}
	}
	if len(t.list)+missing > 256 {
		return false
	}
	if t.place == nil {
		t.place = make(map[uint32]uint8)
	}
	for _, c := range colors {
		if _, ok := t.place[c]; !ok {
			t.place[c] = uint8(len(t.list))
			t.list = append(t.list, c)
		}
	}
	return true
}

// free is the first place none of colors has, or none, and is there for good.
func (t *colorTable) free(colors []uint32) int {
	var used [257]bool
	for _, c := range colors {
		used[t.place[c]] = true
	}
	at := slices.Index(used[:], false)
	if at == 256 {
		return none
	}
	t.least = max(t.least, at+1)
	return at
}

func (t *colorTable) flags() byte { return tableFlags(max(len(t.list), t.least)) }

// appendTo appends the table as a GIF has it, filled up to a power of two.
func (t *colorTable) appendTo(b []byte) []byte {
	if t.flags() == 0 {
		return b
	}
	end := len(b) + tableBytes(t.flags())
	for _, c := range t.list {
		b = append(b, byte(c>>16), byte(c>>8), byte(c))
	}
	return append(b, make([]byte, end-len(b))...)
}

// gifPixel is what a pixel may be written as: a color's place in the table,
// or the one that does not draw, either of them none.
type gifPixel struct{ color, skip int16 }

const none = -1

// frame adds a cut. It returns errNoForm once the file has reached its limit,
// and for a cut with too many colors for a table.
func (w *gifWriter) frame(c cut) error {
	var own colorTable
	some := false // of the pixels do not change
	var last uint32
	for y := c.rect.Min.Y; y < c.rect.Max.Y; y++ {
		under := c.under.row(c.rect, y)
		for x, v := range c.shown.row(c.rect, y) {
			if v == under[x] {
				some = true
			} else if v != last {
				if last = v; !own.add(v) {
					return errNoForm
				}
			}
		}
	}
	table := &w.colors
	if !table.add(own.list...) {
		table = &own
	}
	skip := none
	if some {
		skip = table.free(own.list)
	}
	// The codes begin as short as the colors that change allow: a pixel that
	// does not is not worth a longer one.
	top := max(skip, 0)
	for _, v := range own.list {
		top = max(top, int(table.place[v]))
	}
	bits := uint(2)
	for top>>bits != 0 {
		bits++
	}
	if !w.write(c, table, int16(skip), bits) {
		return errNoForm
	}
	u := undoNone
	if c.clears {
		u = undoClear
	}
	b := append(appendControl(w.body, c.delay, u, skip), gifFrameStart)
	for _, v := range [4]int{c.rect.Min.X, c.rect.Min.Y, c.rect.Dx(), c.rect.Dy()} {
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	if table == &own {
		b = own.appendTo(append(b, own.flags()))
	} else {
		b = append(b, 0)
	}
	w.body = w.codes.append(append(b, byte(bits)), w.pixels, bits)
	if int64(len(w.body)) >= w.limit {
		return errNoForm
	}
	return nil
}

// write sets w.pixels to those of a cut, each with the places under 1<<bits it
// may be written as, and reports whether every one has any.
func (w *gifWriter) write(c cut, table *colorTable, skip int16, bits uint) bool {
	w.pixels = w.pixels[:0]
	var last uint32 // hidden, which has no color
	color := int16(none)
	for y := c.rect.Min.Y; y < c.rect.Max.Y; y++ {
		under := c.under.row(c.rect, y)
		for x, v := range c.shown.row(c.rect, y) {
			if v != last {
				last, color = v, none
				if at, ok := table.place[v]; ok && at>>bits == 0 {
					color = int16(at)
				}
			}
			p := gifPixel{color: color, skip: none}
			if v == under[x] {
				p.skip = skip
			}
			if p == (gifPixel{none, none}) {
				return false
			}
			w.pixels = append(w.pixels, p)
		}
	}
	return true
}

// file is the whole GIF, on a canvas of size.
func (w *gifWriter) file(size image.Point, plays int) []byte {
	b := []byte(gifStart)
	b = binary.LittleEndian.AppendUint16(b, uint16(size.X))
	b = binary.LittleEndian.AppendUint16(b, uint16(size.Y))
	b = w.colors.appendTo(append(b, w.colors.flags(), 0, 0))
	if plays != 1 {
		b = append(b, gifExtension, gifApplication, 11)
		b = append(b, "NETSCAPE2.0\x03\x01"...)
		b = append(binary.LittleEndian.AppendUint16(b, uint16(max(plays-1, 0))), 0)
	}
	return append(append(b, w.body...), gifEnd)
}

// gifCodes writes pixels in a GIF's codes (LZW). Each stands for a run of
// pixels seen before, and is as long as the number of runs known so far asks
// for.
type gifCodes struct {
	// runs has the code of each known run and one more pixel, by both.
	runs [1 << 14]uint32
	next int // the code of the next run
	some []int
	// Codes that do not fill a byte yet, and bytes that do not fill a block.
	bits  uint32
	n     uint
	block []byte
}

const (
	maxGIFCodes = 1 << 12
	// maxGIFRuns bounds the runs followed at once, where pixels may be
	// written in two ways.
	maxGIFRuns = 8
	// With no code left for another run, those known are weighed by how many
	// pixels gifWeighed codes cover, and given up once that falls under
	// gifWorn of the best so far.
	gifWeighed = 512
	gifWorn    = 0.95
)

// place is where in runs the run of code and then pixel is, or would be.
func (g *gifCodes) place(code int, pixel int16) int {
	key := uint32(code)<<8 | uint32(pixel)
	at := key * 0x9e3779b1 >> 18
	for g.runs[at] != 0 && g.runs[at]>>12 != key {
		at = (at + 1) % uint32(len(g.runs))
	}
	return int(at)
}

// longest is the longest known run at the start of pixels whose first one is
// written as first: its code and its length.
func (g *gifCodes) longest(pixels []gifPixel, first int16) (code, length int) {
	g.some = append(g.some[:0], int(first))
	for length = 1; length < len(pixels); length++ {
		// The runs one pixel longer stand behind the ones they extend.
		n := len(g.some)
		for _, code := range g.some {
			for _, pixel := range [2]int16{pixels[length].skip, pixels[length].color} {
				if pixel == none || len(g.some) == n+maxGIFRuns {
					continue
				}
				if run := g.runs[g.place(code, pixel)]; run != 0 {
					g.some = append(g.some, int(run%maxGIFCodes))
				}
			}
		}
		if len(g.some) == n {
			break
		}
		g.some = g.some[:copy(g.some, g.some[n:])]
	}
	return g.some[0], length
}

// append appends the codes of pixels, whose colors are under 1<<bits, as a
// frame has them: in blocks of up to 255 bytes, and an empty one.
func (g *gifCodes) append(b []byte, pixels []gifPixel, bits uint) []byte {
	forget := 1 << bits // the code that begins anew with no known run
	width := bits + 1
	write := func(code int) {
		g.bits |= uint32(code) << g.n
		for g.n += width; g.n >= 8; g.n -= 8 {
			g.block = append(g.block, byte(g.bits))
			g.bits >>= 8
		}
		for ; len(g.block) >= 255; g.block = g.block[:copy(g.block, g.block[255:])] {
			b = append(append(b, 255), g.block[:255]...)
		}
	}
	write(forget)
	clear(g.runs[:])
	g.next = forget + 2
	last := none // the code before, none after forget
	codes, covered, best := 0, 0, 0
	for len(pixels) > 0 {
		full := g.next == maxGIFCodes
		code, length, first := 0, 0, int16(none)
		for _, pixel := range [2]int16{pixels[0].skip, pixels[0].color} {
			if pixel == none {
				continue
			}
			// The run before and this pixel is a known one from here on.
			at := 0
			if last != none && !full {
				at = g.place(last, pixel)
				g.runs[at] = (uint32(last)<<8|uint32(pixel))<<12 | uint32(g.next)
			}
			if c, n := g.longest(pixels, pixel); n > length {
				code, length, first = c, n, pixel
			}
			if last != none && !full {
				g.runs[at] = 0
			}
		}
		if last != none && !full {
			g.runs[g.place(last, first)] = (uint32(last)<<8|uint32(first))<<12 | uint32(g.next)
			g.next++
			codes, covered, best = 0, 0, 0
		}
		write(code)
		if g.next == 1<<width && width < 12 {
			width++
		}
		last, pixels = code, pixels[length:]
		if g.next < maxGIFCodes {
			continue
		}
		covered += length
		if codes++; codes == gifWeighed {
			if float64(covered) < gifWorn*float64(best) {
				write(forget)
				clear(g.runs[:])
				g.next, last, width = forget+2, none, bits+1
			}
			codes, covered, best = 0, 0, max(best, covered)
		}
	}
	write(forget + 1) // the end
	if g.n > 0 {
		g.block = append(g.block, byte(g.bits))
	}
	if len(g.block) > 0 {
		b = append(append(b, byte(len(g.block))), g.block...)
	}
	g.bits, g.n, g.block = 0, 0, g.block[:0]
	return append(b, 0)
}
