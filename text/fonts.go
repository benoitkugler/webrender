package text

import (
	pr "github.com/benoitkugler/webrender/css/properties"
	"github.com/benoitkugler/webrender/css/validation"
	"github.com/benoitkugler/webrender/text/hyphen"
	"github.com/benoitkugler/webrender/utils"
	"github.com/go-text/typesetting/fontscan"
)

// FontOrigin is a reference to a binary font file, either
// on disk or stored in memory.
type FontOrigin = fontscan.Location

// FontConfiguration holds information about the
// available fonts on the system.
// It is used for text layout at various steps of the rendering process.
//
// It is implemented by the go-text typesetting engine.
type FontConfiguration interface {
	// FontContent returns the content of the given font, which may be needed
	// in the final output.
	FontContent(font FontOrigin) []byte

	// AddFontFace load a font file from an external source, using
	// the given [urlFetcher], which must be valid.
	//
	// It returns the file name of the loaded file.
	AddFontFace(ruleDescriptors validation.FontFaceDescriptors, urlFetcher utils.UrlFetcher) string

	// CanBreakText returns True if there is a line break strictly inside [t], False otherwise.
	// It should return nil if t has length < 2.
	CanBreakText(t []rune) pr.MaybeBool

	// returns the advance of the '0' char, using the font described by the given [style]
	width0(style *TextStyle) pr.Fl
	// returns the height of the 'x' char, using the font described by the given [style]
	heightx(style *TextStyle) pr.Fl
	// returns the height and baseline of a line containing a single space (" ")
	spaceHeight(style *TextStyle) (height, baseline pr.Float)

	splitFirstLine(hyphenCache map[HyphenDictKey]hyphen.Hyphener, text []rune, style *TextStyle,
		maxWidth pr.MaybeFloat, minimum, isLineStart bool) FirstLine
}
