package text

import (
	"github.com/benoitkugler/webrender/utils"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/fontscan"
)

// FontOrigin is a reference to a binary font file, either
// on disk or stored in memory.
type FontOrigin = fontscan.Location

// Font is a font face prepared for the output backend. It is cached by
// [FontConfigurationGotext], so that the same pointer is reused for every
// occurrence of a given font face.
type Font struct {
	Face   *font.Face
	Origin font.FontID
}

func NewFont(face *font.Face, origin font.FontID) *Font {
	return &Font{Face: face, Origin: origin}
}

func (f *Font) Description() FontMeta {
	extents, _ := f.Face.FontHExtents()
	meta := f.Face.Describe()

	out := FontMeta{
		Family: meta.Family,
		Style:  fontStyle(meta.Aspect.Style),
		Weight: int(meta.Aspect.Weight),
	}
	if f.Face.Upem() != 0 {
		unitsPerEm := utils.Fl(f.Face.Upem())
		out.Ascent = extents.Ascender * 1000 / unitsPerEm
		out.Descent = extents.Descender * 1000 / unitsPerEm
	}

	out.IsOpentype = true
	out.IsOpentypeOpentype = f.Face.Flavor == opentype.OpenType

	return out
}

func fontStyle(s font.Style) FontStyle {
	switch s {
	case font.StyleNormal:
		return FSty_Normal
	case font.StyleItalic:
		return FSty_Italic
	default:
		return FSty_Normal
	}
}

type FontMeta struct {
	Family string
	Style  FontStyle
	Weight int

	Ascent  utils.Fl
	Descent utils.Fl

	IsOpentype bool
	// IsOpentype is true for an OpenType file containing a PostScript Type 2 font
	IsOpentypeOpentype bool
}

func (c *FontConfigurationGotext) Intern(face *font.Face, id font.FontID) *Font {
	if c.fontCache == nil {
		c.fontCache = make(map[*font.Font]*Font)
	}
	key := face.Font

	if cached, has := c.fontCache[key]; has {
		return cached
	}

	created := NewFont(face, id)
	c.fontCache[key] = created
	return created
}
