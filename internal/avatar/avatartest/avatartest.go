// Package avatartest builds test images: photos as a phone stores them.
package avatartest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
)

// The colours of the four corners of an upright Quadrants picture.
var (
	TopLeft     = color.RGBA{220, 30, 30, 255}  // red
	TopRight    = color.RGBA{30, 180, 30, 255}  // green
	BottomLeft  = color.RGBA{30, 30, 220, 255}  // blue
	BottomRight = color.RGBA{230, 210, 30, 255} // yellow
)

// Quadrants is a w×h picture of four coloured quarters.
func Quadrants(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := TopLeft
			switch {
			case x >= w/2 && y < h/2:
				c = TopRight
			case x < w/2 && y >= h/2:
				c = BottomLeft
			case x >= w/2 && y >= h/2:
				c = BottomRight
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// Stored turns an upright picture into what a file with the given EXIF orientation (1 to 8)
// holds: showing the result as that orientation says gives the upright picture again.
func Stored(upright *image.RGBA, orientation int) *image.RGBA {
	w, h := upright.Bounds().Dx(), upright.Bounds().Dy()
	sw, sh := w, h
	if orientation >= 5 {
		sw, sh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, sw, sh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx, sy := x, y
			switch orientation {
			case 2:
				sx = w - 1 - x
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sy = h - 1 - y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, w-1-x
			case 7:
				sx, sy = h-1-y, w-1-x
			case 8:
				sx, sy = h-1-y, x
			}
			out.SetRGBA(sx, sy, upright.RGBAAt(x, y))
		}
	}
	return out
}

// GPSMarker is text in the EXIF block of PhoneJPEG, standing in for where the photo was taken.
const GPSMarker = "N 51 28 40 W 0 0 5 Greenwich"

// PhoneJPEG encodes the stored pixels as JPEG with an EXIF block that names the orientation
// (0: no orientation tag) and carries GPSMarker.
func PhoneJPEG(stored image.Image, orientation int) []byte {
	var body bytes.Buffer
	if err := jpeg.Encode(&body, stored, &jpeg.Options{Quality: 92}); err != nil {
		panic(err)
	}
	// TIFF, big endian: a directory with Orientation (0x0112) and ImageDescription (0x010E).
	var tiff bytes.Buffer
	be := binary.BigEndian
	put16 := func(v uint16) { binary.Write(&tiff, be, v) } //nolint:errcheck
	put32 := func(v uint32) { binary.Write(&tiff, be, v) } //nolint:errcheck
	tiff.WriteString("MM")
	put16(42)
	put32(8)
	entries := uint16(1)
	if orientation != 0 {
		entries = 2
	}
	put16(entries)
	dataOffset := uint32(8 + 2 + 12*int(entries) + 4)
	put16(0x010E) // ImageDescription, ASCII
	put16(2)
	put32(uint32(len(GPSMarker) + 1))
	put32(dataOffset)
	if orientation != 0 {
		put16(0x0112)
		put16(3)
		put32(1)
		put16(uint16(orientation))
		put16(0)
	}
	put32(0)
	tiff.WriteString(GPSMarker)
	tiff.WriteByte(0)

	var out bytes.Buffer
	raw := body.Bytes()
	out.Write(raw[:2]) // SOI
	out.Write([]byte{0xFF, 0xE1})
	binary.Write(&out, be, uint16(2+6+tiff.Len())) //nolint:errcheck
	out.WriteString("Exif\x00\x00")
	out.Write(tiff.Bytes())
	out.Write(raw[2:])
	return out.Bytes()
}
