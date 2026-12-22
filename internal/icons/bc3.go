package icons

import (
	"image"
	"image/color"
)

func rgb565(v uint16) color.NRGBA {
	return color.NRGBA{R: byte(int(v>>11) * 255 / 31), G: byte(int(v>>5&63) * 255 / 63), B: byte(int(v&31) * 255 / 31)}
}

// BC3 stores a separate 3-bit alpha palette and 2-bit RGB palette for
// each 4x4 block. Unity's origin is the bottom left of the texture.
func (s sprite) render() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
	for y := s.y &^ 3; y < s.y+s.h; y += 4 {
		for x := s.x &^ 3; x < s.x+s.w; x += 4 {
			offset := (y*s.tex.w + x*4)
			b := s.tex.data[offset : offset+16]
			alpha := [8]byte{b[0], b[1]}
			div := 7
			if alpha[0] <= alpha[1] {
				div = 5
				alpha[7] = 255
			}
			for i := 1; i < div; i++ {
				alpha[i+1] = byte(((div-i)*int(b[0]) + i*int(b[1])) / div)
			}
			aIdx := le.Uint64(b) >> 16
			c0, c1 := rgb565(le.Uint16(b[8:])), rgb565(le.Uint16(b[10:]))
			mix := func(a, b byte) byte { return byte((2*int(a) + int(b)) / 3) }
			colors := [4]color.NRGBA{c0, c1, {R: mix(c0.R, c1.R), G: mix(c0.G, c1.G), B: mix(c0.B, c1.B)}, {R: mix(c1.R, c0.R), G: mix(c1.G, c0.G), B: mix(c1.B, c0.B)}}
			cIdx := le.Uint32(b[12:])
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 4; dx++ {
					pix := 4*dy + dx
					c := colors[(cIdx>>(2*pix))&3]
					c.A = alpha[(aIdx>>(3*pix))&7]
					if c.A != 0 {
						img.SetNRGBA(x+dx-s.x, s.h-1-(y+dy-s.y), c)
					}
				}
			}
		}
	}
	return img
}

// Image returns a newly decoded sprite for the native renderer.
func (p *Pack) Image(id string) *image.NRGBA {
	if p == nil {
		return nil
	}
	sp, ok := p.find(id)
	if !ok {
		return nil
	}
	return sp.render()
}
