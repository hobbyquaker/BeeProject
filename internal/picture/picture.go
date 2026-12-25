// Package picture reads uploaded pictures and makes new ones of them that contain nothing of the
// original file but its pixels: the profile pictures (internal/avatar) and what the assistant
// shows its model (internal/assistant).
//
// Uploads are hostile until proven otherwise. The type is taken from the content, the dimensions
// are checked before any pixel is decoded, and whoever uses the package encodes the result anew,
// so no metadata (EXIF with the place a photo was taken), no trailing data and no second format
// hidden in the file gets any further.
package picture

import (
	"bytes"
	"errors"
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

// Why a file is refused.
var (
	ErrUnsupported = errors.New("not a JPEG, PNG, WebP or GIF image")
	ErrBroken      = errors.New("the image cannot be read")
	ErrTooLarge    = errors.New("the image has too many pixels")
)

// One picture at a time: a large photo needs a few hundred megabytes for a moment.
var decoding sync.Mutex

// Exclusive runs f while no other picture is being worked on. Decode is to be called in it.
func Exclusive(f func() error) error {
	decoding.Lock()
	defer decoding.Unlock()
	return f()
}

// Decode reads a JPEG, PNG, WebP or GIF (first frame) of at most maxPixels pixels, and the EXIF
// orientation (1 to 8) that says how it is to be turned. The picture itself comes as stored.
func Decode(data []byte, maxPixels int64) (img image.Image, orientation int, err error) {
	var decode func(*bytes.Reader) (image.Image, error)
	var config func(*bytes.Reader) (image.Config, error)
	orientation = 1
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
		return nil, 1, ErrUnsupported
	}

	cfg, err := config(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, 1, ErrBroken
	}
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		// 16 bits per channel: a PNG of a few kilobytes can ask for 8 bytes per pixel. No camera
		// and no phone makes such pictures, so they get a quarter.
		maxPixels /= 4
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, 1, ErrTooLarge
	}
	img, err = decode(bytes.NewReader(data))
	if err != nil {
		return nil, 1, ErrBroken
	}
	if b := img.Bounds(); b.Dx() != cfg.Width || b.Dy() != cfg.Height {
		return nil, 1, ErrBroken
	}
	return img, orientation, nil
}

// Scale draws the part of src into a new w×h picture. Transparent areas become white.
func Scale(src image.Image, part image.Rectangle, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, part, draw.Over, nil)
	return dst
}

// Upright applies an EXIF orientation (1 to 8): the picture as it is to be seen. Orientations 5
// to 8 swap width and height.
func Upright(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if orientation >= 5 {
		w, h = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// (x, y) is a pixel of the upright picture, (sx, sy) where the file has it.
			sx, sy := x, y
			switch orientation {
			case 2: // mirrored
				sx = w - 1 - x
			case 3: // upside down
				sx, sy = w-1-x, h-1-y
			case 4: // flipped
				sy = h - 1 - y
			case 5: // mirrored along the diagonal
				sx, sy = y, x
			case 6: // stored lying on its left side: turn it clockwise
				sx, sy = y, w-1-x
			case 7: // mirrored along the other diagonal
				sx, sy = h-1-y, w-1-x
			case 8: // stored lying on its right side: turn it counterclockwise
				sx, sy = h-1-y, x
			}
			copy(dst.Pix[dst.PixOffset(x, y):dst.PixOffset(x, y)+4], src.Pix[src.PixOffset(sx, sy):src.PixOffset(sx, sy)+4])
		}
	}
	return dst
}
