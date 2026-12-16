package draw

import (
	"io"
	"log"
	"testing"

	"github.com/benoitkugler/webrender/backend"
	pr "github.com/benoitkugler/webrender/css/properties"
	"github.com/benoitkugler/webrender/css/validation"
	"github.com/benoitkugler/webrender/text"
	"github.com/benoitkugler/webrender/utils"
	"github.com/go-text/typesetting/fontscan"
)

type fontCacheCanvas struct {
	backend.Canvas
}

func newFontCacheCanvas() backend.Canvas {
	var c fontCacheCanvas
	return &c
}

func (c *fontCacheCanvas) AddFont(f *text.Font, _ []byte) *backend.FontChars {
	return &backend.FontChars{Cmap: make(map[backend.GID][]rune), Extents: make(map[backend.GID]backend.GlyphExtents)}
}

func newFontConfigurationGotext(t *testing.T) *text.FontConfigurationGotext {
	t.Helper()

	fm := fontscan.NewFontMap(log.New(io.Discard, "", 0))
	fc := text.NewFontConfigurationGotext(fm)

	url, err := utils.PathToURL("../../resources_test/weasyprint.otf")
	if err != nil {
		t.Fatalf("failed to resolve font url: %v", err)
	}
	fc.AddFontFace(validation.FontFaceDescriptors{
		Src:        []pr.TaggedString{{Tag: pr.External, S: url}},
		FontFamily: "weasyprint",
	}, utils.DefaultUrlFetcher)

	return fc
}

func newGotextLayout(fc *text.FontConfigurationGotext, content string, fontSize pr.Fl) *text.TextLayoutGotext {
	style := pr.InitialValues.Copy()
	style.SetFontFamily(pr.Strings{"weasyprint"})
	style.SetFontSize(pr.FToV(fontSize))
	style.SetWhiteSpace(pr.Normal)
	ts := text.NewTextStyle(style, false)

	first := fc.WrapWordBreak([]rune(content), ts, pr.Inf, false)
	return first.Layout
}

func TestCreateFirstLineGotextReusesFont(t *testing.T) {
	fc := newFontConfigurationGotext(t)
	canvas := newFontCacheCanvas()

	var firstFont *text.Font

	for _, size := range []pr.Fl{pr.Fl(16), pr.Fl(32)} {
		layout := newGotextLayout(fc, "a", size)
		ctx := Context{Output: canvas, Fonts: fc}
		textDrawing := ctx.CreateFirstLine(layout, "none", pr.TaggedString{Tag: pr.None}, 1, 0, 0, 0)
		if len(textDrawing.Runs) == 0 {
			t.Fatalf("no font run for size %v", size)
		}
		gotextFont := textDrawing.Runs[0].Font
		if gotextFont.Face == nil {
			t.Fatalf("unexpected nil face for size %v", size)
		}
		if firstFont == nil {
			firstFont = gotextFont
			continue
		}
		if gotextFont != firstFont {
			t.Fatalf("expected cached font at size %v, got %v, want %v", size, gotextFont, firstFont)
		}
	}
}
