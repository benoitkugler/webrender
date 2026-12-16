// Fetch and decode images in range various formats.
package images

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"strings"

	"github.com/benoitkugler/webrender/backend"
	"github.com/benoitkugler/webrender/css/parser"
	pr "github.com/benoitkugler/webrender/css/properties"
	"github.com/benoitkugler/webrender/logger"
	"github.com/benoitkugler/webrender/svg"
	"github.com/benoitkugler/webrender/text"
	"github.com/benoitkugler/webrender/utils"
	"golang.org/x/net/html"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

type Color = parser.RGBA

// Image is the common interface for supported image formats,
// such as gradients, SVG, or JPEG, PNG, etc...
type Image interface {
	backend.Image

	isImage()
}

var (
	_ Image = rasterImage{}
	_ Image = SVGImage{}
	_ Image = LinearGradient{}
	_ Image = RadialGradient{}
)

// An error occured when loading an image.
// The image data is probably corrupted or in an invalid format.
func imageLoadingError(err error) error {
	return fmt.Errorf("error loading image : %s", err)
}

// readExifOrientation reads the EXIF orientation tag from the bytes of a
// JPEG image. It returns the orientation value (1-8), or 0 if the tag is
// absent, invalid, or the data is truncated.
func readExifOrientation(data []byte) int {
	const (
		markerSOI      = 0xffd8
		markerAPP1     = 0xffe1
		exifHeader     = 0x45786966 // "Exif"
		byteOrderBE    = 0x4d4d     // "MM"
		byteOrderLE    = 0x4949     // "II"
		orientationTag = 0x0112
	)

	get16 := func(off int, order binary.ByteOrder) (uint16, bool) {
		if off < 0 || off+2 > len(data) {
			return 0, false
		}
		return order.Uint16(data[off:]), true
	}
	get32 := func(off int, order binary.ByteOrder) (uint32, bool) {
		if off < 0 || off+4 > len(data) {
			return 0, false
		}
		return order.Uint32(data[off:]), true
	}

	soi, ok := get16(0, binary.BigEndian)
	if !ok || soi != markerSOI {
		return 0
	}

	// Locate the APP1 segment; off ends up at its payload start.
	off := 2
	for {
		marker, mok := get16(off, binary.BigEndian)
		size, sok := get16(off+2, binary.BigEndian)
		if !mok || !sok || marker>>8 != 0xff {
			return 0
		}
		if marker == markerAPP1 {
			off += 4 // skip the marker and its size field
			break
		}
		if size < 2 {
			return 0
		}
		off += 2 + int(size)
	}

	header, ok := get32(off, binary.BigEndian)
	if !ok || header != exifHeader {
		return 0
	}

	// The TIFF header starts after "Exif" and its two null bytes.
	tiff := off + 6
	orderTag, ok := get16(tiff, binary.BigEndian)
	if !ok {
		return 0
	}
	var order binary.ByteOrder
	switch orderTag {
	case byteOrderBE:
		order = binary.BigEndian
	case byteOrderLE:
		order = binary.LittleEndian
	default:
		return 0
	}

	ifd, ok := get32(tiff+4, order) // offset of IFD0, relative to the TIFF header
	if !ok || ifd < 8 {
		return 0
	}
	numTags, ok := get16(tiff+int(ifd), order)
	if !ok {
		return 0
	}
	for i := 0; i < int(numTags); i++ {
		tagOff := tiff + int(ifd) + 2 + 12*i
		tag, ok := get16(tagOff, order)
		if !ok {
			return 0
		}
		if tag != orientationTag {
			continue
		}
		// The value of a SHORT tag is stored directly in the first two
		// bytes of the value field at tagOff+8.
		val, ok := get16(tagOff+8, order)
		if !ok || val < 1 || val > 8 {
			return 0
		}
		return int(val)
	}
	return 0
}

// exifOrientationSwapsDimensions returns true if the given EXIF orientation
// swaps the image width and height (orientations 5-8).
func exifOrientationSwapsDimensions(orientation int) bool {
	return orientation >= 5 && orientation <= 8
}

