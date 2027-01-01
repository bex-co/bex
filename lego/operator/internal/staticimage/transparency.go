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
	"cmp"
	"encoding/binary"
	"iter"
	"math/bits"
	"slices"
)

// The transparency of a large image (w8-routine/616). The encoder's lossless
// part takes up to 24.5 bytes a pixel for it, which a large image has not got.
// This writes the same format (a VP8L stream in an ALPH chunk) with one byte a
// pixel: as pixels and runs copied from the ones before, in one group of
// Huffman codes.

const (
	// A run is of up to maxRun pixels, and of minRun or more, as a shorter one
	// takes no less than its pixels.
	minRun, maxRun = 4, 1 << 12
	// A run from farther back than the row above has a longer code, so it has
	// to be worth farWorth pixels more. Its place is found in a table of
	// 1<<farBits runs of farRun pixels, and may be up to maxFar back.
	farWorth, farBits, farRun = 16, 16, 8
	maxFar                    = 1<<20 - nearPlaces
	// nearPlaces is how many of the places a run is copied from count rows and
	// columns. The others say how many pixels back, above it.
	nearPlaces = 120

	// alphaCompressed begins an ALPH chunk: a VP8L stream follows, of what the
	// guess in the next two bits leaves.
	alphaCompressed = 1

	alphaSymbols    = 256 + 24 // a pixel's value, or a run's length
	distanceSymbols = 40
	maxCodeBits     = 15
)

// step is one pixel of a transparency, or a run of n of them copied from
// those at place.
type step struct {
	value    uint8
	n, place int
}

// steps is pix, width pixels to a row, one step after another. With far runs
// may come from any place, and otherwise from beside or above alone.
func steps(pix []uint8, width int, far bool) iter.Seq[step] {
	return func(yield func(step) bool) {
		// The first places of a WebP: above, to the left, above to the left
		// and above to the right.
		near := [4]int{width, 1, width + 1, width - 1}
		var seen []int32 // where each run of farRun pixels last began, plus one
		if far {
			seen = make([]int32, 1<<farBits)
		}
		for at := 0; at < len(pix); {
			rest := pix[at:min(at+maxRun, len(pix))]
			run := step{n: minRun - 1}
			for i, back := range near {
				if back > 0 && back <= at {
					if n := same(rest, pix[at-back:]); n > run.n {
						run = step{n: n, place: i + 1}
					}
				}
			}
			if far && len(rest) >= farRun {
				entry := &seen[binary.LittleEndian.Uint64(rest)*0x9e3779b97f4a7c15>>(64-farBits)]
				if from := int(*entry) - 1; from >= 0 && at-from <= maxFar {
					if n := same(rest, pix[from:]); n >= run.n+farWorth {
						run = step{n: n, place: at - from + nearPlaces}
					}
				}
				*entry = int32(at + 1)
			}
			if run.place == 0 {
				run = step{value: pix[at], n: 1}
			}
			if !yield(run) {
				return
			}
			at += run.n
		}
	}
}

// same is how many pixels at the start of a are those of b, which is no
// shorter.
func same(a, b []uint8) int {
	for i, v := range a {
		if v != b[i] {
			return i
		}
	}
	return len(a)
}

// prefix is a number from 1 on as a WebP has a length or a place: a symbol,
// and the number of bits after it and their value.
func prefix(v int) (symbol int, extra uint, rest uint64) {
	if v--; v < 4 {
		return v, 0, 0
	}
	extra = uint(bits.Len(uint(v)) - 2)
	return int(2*extra) + v>>extra, extra, uint64(v) & (1<<extra - 1)
}

