package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

var padColors = []color.NRGBA{
	{0x2f, 0x54, 0xeb, 0xff},
	{0xe2, 0xa9, 0x25, 0xff},
	{0xc9, 0x3a, 0x6e, 0xff},
	{0x0e, 0x7a, 0x73, 0xff},
}

func drawIcon(size int, plate bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	area := [4]float64{0, 0, s, s}
	if plate {
		m := s * 100 / 1024
		fillRoundRect(img, m, m, s-m, s-m, s*185/1024, color.NRGBA{0xf6, 0xf7, 0xf9, 0xff})
		pad := s * 210 / 1024
		area = [4]float64{pad, pad, s - pad, s - pad}
	}
	w := area[2] - area[0]
	gap := w * 2 / 30
	cell := (w - gap) / 2
	radius := cell * 3 / 13
	for i, c := range padColors {
		x := area[0] + float64(i%2)*(cell+gap)
		y := area[1] + float64(i/2)*(cell+gap)
		fillRoundRect(img, x, y, x+cell, y+cell, radius, c)
	}
	return img
}

func fillRoundRect(img *image.NRGBA, x0, y0, x1, y1, r float64, c color.NRGBA) {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hw, hh := (x1-x0)/2-r, (y1-y0)/2-r
	b := img.Bounds()
	for py := max(b.Min.Y, int(y0)-1); py < min(b.Max.Y, int(y1)+2); py++ {
		for px := max(b.Min.X, int(x0)-1); px < min(b.Max.X, int(x1)+2); px++ {
			dx := math.Max(math.Abs(float64(px)+0.5-cx)-hw, 0)
			dy := math.Max(math.Abs(float64(py)+0.5-cy)-hh, 0)
			cover := math.Min(math.Max(r-math.Hypot(dx, dy)+0.5, 0), 1)
			if cover > 0 {
				blend(img, px, py, c, cover)
			}
		}
	}
}

func blend(img *image.NRGBA, x, y int, c color.NRGBA, cover float64) {
	i := img.PixOffset(x, y)
	p := img.Pix[i : i+4]
	srcA := float64(c.A) / 255 * cover
	dstA := float64(p[3]) / 255
	outA := srcA + dstA*(1-srcA)
	if outA == 0 {
		return
	}
	mix := func(s, d uint8) uint8 {
		return uint8(math.Round((float64(s)*srcA + float64(d)*dstA*(1-srcA)) / outA))
	}
	p[0], p[1], p[2], p[3] = mix(c.R, p[0]), mix(c.G, p[1]), mix(c.B, p[2]), uint8(math.Round(outA*255))
}

func pngBytes(img image.Image) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func icns() []byte {
	types := []struct {
		tag  string
		size int
	}{
		{"ic11", 32}, {"ic12", 64}, {"ic07", 128}, {"ic13", 256},
		{"ic08", 256}, {"ic14", 512}, {"ic09", 512}, {"ic10", 1024},
	}
	var body bytes.Buffer
	for _, t := range types {
		data := pngBytes(drawIcon(t.size, true))
		body.WriteString(t.tag)
		binary.Write(&body, binary.BigEndian, uint32(len(data)+8))
		body.Write(data)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	binary.Write(&out, binary.BigEndian, uint32(body.Len()+8))
	out.Write(body.Bytes())
	return out.Bytes()
}
