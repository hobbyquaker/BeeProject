// Package avatar turns an uploaded photo into a profile picture: a square JPEG of a fixed size
// that contains nothing of the original file but its pixels.
//
// Uploads are hostile until proven otherwise. The type is taken from the content, the dimensions
// are checked before any pixel is decoded, and the result is encoded anew, so no metadata (EXIF
// with the place a photo was taken), no trailing data and no second format hidden in the file
// can reach another user's browser.
package avatar

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	// Size is the edge of the stored picture in pixels: the largest avatar of the interface
	// (96 CSS pixels in the profile dialog) on a screen with three device pixels per pixel.
	Size = 384
	// MaxBytes is the largest upload Process looks at.
	MaxBytes = 10 << 20
	// MaxPixels bounds the memory of a decode (up to 8 bytes per pixel): enough for the photo
	// of a 24 megapixel camera.
	MaxPixels = 32_000_000
	// ContentType is what Process returns.
	ContentType = "image/jpeg"

	quality = 88
)

// Why a file is refused.
var (
	ErrUnsupported = errors.New("not a JPEG, PNG, WebP or GIF image")
	ErrBroken      = errors.New("the image cannot be read")
	ErrTooLarge    = fmt.Errorf("the image has more than %d megapixels", MaxPixels/1_000_000)
)

// One decode at a time: a large photo needs a few hundred megabytes for a moment.
var decoding sync.Mutex

// Process decodes a JPEG, PNG, WebP or GIF (first frame), cuts the largest centred square out
// of it, turns it upright as its EXIF orientation says, scales it to Size and returns it as
// JPEG. Transparent areas become white.
func Process(data []byte) ([]byte, error) {
	var decode func(*bytes.Reader) (image.Image, error)
	var config func(*bytes.Reader) (image.Config, error)
	orientation := 1
	switch http.DetectContentType(data) {
	case "image/jpeg":
		decode = func(r *bytes.Reader) (image.Image, error) { return jpeg.Decode(r) }
		config = func(r *bytes.Reader) (image.Config, error) { return jpeg.DecodeConfig(r) }
		orientation = jpegOrientation(data)
	case "image/png":
		decode = func(r *bytes.Reader) (image.Image, error) { return png.Decode(r) }
		config = func(r *bytes.Reader) (image.Config, error) { return png.DecodeConfig(r) }
	case "image/webp":
		decode = func(r *bytes.Reader) (image.Image, error) { return webp.Decode(r) }
		config = func(r *bytes.Reader) (image.Config, error) { return webp.DecodeConfig(r) }
	case "image/gif":
		decode = func(r *bytes.Reader) (image.Image, error) { return gif.Decode(r) }
		config = func(r *bytes.Reader) (image.Config, error) { return gif.DecodeConfig(r) }
	default:
		return nil, ErrUnsupported
	}

	cfg, err := config(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, ErrBroken
	}
	limit := int64(MaxPixels)
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		// 16 bits per channel: a PNG of a few kilobytes can ask for 8 bytes per pixel. No camera
		// and no phone makes such profile pictures, so they get a quarter.
		limit /= 4
	}
	if int64(cfg.Width)*int64(cfg.Height) > limit {
		return nil, ErrTooLarge
	}

	decoding.Lock()
	defer decoding.Unlock()
	src, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrBroken
	}
	b := src.Bounds()
	if b.Dx() != cfg.Width || b.Dy() != cfg.Height {
		return nil, ErrBroken
	}

	// The centred square is the same whichever way the picture is turned, so it is cut and
	// scaled first and the small result is turned.
	edge := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-edge)/2, b.Min.Y+(b.Dy()-edge)/2
	square := image.Rect(x0, y0, x0+edge, y0+edge)

	dst := image.NewRGBA(image.Rect(0, 0, Size, Size))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, square, draw.Over, nil)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, upright(dst, orientation), &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// upright applies an EXIF orientation (1 to 8) to a square image.
func upright(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	n := src.Bounds().Dx()
	dst := image.NewRGBA(src.Bounds())
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			// (x, y) is a pixel of the upright picture, (sx, sy) where the file has it.
			sx, sy := x, y
			switch orientation {
			case 2: // mirrored
				sx = n - 1 - x
			case 3: // upside down
				sx, sy = n-1-x, n-1-y
			case 4: // flipped
				sy = n - 1 - y
			case 5: // mirrored along the diagonal
				sx, sy = y, x
			case 6: // stored lying on its left side: turn it clockwise
				sx, sy = y, n-1-x
			case 7: // mirrored along the other diagonal
				sx, sy = n-1-y, n-1-x
			case 8: // stored lying on its right side: turn it counterclockwise
				sx, sy = n-1-y, x
			}
			copy(dst.Pix[dst.PixOffset(x, y):dst.PixOffset(x, y)+4], src.Pix[src.PixOffset(sx, sy):src.PixOffset(sx, sy)+4])
		}
	}
	return dst
}