// guess sets rest to what each pixel of alpha is more than a guess: of zero (by
// 0), the pixel to the left (1), the one above (2), or both less the one between
// them (3). A decoder guesses the same. A row's first pixel has none to its
// left, and the first row none above.
func guess(rest, alpha []uint8, width, by int) {
	for at, v := range alpha {
		var of uint8
		switch x := at % width; {
		case by == 0 || at == 0:
		case at < width || by == 1 && x > 0:
			of = alpha[at-1]
		case x == 0 || by == 2:
			of = alpha[at-width]
		default:
			of = uint8(min(max(int(alpha[at-1])+int(alpha[at-width])-int(alpha[at-width-1]), 0), 255))
		}
		rest[at] = v - of
	}
}

// packAlpha is alpha, the transparency of an image width pixels wide, as an
// ALPH chunk holds it, or nil where that takes limit bytes or more. It writes
// the shortest of a few ways.
func packAlpha(alpha []uint8, width int, limit int64) []byte {
	type way struct {
		guess int
		far   bool
	}
	pix := make([]uint8, len(alpha))
	var best way
	var codes *alphaCodes
	for _, w := range []way{{0, true}, {0, false}, {1, false}, {2, false}, {3, false}} {
		guess(pix, alpha, width, w.guess)
		if c := codesOf(steps(pix, width, w.far)); codes == nil || c.bits < codes.bits {
			best, codes = w, c
		}
	}
	size := 1 + (codes.bits+7)/8
	if size >= limit {
		return nil
	}
	guess(pix, alpha, width, best.guess)
	out := &bitWriter{b: append(make([]byte, 0, size), alphaCompressed|byte(best.guess)<<2)}
	codes.write(out, steps(pix, width, best.far))
	return out.end()
}

// alphaCodes are the codes some steps are written in, each as short as its
// symbol is frequent, and the bits that takes, codes included.
type alphaCodes struct {
	pixels, places huffman
	bits           int64
}

func codesOf(all iter.Seq[step]) *alphaCodes {
	pixels, places := make([]int, alphaSymbols), make([]int, distanceSymbols)
	extra := 0
	for s := range all {
		if s.place == 0 {
			pixels[s.value]++
			continue
		}
		length, more, _ := prefix(s.n)
		place, most, _ := prefix(s.place)
		pixels[256+length]++
		places[place]++
		extra += int(more + most)
	}
	c := &alphaCodes{pixels: huffmanOf(pixels, maxCodeBits), places: huffmanOf(places, maxCodeBits)}
	head := &bitWriter{}
	c.writeHead(head)
	c.bits = head.written() + int64(extra) + c.pixels.takes(pixels) + c.places.takes(places)
	return c
}

// writeHead writes what comes ahead of the steps.
func (c *alphaCodes) writeHead(w *bitWriter) {
	w.write(0, 3) // no transform, no cache of colors, one group of codes
	c.pixels.writeHead(w)
	for range 3 {
		w.write(1, 4) // red, blue and transparency: a code of one symbol, zero
	}
	c.places.writeHead(w)
}

// write writes the steps the codes were made of.
func (c *alphaCodes) write(w *bitWriter, all iter.Seq[step]) {
	c.writeHead(w)
	for s := range all {
		if s.place == 0 {
			c.pixels.write(w, int(s.value))
			continue
		}
		length, extra, rest := prefix(s.n)
		c.pixels.write(w, 256+length)
		w.write(rest, extra)
		place, extra, rest := prefix(s.place)
		c.places.write(w, place)
		w.write(rest, extra)
	}
}

// huffman is a prefix code: how many bits each symbol has, none for one that
// does not occur, and which, the first the lowest.
type huffman struct {
	lengths []uint8
	codes   []uint16
	// only is whether there is one symbol, which then takes no bits.
	only bool
}

