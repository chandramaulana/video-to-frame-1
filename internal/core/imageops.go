package core

import (
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"math/bits"

	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
)

// ResizeFrame — mode: original | 1440 | 1080 | 720 | 640 | 480 | custom (angka = tinggi target).
func ResizeFrame(img *image.RGBA, mode string, customW, customH int) *image.RGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var tw, th int

	switch mode {
	case "original":
		return img
	case "custom":
		tw, th = customW, customH
		if tw <= 0 && th <= 0 {
			return img
		}
		if tw <= 0 {
			tw = max(2, int(math.Round(float64(w)*float64(th)/float64(h))))
		}
		if th <= 0 {
			th = max(2, int(math.Round(float64(h)*float64(tw)/float64(w))))
		}
	default:
		th = ToInt(mode, -1)
		if th <= 0 || th >= h { // jangan upscale
			return img
		}
		tw = max(2, int(math.Round(float64(w)*float64(th)/float64(h))))
	}

	tw += tw % 2 // genapkan, ramah encoder
	th += th % 2
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	draw.CatmullRom.Scale(dst, dst.Rect, img, img.Rect, draw.Src, nil)
	return dst
}

// gray sama dengan rumus cv2.COLOR_RGB2GRAY (fixed-point).
func gray(p []uint8, i int) int {
	return (int(p[i])*4899 + int(p[i+1])*9617 + int(p[i+2])*1868 + 8192) >> 14
}

// FrameSignature — dHash 64-bit untuk mendeteksi frame kembar (CCTV / video statis).
func FrameSignature(img *image.RGBA) uint64 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	// rata-rata area ke grid 9x8; sampling tiap beberapa piksel sudah cukup akurat
	var cell [8][9]float64
	for cy := 0; cy < 8; cy++ {
		y0 := cy * h / 8
		y1 := max((cy+1)*h/8, y0+1)
		sy := max(1, (y1-y0)/16)
		for cx := 0; cx < 9; cx++ {
			x0 := cx * w / 9
			x1 := max((cx+1)*w/9, x0+1)
			sx := max(1, (x1-x0)/16)
			sum, n := 0, 0
			for y := y0; y < y1; y += sy {
				row := y * img.Stride
				for x := x0; x < x1; x += sx {
					sum += gray(img.Pix, row+x*4)
					n++
				}
			}
			cell[cy][cx] = float64(sum) / float64(n)
		}
	}
	var sig uint64
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			sig <<= 1
			if cell[y][x+1] > cell[y][x] {
				sig |= 1
			}
		}
	}
	return sig
}

func Hamming(a, b uint64) int { return bits.OnesCount64(a ^ b) }

// BlurScore — variance of Laplacian, makin kecil makin buram.
func BlurScore(img *image.RGBA) float64 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w < 3 || h < 3 {
		return 0
	}
	g := make([]int32, w*h)
	for y := 0; y < h; y++ {
		row := y * img.Stride
		for x := 0; x < w; x++ {
			g[y*w+x] = int32(gray(img.Pix, row+x*4))
		}
	}
	// kernel [0 1 0; 1 -4 1; 0 1 0] dengan border reflect-101 (sama seperti OpenCV)
	refl := func(i, n int) int {
		if i < 0 {
			return -i
		}
		if i >= n {
			return 2*n - 2 - i
		}
		return i
	}
	var sum, sq float64
	for y := 0; y < h; y++ {
		up, dn := refl(y-1, h)*w, refl(y+1, h)*w
		c := y * w
		for x := 0; x < w; x++ {
			l, r := refl(x-1, w), refl(x+1, w)
			v := float64(g[up+x] + g[dn+x] + g[c+l] + g[c+r] - 4*g[c+x])
			sum += v
			sq += v * v
		}
	}
	n := float64(w * h)
	mean := sum / n
	return sq/n - mean*mean
}

// Encoder menulis gambar sesuai format & kualitas.
type Encoder struct {
	Format, Ext string
	Quality     int
}

func EncoderFor(format string, quality int) Encoder {
	quality = clamp(quality, 1, 100)
	switch format {
	case "png":
		return Encoder{"png", ".png", quality}
	case "webp":
		return Encoder{"webp", ".webp", quality}
	}
	return Encoder{"jpg", ".jpg", quality}
}

func (e Encoder) Encode(w io.Writer, img image.Image) error {
	switch e.Format {
	case "png":
		// kualitas -> level kompresi 0..9 (seperti versi OpenCV), dipetakan ke level Go
		lvl := int(math.Round(float64(100-e.Quality) / 100 * 9))
		enc := png.Encoder{CompressionLevel: png.DefaultCompression}
		switch {
		case lvl == 0:
			enc.CompressionLevel = png.NoCompression
		case lvl <= 3:
			enc.CompressionLevel = png.BestSpeed
		case lvl >= 7:
			enc.CompressionLevel = png.BestCompression
		}
		return enc.Encode(w, img)
	case "webp":
		return webp.Encode(w, img, webp.Options{Quality: e.Quality, Method: 4})
	}
	return jpeg.Encode(w, img, &jpeg.Options{Quality: e.Quality})
}
