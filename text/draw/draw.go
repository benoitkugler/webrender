// Package draw use a backend and a layout object to
// draw glyphs on the ouput.
package draw

import (
	"github.com/benoitkugler/webrender/backend"
	pr "github.com/benoitkugler/webrender/css/properties"
	"github.com/benoitkugler/webrender/text"
	"github.com/benoitkugler/webrender/utils"
	"github.com/go-text/typesetting/font"
)

// FontCache caches the fonts used during a drawing operation.
// It is keyed on the upstream font face, and is not safe for
// concurrent use: reuse within a single rendering operation is
// supported, sharing a cache between concurrent operations is not.
type FontCache struct {
	fonts map[*font.Font]*gotextFont
}

// NewCache returns a new FontCache.
func NewCache() *FontCache {
	return &FontCache{
		fonts: make(map[*font.Font]*gotextFont),
	}
}

func (c *FontCache) intern(face *font.Face, id font.FontID) *gotextFont {
	key := face.Font

	if cached, has := c.fonts[key]; has {
		return cached
	}

	created := &gotextFont{face: face, id: id}
	c.fonts[key] = created
	return created
}

type Context struct {
	Output    backend.Canvas         // where to draw the text
	Fonts     text.FontConfiguration // used to find fonts
	FontCache *FontCache             // caching of used fonts
}

// CreateFirstLine create the text for the first line of [layout], starting at position `(x,y)`.
// It also register the fonts used with [backend.Canvas.AddFont].
func (ctx Context) CreateFirstLine(layout text.EngineLayout, textOverflow string, blockEllipsis pr.TaggedString, scaleX, x, y, angle pr.Fl,
) backend.TextDrawing {
	if layoutP, ok := layout.(*text.TextLayoutPango); ok {
		return ctx.createFirstLinePango(layoutP, textOverflow, blockEllipsis, scaleX, x, y, angle)
	} else if layoutG, ok := layout.(*text.TextLayoutGotext); ok {
		return ctx.createFirstLineGotext(layoutG, textOverflow, blockEllipsis, scaleX, x, y, angle)
	}
	return backend.TextDrawing{}
}

// DrawEmoji loads and draws `glyph` onto `dst`.
// It may be used by backend implementations to render emojis.
func DrawEmoji(font backend.Font, glyph backend.GID, extents backend.GlyphExtents,
	fontSize, x, y, xAdvance utils.Fl, dst backend.Canvas,
) {
	if pFont, ok := font.(*pangoFont); ok {
		drawEmojiPango(pFont, glyph, extents, fontSize, x, y, xAdvance, dst)
	} else if gFont, ok := font.(*gotextFont); ok {
		drawEmojiGotext(gFont, glyph, extents, fontSize, x, y, xAdvance, dst)
	}
}
