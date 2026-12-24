package seed

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// The seed draws its pictures itself, so the repository carries no photos of anybody.

func encode(img image.Image) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, img) //nolint:errcheck // a bytes.Buffer does not fail
	return buf.Bytes()
}

func disc(img *image.RGBA, cx, cy, r float64, c color.Color) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dx, dy := float64(x)+.5-cx, float64(y)+.5-cy
			if dx*dx+dy*dy <= r*r {
				img.Set(x, y, c)
			}
		}
	}
}

func rect(img *image.RGBA, x0, y0, x1, y1 int, c color.Color) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			img.Set(x, y, c)
		}
	}
}

// frame draws the outline of a rectangle, w pixels thick.
func frame(img *image.RGBA, x0, y0, x1, y1, w int, c color.Color) {
	rect(img, x0, y0, x1, y0+w, c)
	rect(img, x0, y1-w, x1, y1, c)
	rect(img, x0, y0, x0+w, y1, c)
	rect(img, x1-w, y0, x1, y1, c)
}

// portrait is a simple drawn profile picture: a face with hair on a coloured ground.
func portrait(i int) []byte {
	const size = 256
	grounds := []color.RGBA{{0xf5, 0x9e, 0x0b, 0xff}, {0x38, 0xbd, 0xf8, 0xff}, {0xf4, 0x72, 0xb6, 0xff}}
	hairs := []color.RGBA{{0x45, 0x2b, 0x1a, 0xff}, {0x1f, 0x29, 0x37, 0xff}, {0xb4, 0x53, 0x09, 0xff}}
	shirts := []color.RGBA{{0x1e, 0x3a, 0x5f, 0xff}, {0x16, 0x65, 0x34, 0xff}, {0x4c, 0x1d, 0x95, 0xff}}
	skin := color.RGBA{0xf3, 0xd0, 0xb0, 0xff}
	ink := color.RGBA{0x29, 0x25, 0x24, 0xff}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	rect(img, 0, 0, size, size, grounds[i%3])
	disc(img, 128, 300, 120, shirts[i%3]) // shoulders
	rect(img, 108, 150, 148, 200, skin)   // neck
	switch i % 3 {
	case 0: // long hair
		disc(img, 128, 112, 76, hairs[0])
		rect(img, 52, 112, 204, 190, hairs[0])
	case 1: // short hair
		disc(img, 128, 100, 66, hairs[1])
	default: // a bun
		disc(img, 128, 106, 70, hairs[2])
		disc(img, 128, 36, 26, hairs[2])
	}
	disc(img, 128, 122, 58, skin)
	disc(img, 106, 116, 6, ink)
	disc(img, 150, 116, 6, ink)
	// A smile: the lower part of a ring.
	for y := 138; y < 160; y++ {
		for x := 100; x < 156; x++ {
			dx, dy := float64(x)-128, float64(y)-128
			if d := dx*dx + dy*dy; d <= 28*28 && d >= 23*23 && y > 142 {
				img.Set(x, y, ink)
			}
		}
	}
	return encode(img)
}

// floorPlan is a sketch of a bathroom: walls, a shower, a washbasin, a toilet, the pipes.
func floorPlan() []byte {
	const w, h = 640, 420
	paper := color.RGBA{0xfa, 0xfa, 0xf9, 0xff}
	ink := color.RGBA{0x29, 0x25, 0x24, 0xff}
	grid := color.RGBA{0xe7, 0xe5, 0xe4, 0xff}
	water := color.RGBA{0x38, 0xbd, 0xf8, 0xff}
	hot := color.RGBA{0xef, 0x44, 0x44, 0xff}
	amber := color.RGBA{0xf5, 0x9e, 0x0b, 0xff}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rect(img, 0, 0, w, h, paper)
	for x := 40; x < w; x += 40 {
		rect(img, x, 0, x+1, h, grid)
	}
	for y := 30; y < h; y += 40 {
		rect(img, 0, y, w, y+1, grid)
	}
	frame(img, 40, 30, 600, 390, 8, ink)     // walls
	rect(img, 250, 30, 390, 38, water)       // window
	rect(img, 592, 250, 600, 340, paper)     // door
	frame(img, 48, 38, 208, 198, 3, ink)     // shower
	disc(img, 80, 70, 10, ink)               // drain
	disc(img, 80, 70, 6, paper)              //
	frame(img, 48, 290, 208, 382, 3, ink)    // washbasin
	disc(img, 128, 336, 30, grid)            //
	frame(img, 420, 38, 500, 70, 3, ink)     // toilet: wall element
	disc(img, 460, 104, 34, ink)             //
	disc(img, 460, 104, 30, paper)           //
	rect(img, 60, 214, 64, 290, water)       // cold
	rect(img, 72, 214, 76, 290, hot)         // hot
	rect(img, 60, 210, 420, 214, water)      //
	rect(img, 416, 70, 420, 214, water)      //
	frame(img, 520, 290, 590, 382, 3, amber) // towel radiator
	for y := 302; y < 380; y += 12 {
		rect(img, 524, y, 586, y+3, amber)
	}
	return encode(img)
}
