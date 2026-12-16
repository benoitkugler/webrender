package images

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"testing"

	"github.com/benoitkugler/webrender/css/properties"
	pr "github.com/benoitkugler/webrender/css/properties"
	"github.com/benoitkugler/webrender/svg"
	"github.com/benoitkugler/webrender/utils"
)

func TestLoadLocalImages(t *testing.T) {
	paths := []string{
		"../resources_test/blue.jpg",
		"../resources_test/icon.png",
		"../resources_test/pattern.gif",
		"../resources_test/pattern.svg",
	}
	for _, path := range paths {
		url, err := utils.PathToURL(path)
		if err != nil {
			t.Fatal(err)
		}
		out, err := getImageFromUri(utils.DefaultUrlFetcher, false, url, "", properties.SBoolFloat{String: "none"})
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("%T\n", out)
	}
}

func TestSVGDisplayedSize(t *testing.T) {
	f, err := os.Open("../resources_test/pattern.svg")
	if err != nil {
		t.Fatal(err)
	}
	img, err := svg.Parse(f, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, h := img.DisplayedSize()
	if w != (svg.Value{V: 4, U: svg.Px}) {
		t.Fatalf("unexpected width %v", w)
	}
	if h != (svg.Value{V: 4, U: svg.Px}) {
		t.Fatalf("unexpected height %v", h)
	}
}

// TestReadExifOrientation tests EXIF orientation parsing from JPEG files.
func TestReadExifOrientation(t *testing.T) {
	// Test with not-optimized.jpg (no EXIF orientation)
	noExifData, err := os.ReadFile("../resources_test/not-optimized.jpg")
	if err != nil {
		t.Fatalf("failed to load not-optimized.jpg: %v", err)
	}
	orientation := readExifOrientation(noExifData)
	if orientation != 0 {
		t.Errorf("expected orientation 0 for not-optimized.jpg, got %d", orientation)
	}

	// Test with not-optimized-exif.jpg (has EXIF orientation = lower-right = 3)
	exifData, err := os.ReadFile("../resources_test/not-optimized-exif.jpg")
	if err != nil {
		t.Fatalf("failed to load not-optimized-exif.jpg: %v", err)
	}
	orientation = readExifOrientation(exifData)
	if orientation != 3 {
		t.Errorf("expected orientation 3 for not-optimized-exif.jpg, got %d", orientation)
	}

	// Reading the orientation must not consume the image data.
	img, format, err := image.Decode(bytes.NewReader(exifData))
	if err != nil {
		t.Fatalf("failed to decode image data: %v", err)
	}
	if format != "jpeg" {
		t.Errorf("expected format jpeg, got %s", format)
	}
	// The image should be 10x10 (as stored, before EXIF correction)
	if img.Bounds().Dx() != 10 || img.Bounds().Dy() != 10 {
		t.Errorf("expected image bounds 10x10, got %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

// makeExifJPEG builds a minimal JPEG with one APP1/EXIF orientation tag.
func makeExifJPEG(order binary.ByteOrder, orientation uint16) []byte {
	tiff := make([]byte, 8)
	if order == binary.LittleEndian {
		copy(tiff, "II")
	} else {
		copy(tiff, "MM")
	}
	order.PutUint16(tiff[2:4], 42) // TIFF magic
	order.PutUint32(tiff[4:8], 8)  // IFD0 offset, relative to TIFF header

	ifd := make([]byte, 14) // 2 bytes tag count + one 12-byte entry
	order.PutUint16(ifd[0:2], 1)
	order.PutUint16(ifd[2:4], 0x0112) // orientation tag
	order.PutUint16(ifd[4:6], 3)      // SHORT
	order.PutUint32(ifd[6:10], 1)     // count
	order.PutUint16(ifd[10:12], orientation)

	payload := append([]byte("Exif\x00\x00"), tiff...)
	payload = append(payload, ifd...)
	out := []byte{0xff, 0xd8, 0xff, 0xe1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
	return append(out, payload...)
}

// TestReadExifOrientationMalformed checks that truncation or malformed EXIF
// data is reported as "no orientation" rather than panicking or reading past
// the end of the buffer.
func TestReadExifOrientationMalformed(t *testing.T) {
	le := makeExifJPEG(binary.LittleEndian, 6)
	be := makeExifJPEG(binary.BigEndian, 8)

	for _, tc := range []struct {
		name string
		data []byte
		want int
	}{
		{"little endian", le, 6},
		{"big endian", be, 8},
		{"no exif", []byte{0xff, 0xd8, 0xff, 0xd9}, 0},
		{"empty", nil, 0},
		{"invalid byte order", func() []byte {
			d := append([]byte(nil), le...)
			copy(d[12:14], "XX") // TIFF header starts after SOI + APP1 header + "Exif\0\0"
			return d
		}(), 0},
		{"invalid orientation value", makeExifJPEG(binary.LittleEndian, 9), 0},
		{"skipped APP0 segment", func() []byte {
			app0 := []byte{0xff, 0xe0, 0x00, 0x04, 0x00, 0x00}
			return append(append([]byte{0xff, 0xd8}, app0...), le[2:]...)
		}(), 6},
	} {
		if got := readExifOrientation(tc.data); got != tc.want {
			t.Errorf("%s: got orientation %d, want %d", tc.name, got, tc.want)
		}
	}

	// Every truncated prefix of a valid image must be handled safely. The
	// orientation SHORT occupies the first 2 of the value field's 4 bytes,
	// so it is already complete in all but the last two bytes of the image.
	for _, tc := range []struct {
		full []byte
		want int
	}{{le, 6}, {be, 8}} {
		for i := 0; i < len(tc.full); i++ {
			want := 0
			if i >= len(tc.full)-2 {
				want = tc.want
			}
			if got := readExifOrientation(tc.full[:i]); got != want {
				t.Errorf("truncated at %d: got orientation %d, want %d", i, got, want)
			}
		}
	}
}

// TestExifOrientationSwapsDimensions tests the dimension swap logic.
func TestExifOrientationSwapsDimensions(t *testing.T) {
	// Orientations 1-4 don't swap dimensions
	for i := 1; i <= 4; i++ {
		if exifOrientationSwapsDimensions(i) {
			t.Errorf("orientation %d should not swap dimensions", i)
		}
	}
	// Orientations 5-8 swap dimensions
	for i := 5; i <= 8; i++ {
		if !exifOrientationSwapsDimensions(i) {
			t.Errorf("orientation %d should swap dimensions", i)
		}
	}
}

// TestNewRasterImageWithExif tests that EXIF orientation is stored in rasterImage.
func TestNewRasterImageWithExif(t *testing.T) {
	// Load a real JPEG with EXIF orientation = lower-right (3).
	exifData, err := os.ReadFile("../resources_test/not-optimized-exif.jpg")
	if err != nil {
		t.Fatalf("failed to load not-optimized-exif.jpg: %v", err)
	}

	imageConfig, _, err := image.DecodeConfig(bytes.NewReader(exifData))
	if err != nil {
		t.Fatalf("failed to decode image config: %v", err)
	}

	r := newRasterImage(imageConfig, bytes.NewReader(exifData), "image/jpeg", 1, false, pr.SBoolFloat{})

	if r.image.Orientation != 3 {
		t.Errorf("expected orientation 3 in RasterImage, got %d", r.image.Orientation)
	}
	if r.intrinsicWidth != 10 || r.intrinsicHeight != 10 {
		t.Errorf("expected intrinsic size 10x10, got %fx%f", r.intrinsicWidth, r.intrinsicHeight)
	}
}
