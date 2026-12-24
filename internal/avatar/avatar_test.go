package avatar_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/avatar"
	"github.com/hobbyquaker/BeeProject/internal/avatar/avatartest"
)

func decodeResult(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the result is not a JPEG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != avatar.Size || b.Dy() != avatar.Size {
		t.Fatalf("the result is %v, want a square of %d", b, avatar.Size)
	}
	return img
}

func near(got color.Color, want color.RGBA) bool {
	r, g, b, _ := got.RGBA()
	d := func(a uint32, b uint8) int {
		v := int(a>>8) - int(b)
		if v < 0 {
			v = -v
		}
		return v
	}
	return d(r, want.R) < 40 && d(g, want.G) < 40 && d(b, want.B) < 40
}

// corners checks the four corners of a result against the upright quadrant picture.
func corners(t *testing.T, img image.Image) {
	t.Helper()
	const a, z = avatar.Size / 8, avatar.Size - avatar.Size/8
	for _, c := range []struct {
		name string
		x, y int
		want color.RGBA
	}{
		{"top left", a, a, avatartest.TopLeft}, {"top right", z, a, avatartest.TopRight},
		{"bottom left", a, z, avatartest.BottomLeft}, {"bottom right", z, z, avatartest.BottomRight},
	} {
		if got := img.At(c.x, c.y); !near(got, c.want) {
			t.Errorf("%s is %v, want %v", c.name, got, c.want)
		}
	}
}

// Every EXIF orientation comes out upright, for a portrait and a landscape photo.
func TestOrientation(t *testing.T) {
	for _, size := range [][2]int{{300, 400}, {400, 300}} {
		upright := avatartest.Quadrants(size[0], size[1])
		for orientation := 0; orientation <= 8; orientation++ {
			out, err := avatar.Process(avatartest.PhoneJPEG(avatartest.Stored(upright, max(orientation, 1)), orientation))
			if err != nil {
				t.Fatalf("%v orientation %d: %v", size, orientation, err)
			}
			img := decodeResult(t, out)
			if t.Run("", func(t *testing.T) { corners(t, img) }); t.Failed() {
				t.Fatalf("%v orientation %d is not upright", size, orientation)
			}
		}
	}
}