// Cache stores the result of fetching an image.
type Cache map[string]Image

func NewCache() Cache { return make(Cache) }

// Gets an image from an image URI.
// In case of an error, a log is printed and nil is returned
func GetImageFromUri(cache Cache, fetcher utils.UrlFetcher, optimizeSize bool, url, forcedMimeType string, orientation pr.SBoolFloat) Image {
	res, in := cache[url]
	if in {
		return res
	}

	img, err := getImageFromUri(fetcher, optimizeSize, url, forcedMimeType, orientation)

	cache[url] = img

	if err != nil {
		logger.WarningLogger.Println(err)
	}

	return img
}

// without caching
func getImageFromUri(fetcher utils.UrlFetcher, optimizeSize bool, url, forcedMimeType string, orientation pr.SBoolFloat) (Image, error) {
	var (
		img     Image
		err     error
		content utils.RemoteRessource
	)

	content, err = fetcher(url)
	if err != nil {
		err = fmt.Errorf(`failed to load image at "%s" (%s)`, url, err)
		return nil, err
	}

	mimeType := forcedMimeType
	if mimeType == "" {
		mimeType = content.MimeType
	}

	var errSvg error
	// Try to rely on given mimetype for SVG
	if mimeType == "image/svg+xml" {
		var svgIm SVGImage
		svgIm, errSvg = NewSVGImage(content.Content, url, fetcher)
		if errSvg == nil {
			img = svgIm
		}
	}

	// Look for raster images, or for failing SVG
	if img == nil {
		content.Content.Seek(0, io.SeekStart)
		imageConfig, imageFormat, errRaster := image.DecodeConfig(content.Content)
		if errRaster != nil {
			if errSvg != nil { // Tried SVGImage then raster for a SVG, abort
				err = fmt.Errorf(`failed to load image at "%s" (%s)`, url, errSvg)
				return nil, err
			}

			// Last chance, try SVG in case mime type is incorrect
			content.Content.Seek(0, io.SeekStart)
			img, errSvg = NewSVGImage(content.Content, url, fetcher)
			if errSvg != nil {
				err = fmt.Errorf(`failed to load image at "%s" (%s)`, url, errRaster)
				return nil, err
			}
		} else {
			content.Content.Seek(0, io.SeekStart)
			img = newRasterImage(imageConfig, content.Content, "image/"+imageFormat, utils.Hash(url), optimizeSize, orientation)
		}
	}

	return img, err
}

type rasterImage struct {
	image backend.RasterImage

	intrinsicRatio  pr.Float
	intrinsicWidth  pr.Float
	intrinsicHeight pr.Float
	optimizeSize    bool
}

func newRasterImage(imageConfig image.Config, content *bytes.Reader, mimeType string, id int, optimizeSize bool, _ pr.SBoolFloat) rasterImage {
	// For JPEG images, read EXIF orientation before decoding config
	var exifOrientation int
	if mimeType == "image/jpeg" {
		data, _ := io.ReadAll(content)
		content.Seek(0, io.SeekStart) // keep the data available for the backend
		exifOrientation = readExifOrientation(data)
		// Adjust dimensions for EXIF orientations that swap width/height
		if exifOrientationSwapsDimensions(exifOrientation) {
			imageConfig.Width, imageConfig.Height = imageConfig.Height, imageConfig.Width
		}
	}

	self := rasterImage{}
	self.optimizeSize = optimizeSize
	self.image.Content = content
	self.image.MimeType = mimeType
	self.image.ID = id
	self.image.Orientation = exifOrientation
	self.intrinsicWidth = pr.Float(imageConfig.Width)
	self.intrinsicHeight = pr.Float(imageConfig.Height)
	self.intrinsicRatio = pr.Inf
	if self.intrinsicHeight != 0 {
		self.intrinsicRatio = self.intrinsicWidth / self.intrinsicHeight
	}
	return self
}

