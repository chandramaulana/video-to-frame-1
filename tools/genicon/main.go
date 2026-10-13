// genicon menggambar ikon aplikasi (frame film + tombol play) lalu menulis
// icon.png (256px) dan icon.ico (multi ukuran) ke folder tujuan.
//
//	go run ./tools/genicon cmd/videotoframe
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	big := drawIcon(1024)

	var sizes = []int{16, 24, 32, 48, 64, 128, 256}
	var pngs [][]byte
	for _, s := range sizes {
		dst := image.NewRGBA(image.Rect(0, 0, s, s))
		draw.CatmullRom.Scale(dst, dst.Rect, big, big.Rect, draw.Src, nil)
		var b bytes.Buffer
		must(png.Encode(&b, dst))
		pngs = append(pngs, b.Bytes())
		if s == 256 {
			must(os.WriteFile(filepath.Join(dir, "icon.png"), b.Bytes(), 0o644))
		}
	}

	// ICO: header + direktori + data PNG (didukung sejak Windows Vista)
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		d := uint8(s)
		if s >= 256 {
			d = 0
		}
		ico.Write([]byte{d, d, 0, 0})
		binary.Write(&ico, binary.LittleEndian, []uint16{1, 32})
		binary.Write(&ico, binary.LittleEndian, []uint32{uint32(len(pngs[i])), uint32(offset)})
		offset += len(pngs[i])
	}
	for _, p := range pngs {
		ico.Write(p)
	}
	must(os.WriteFile(filepath.Join(dir, "icon.ico"), ico.Bytes(), 0o644))
}

func drawIcon(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	f := float64(n)
	top := color.RGBA{0x4f, 0x7c, 0xff, 0xff}
	bot := color.RGBA{0x7b, 0x3f, 0xe4, 0xff}
	r := f * 0.2  // radius sudut
	m := f * 0.04 // margin

	for y := 0; y < n; y++ {
		t := float64(y) / f
		bg := color.RGBA{lerp(top.R, bot.R, t), lerp(top.G, bot.G, t), lerp(top.B, bot.B, t), 0xff}
		for x := 0; x < n; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			a := roundRect(px, py, m, m, f-m, f-m, r)
			if a <= 0 {
				continue
			}
			c := bg
			// lubang strip film di kiri & kanan
			for i := 0; i < 5; i++ {
				cy := f*0.2 + float64(i)*f*0.15
				for _, cx := range []float64{f * 0.15, f * 0.85} {
					if roundRect(px, py, cx-f*0.035, cy-f*0.035, cx+f*0.035, cy+f*0.035, f*0.015) > 0.5 {
						c = color.RGBA{0xff, 0xff, 0xff, 0xd0}
					}
				}
			}
			// layar tengah
			if roundRect(px, py, f*0.25, f*0.2, f*0.75, f*0.8, f*0.05) > 0.5 {
				c = color.RGBA{0xff, 0xff, 0xff, 0xff}
				// segitiga play
				if inTri(px, py, f*0.42, f*0.36, f*0.42, f*0.64, f*0.64, f*0.5) {
					c = bg
				}
			}
			img.SetRGBA(x, y, color.RGBA{
				uint8(float64(c.R) * a), uint8(float64(c.G) * a), uint8(float64(c.B) * a), uint8(255 * a),
			})
		}
	}
	return img
}

// roundRect: cakupan (0..1) titik terhadap persegi sudut bulat, dengan anti-alias 1px.
func roundRect(x, y, x0, y0, x1, y1, r float64) float64 {
	cx := math.Max(x0+r, math.Min(x, x1-r))
	cy := math.Max(y0+r, math.Min(y, y1-r))
	d := math.Hypot(x-cx, y-cy) - r
	return math.Max(0, math.Min(1, 0.5-d))
}

func inTri(px, py, ax, ay, bx, by, cx, cy float64) bool {
	s := func(x1, y1, x2, y2, x3, y3 float64) float64 { return (x1-x3)*(y2-y3) - (x2-x3)*(y1-y3) }
	d1, d2, d3 := s(px, py, ax, ay, bx, by), s(px, py, bx, by, cx, cy), s(px, py, cx, cy, ax, ay)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func lerp(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }

func must(err error) {
	if err != nil {
		panic(err)
	}
}
