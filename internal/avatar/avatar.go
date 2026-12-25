// Package avatar turns an uploaded photo into a profile picture: a square JPEG of a fixed size
// that contains nothing of the original file but its pixels.
// Reading the upload safely is internal/picture's.
package avatar

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"

	"github.com/hobbyquaker/BeeProject/internal/picture"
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
	ErrUnsupported = picture.ErrUnsupported
	ErrBroken      = picture.ErrBroken
	ErrTooLarge    = fmt.Errorf("the image has more than %d megapixels", MaxPixels/1_000_000)
)

// Process decodes a JPEG, PNG, WebP or GIF (first frame), cuts the largest centred square out
// of it, turns it upright as its EXIF orientation says, scales it to Size and returns it as
// JPEG. Transparent areas become white.
func Process(data []byte) ([]byte, error) {
	var out bytes.Buffer
	err := picture.Exclusive(func() error {
		src, orientation, err := picture.Decode(data, MaxPixels)
		if errors.Is(err, picture.ErrTooLarge) {
			return ErrTooLarge
		}
		if err != nil {
			return err
		}
		// The centred square is the same whichever way the picture is turned, so it is cut and
		// scaled first and the small result is turned.
		b := src.Bounds()
		edge := min(b.Dx(), b.Dy())
		x0, y0 := b.Min.X+(b.Dx()-edge)/2, b.Min.Y+(b.Dy()-edge)/2
		dst := picture.Scale(src, image.Rect(x0, y0, x0+edge, y0+edge), Size, Size)
		return jpeg.Encode(&out, picture.Upright(dst, orientation), &jpeg.Options{Quality: quality})
	})
	if err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