func (r rasterImage) isImage() {}

func (r rasterImage) GetIntrinsicSize(imageResolution, _ pr.Float) (width, height, ratio pr.MaybeFloat) {
	// Raster images are affected by the "image-resolution" property.
	return r.intrinsicWidth / imageResolution, r.intrinsicHeight / imageResolution, r.intrinsicRatio
}

func (r rasterImage) Draw(context backend.Canvas, _ text.TextLayoutContext, concreteWidth, concreteHeight pr.Fl, imageRendering string) {
	hasSize := concreteWidth > 0 && concreteHeight > 0 && r.intrinsicWidth > 0 && r.intrinsicHeight > 0
	if !hasSize {
		return
	}

	r.image.Rendering = string(imageRendering)
	context.DrawRasterImage(r.image, concreteWidth, concreteHeight)
}

type SVGImage struct {
	icon *svg.SVGImage
}

func (SVGImage) isImage() {}

func NewSVGImage(svgData io.Reader, baseURL string, urlFetcher utils.UrlFetcher) (SVGImage, error) {
	// don’t pass data URIs: they are useless for relative URIs anyway.
	if strings.HasPrefix(strings.ToLower(baseURL), "data:") {
		baseURL = ""
	}

	imageLoader := func(url string) (backend.Image, error) {
		return getImageFromUri(urlFetcher, false, url, "", pr.SBoolFloat{})
	}

	var err error
	icon, err := svg.Parse(svgData, baseURL, imageLoader, urlFetcher)
	if err != nil {
		return SVGImage{}, imageLoadingError(err)
	}
	return SVGImage{icon: icon}, nil
}

func NewSVGImageFromNode(node *html.Node, baseURL string, urlFetcher utils.UrlFetcher) (SVGImage, error) {
	// don’t pass data URIs: they are useless for relative URIs anyway.
	if strings.HasPrefix(strings.ToLower(baseURL), "data:") {
		baseURL = ""
	}

	imageLoader := func(url string) (backend.Image, error) {
		return getImageFromUri(urlFetcher, false, url, "", pr.SBoolFloat{})
	}

	var err error
	icon, err := svg.ParseNode(node, baseURL, imageLoader, urlFetcher)
	if err != nil {
		return SVGImage{}, imageLoadingError(err)
	}
	return SVGImage{icon: icon}, nil
}

func (s SVGImage) GetIntrinsicSize(_, fontSize pr.Float) (pr.MaybeFloat, pr.MaybeFloat, pr.MaybeFloat) {
	width, height := s.icon.DisplayedSize()

	var intrinsicWidth, intrinsicHeight, ratio pr.MaybeFloat
	if width.U != svg.Perc {
		intrinsicWidth = pr.Float(width.Resolve(pr.Fl(fontSize), 0))
	}
	if height.U != svg.Perc {
		intrinsicHeight = pr.Float(height.Resolve(pr.Fl(fontSize), 0))
	}

	if intrinsicWidth == nil || intrinsicHeight == nil {
		viewbox := s.icon.ViewBox()
		if viewbox != nil && viewbox.Width != 0 && viewbox.Height != 0 {
			ratio = pr.Float(viewbox.Width / viewbox.Height)
			if pr.Is(intrinsicWidth) {
				intrinsicHeight = intrinsicWidth.V() / ratio.V()
			} else if pr.Is(intrinsicHeight) {
				intrinsicWidth = intrinsicHeight.V() * ratio.V()
			}
		}
	} else if pr.Is(intrinsicWidth) && pr.Is(intrinsicHeight) {
		ratio = intrinsicWidth.V() / intrinsicHeight.V()
	}

	return intrinsicWidth, intrinsicHeight, ratio
}

func (img SVGImage) Draw(dst backend.Canvas, textContext text.TextLayoutContext, concreteWidth, concreteHeight pr.Fl, imageRendering string) {
	img.icon.Draw(dst, concreteWidth, concreteHeight, textContext)
}