// Nothing of the original file but its pixels is in the result.
func TestMetadataIsGone(t *testing.T) {
	in := avatartest.PhoneJPEG(avatartest.Stored(avatartest.Quadrants(64, 48), 6), 6)
	in = append(in, []byte("<script>alert(1)</script>")...) // and something behind the picture
	if !bytes.Contains(in, []byte(avatartest.GPSMarker)) {
		t.Fatal("the test photo has no metadata")
	}
	out, err := avatar.Process(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{avatartest.GPSMarker, "Exif", "<script>"} {
		if bytes.Contains(out, []byte(s)) {
			t.Errorf("the result contains %q", s)
		}
	}
	decodeResult(t, out)
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFormats(t *testing.T) {
	quad := avatartest.Quadrants(500, 200) // wide: only the middle square counts
	t.Run("png", func(t *testing.T) {
		out, err := avatar.Process(pngBytes(t, quad))
		if err != nil {
			t.Fatal(err)
		}
		corners(t, decodeResult(t, out))
	})
	t.Run("gif", func(t *testing.T) {
		var b bytes.Buffer
		if err := gif.Encode(&b, quad, nil); err != nil {
			t.Fatal(err)
		}
		out, err := avatar.Process(b.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		corners(t, decodeResult(t, out))
	})
	t.Run("webp", func(t *testing.T) {
		// A 1×1 lossless WebP, white.
		out, err := avatar.Process([]byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00"))
		if err != nil {
			t.Fatal(err)
		}
		if got := decodeResult(t, out).At(100, 100); !near(got, color.RGBA{255, 255, 255, 255}) {
			t.Errorf("pixel %v, want white", got)
		}
	})
	t.Run("transparent becomes white", func(t *testing.T) {
		out, err := avatar.Process(pngBytes(t, image.NewNRGBA(image.Rect(0, 0, 40, 40))))
		if err != nil {
			t.Fatal(err)
		}
		if got := decodeResult(t, out).At(200, 200); !near(got, color.RGBA{255, 255, 255, 255}) {
			t.Errorf("pixel %v, want white", got)
		}
	})
	t.Run("small pictures are enlarged", func(t *testing.T) {
		out, err := avatar.Process(pngBytes(t, avatartest.Quadrants(8, 8)))
		if err != nil {
			t.Fatal(err)
		}
		corners(t, decodeResult(t, out))
	})
}

// hugePNG is a valid PNG header that claims w×h pixels, without the pixels.
func hugePNG(w, h uint32) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 6
	binary.Write(&b, binary.BigEndian, uint32(13)) //nolint:errcheck
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk)) //nolint:errcheck
	return b.Bytes()
}

func TestRefused(t *testing.T) {
	photo := avatartest.PhoneJPEG(avatartest.Quadrants(64, 64), 1)
	for _, c := range []struct {
		name string
		data []byte
		want error
	}{
		{"empty", nil, avatar.ErrUnsupported},
		{"text", []byte("hello"), avatar.ErrUnsupported},
		{"html", []byte("<html><script>alert(1)</script>"), avatar.ErrUnsupported},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), avatar.ErrUnsupported},
		{"heic", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), avatar.ErrUnsupported},
		{"bmp", []byte("BM" + strings.Repeat("\x00", 60)), avatar.ErrUnsupported},
		{"cut off jpeg", photo[:len(photo)/2], avatar.ErrBroken},
		{"jpeg header only", photo[:3], avatar.ErrBroken},
		{"png header and garbage", append([]byte("\x89PNG\r\n\x1a\n"), "garbage"...), avatar.ErrBroken},
		{"a decompression bomb", hugePNG(60000, 60000), avatar.ErrTooLarge},
		{"just over the limit", hugePNG(8000, 4001), avatar.ErrTooLarge},
	} {
		if _, err := avatar.Process(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// Broken EXIF blocks never crash and never turn the picture.
func TestBrokenExif(t *testing.T) {
	good := avatartest.PhoneJPEG(avatartest.Quadrants(64, 64), 6)
	at := bytes.Index(good, []byte("Exif"))
	for cut := at; cut < at+60; cut++ {
		broken := append(append([]byte{}, good[:cut]...), good[cut+1:]...) // drop one byte
		avatar.Process(broken)                                             //nolint:errcheck // must only not panic
		flipped := append([]byte{}, good...)
		flipped[cut] ^= 0xFF
		avatar.Process(flipped) //nolint:errcheck
	}
}

func FuzzProcess(f *testing.F) {
	f.Add(avatartest.PhoneJPEG(avatartest.Quadrants(16, 16), 6))
	f.Add(hugePNG(10, 10))
	f.Fuzz(func(t *testing.T, data []byte) {
		if out, err := avatar.Process(data); err == nil {
			decodeResult(t, out)
		}
	})
}

// A picture with 16 bits per channel needs twice the memory per pixel, so it gets a lower limit.
func TestDeepColourLimit(t *testing.T) {
	const edge = 3000 // 9 megapixels: fine with 8 bits, too many with 16
	var deep, flat bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&deep, image.NewGray16(image.Rect(0, 0, edge, edge))); err != nil {
		t.Fatal(err)
	}
	if _, err := avatar.Process(deep.Bytes()); !errors.Is(err, avatar.ErrTooLarge) {
		t.Errorf("16 bit, 9 megapixels: %v, want ErrTooLarge", err)
	}
	if err := enc.Encode(&flat, image.NewGray(image.Rect(0, 0, edge, edge))); err != nil {
		t.Fatal(err)
	}
	if _, err := avatar.Process(flat.Bytes()); err != nil {
		t.Errorf("8 bit, 9 megapixels: %v", err)
	}
}
