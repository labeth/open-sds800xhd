// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"bytes"
	"compress/gzip"
	_ "embed" // the faces
	"encoding/binary"
	"fmt"
	"io"

	"github.com/labeth/open-dso-core/render"
)

// facesGz is the pages' text: the touch design's sizes (gen_faces.py).
//
//go:embed faces.bin.gz
var facesGz []byte

// glyph is one letter: its advance and its coverage, w×h bytes 0…255 at
// (x, y) from the pen at the top of the text cell.
type glyph struct {
	adv, x, y, w, h int
	cov             []byte
}

// face is one size of the text.
type face struct {
	asc, desc int
	g         map[rune]glyph
}

// The faces the pages use; the design's names: s is Noto Sans, m Noto Sans
// Mono, the number the size in pixels.
const (
	small = "s16"
	body  = "s20"
	title = "s28"
)

var faces = mustFaces(facesGz)

// mustFaces unpacks the embedded faces; a damaged build cannot start.
// TRLC-LINKS: REQ-HD-020
func mustFaces(gz []byte) map[string]*face {
	f, err := readFaces(gz)
	if err != nil {
		panic(fmt.Sprintf("hdcheck: the built-in faces: %v", err))
	}
	return f
}

// readFaces unpacks gen_faces.py's output.
// TRLC-LINKS: REQ-HD-020
func readFaces(gz []byte) (map[string]*face, error) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	out := map[string]*face{}
	for {
		var h struct {
			Name      [3]byte
			Asc, Desc uint8
			N         uint16
		}
		if err := binary.Read(zr, binary.LittleEndian, &h); err == io.EOF { //nolint:errorlint // binary.Read returns io.EOF itself at a clean end
			return out, nil
		} else if err != nil {
			return nil, err
		}
		f := &face{asc: int(h.Asc), desc: int(h.Desc), g: map[rune]glyph{}}
		for range h.N {
			var g struct {
				R               uint32
				Adv, X, Y, W, H int8
			}
			if err := binary.Read(zr, binary.LittleEndian, &g); err != nil {
				return nil, err
			}
			cov := make([]byte, int(g.W)*int(g.H))
			if _, err := io.ReadFull(zr, cov); err != nil {
				return nil, err
			}
			f.g[rune(g.R)] = glyph{int(g.Adv), int(g.X), int(g.Y), int(g.W), int(g.H), cov} //nolint:gosec // G115: a Unicode code point
		}
		out[string(h.Name[:])] = f
	}
}

// width is the width of s in face name.
// TRLC-LINKS: REQ-HD-020
func width(name, s string) int {
	w := 0
	for _, r := range s {
		w += faces[name].g[r].adv
	}
	return w
}

// text draws s with its cell's top left at (x, y) over what is there, and
// returns the pen's x after it.
// TRLC-LINKS: REQ-HD-020
func text(c *render.Image32, name string, x, y int, s string, col render.Color) int {
	for _, r := range s {
		g := faces[name].g[r]
		for i, a := range g.cov {
			if a != 0 {
				px, py := x+g.x+i%g.w, y+g.y+i/g.w
				c.SetPixel(px, py, mix(c.At(px, py), col, a))
			}
		}
		x += g.adv
	}
	return x
}

// mix is col over under at coverage a, opaque.
// TRLC-LINKS: REQ-HD-020
func mix(under, col render.Color, a uint8) render.Color {
	ch := func(sh uint) uint8 {
		u, c := uint32(under)>>sh&0xFF, uint32(col)>>sh&0xFF
		return uint8((u*(255-uint32(a)) + c*uint32(a)) / 255) //nolint:gosec // G115: a mean of two bytes
	}
	return render.RGB(ch(16), ch(8), ch(0))
}