// huffmanOf is a code for symbols that occur so often, none of more than most
// bits. It has one symbol at least, and uses up every code, as a decoder asks.
func huffmanOf(counts []int, most uint8) huffman {
	h := huffman{lengths: make([]uint8, len(counts)), codes: make([]uint16, len(counts))}
	var symbols []int
	for s, n := range counts {
		if n > 0 {
			symbols = append(symbols, s)
		}
	}
	if len(symbols) < 2 {
		symbols = append(symbols, 0)
		h.lengths[symbols[0]], h.only = 1, true
		return h
	}
	slices.SortStableFunc(symbols, func(a, b int) int { return cmp.Compare(counts[a], counts[b]) })
	// A tree of them, in which the two rarest are joined, over and over. Where
	// it comes out too deep the rarest count as more.
	type node struct {
		count, parent int
		depth         uint8
	}
	for least := 1; ; least *= 2 {
		nodes := make([]node, len(symbols), 2*len(symbols))
		for i, s := range symbols {
			nodes[i].count = max(counts[s], least)
		}
		leaf, joined := 0, len(symbols)
		rarest := func() *node {
			if joined == len(nodes) || leaf < len(symbols) && nodes[leaf].count <= nodes[joined].count {
				leaf++
				return &nodes[leaf-1]
			}
			joined++
			return &nodes[joined-1]
		}
		for range len(symbols) - 1 {
			a, b := rarest(), rarest()
			a.parent, b.parent = len(nodes), len(nodes)
			nodes = append(nodes, node{count: a.count + b.count})
		}
		deepest := uint8(0)
		for i := len(nodes) - 2; i >= 0; i-- {
			nodes[i].depth = nodes[nodes[i].parent].depth + 1
			deepest = max(deepest, nodes[i].depth)
		}
		if deepest <= most {
			for i, s := range symbols {
				h.lengths[s] = nodes[i].depth
			}
			break
		}
	}
	// The codes of a length follow one another by symbol, and the shorter ones.
	code := uint16(0)
	for length := uint8(1); length <= most; length++ {
		code <<= 1
		for s, l := range h.lengths {
			if l == length {
				h.codes[s] = bits.Reverse16(code) >> (16 - length)
				code++
			}
		}
	}
	return h
}

// takes is how many bits symbols take that occur so often.
func (h *huffman) takes(counts []int) int64 {
	n := int64(0)
	for s, count := range counts {
		if !h.only {
			n += int64(count) * int64(h.lengths[s])
		}
	}
	return n
}

func (h *huffman) write(w *bitWriter, symbol int) {
	if !h.only {
		w.write(uint64(h.codes[symbol]), uint(h.lengths[symbol]))
	}
}

// writeHead writes the lengths, from which a decoder has the codes. They are
// in a code themselves, whose lengths have three bits each.
func (h *huffman) writeHead(w *bitWriter) {
	// A decoder reads the lengths of the lengths' code in this order. 16, 17
	// and 18 stand for a length repeated, which is not done here.
	order := [...]int{17, 18, 0, 1, 2, 3, 4, 5, 16, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	counts := make([]int, len(order))
	for _, l := range h.lengths {
		counts[l]++
	}
	lengths := huffmanOf(counts, 7)
	w.write(0, 1) // more than two symbols
	w.write(uint64(len(order)-4), 4)
	for _, l := range order {
		w.write(uint64(lengths.lengths[l]), 3)
	}
	w.write(0, 1) // a length for every symbol
	for _, l := range h.lengths {
		lengths.write(w, int(l))
	}
}

// bitWriter writes bits, the lowest first.
type bitWriter struct {
	b    []byte
	bits uint64
	n    uint // of bits, fewer than eight
}

func (w *bitWriter) write(v uint64, n uint) {
	w.bits |= v << w.n
	for w.n += n; w.n >= 8; w.n -= 8 {
		w.b = append(w.b, byte(w.bits))
		w.bits >>= 8
	}
}

func (w *bitWriter) written() int64 { return 8*int64(len(w.b)) + int64(w.n) }

// end fills the last byte and returns all.
func (w *bitWriter) end() []byte {
	if w.n > 0 {
		w.write(0, 8-w.n)
	}
	return w.b
}
