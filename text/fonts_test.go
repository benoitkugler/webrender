package text

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	pr "github.com/benoitkugler/webrender/css/properties"
	"github.com/benoitkugler/webrender/css/validation"
	"github.com/benoitkugler/webrender/utils"
	tu "github.com/benoitkugler/webrender/utils/testutils"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
)

func TestAddFontFace(t *testing.T) {
	fcG := NewFontConfigurationGotext(fontmapGotext)

	url, err := utils.PathToURL("../resources_test/weasyprint.otf")
	tu.AssertNoErr(t, err)
	desc := validation.FontFaceDescriptors{
		Src:        []pr.TaggedString{{Tag: pr.External, S: url}},
		FontFamily: "weasyprint",
	}

	expected, err := os.ReadFile("../resources_test/weasyprint.otf")
	tu.AssertNoErr(t, err)

	filename2 := fcG.AddFontFace(desc, utils.DefaultUrlFetcher)
	if !bytes.Equal(expected, fcG.FontContent(FontOrigin{File: filename2})) {
		t.Fatal()
	}
	face := fcG.resolveFace('a', FontDescription{Family: []string{"weasyprint"}})
	tu.AssertEqual(t, face != nil, true)
	tu.AssertEqual(t, len(fcG.fontsFeatures[face.Font]), 1)
	tu.AssertEqual(t, fcG.fontsFeatures[face.Font][0].String(), "'kern'=1")
}

func TestAddFontFaceAspect(t *testing.T) {
	fcG := NewFontConfigurationGotext(fontmapGotext)

	url, err := utils.PathToURL("../resources_test/weasyprint.otf")
	if err != nil {
		t.Fatal(err)
	}

	desc := validation.FontFaceDescriptors{
		Src:        []pr.TaggedString{{Tag: pr.External, S: url}},
		FontFamily: "weasyprint",
		// provide user metadata
		FontStyle:   "italic",
		FontWeight:  pr.IntString{String: "bold"},
		FontStretch: "condensed",
	}

	_ = fcG.AddFontFace(desc, utils.DefaultUrlFetcher)
	face := fcG.resolveFace('a', FontDescription{Family: []string{"weasyprint"}, Style: FSty_Italic, Weight: 700, Stretch: FStr_Condensed})
	family, aspect := fcG.fm.FontMetadata(face.Font)
	tu.AssertEqual(t, family, "weasyprint")
	tu.AssertEqual(t, aspect, font.Aspect{
		Style:   font.StyleItalic,
		Weight:  font.WeightBold,
		Stretch: font.StretchCondensed,
	})
}

func loadJson(t testing.TB, file string, out interface{}) {
	f, err := os.Open(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	err = json.NewDecoder(f).Decode(out)
	if err != nil {
		t.Fatal(err)
	}
}

// we round to 2 digits and multiply by 100
type metrics struct {
	Heightx          pr.Fl
	Width0           pr.Fl
	Height, Baseline pr.Fl
}

func newMetrics(fc *FontConfigurationGotext, desc FontDescription) metrics {
	style := &TextStyle{FontDescription: desc}
	hx := fc.heightx(style)
	w0 := fc.width0(style)
	height, baseline := fc.spaceHeight(style)
	return metrics{
		utils.RoundPrec(hx, 1),
		utils.RoundPrec(w0, 1),
		utils.RoundPrec(pr.Fl(height), 1),
		utils.RoundPrec(pr.Fl(baseline), 1),
	}
}

type descriptionAndMetrics struct {
	Description FontDescription
	Metrics     metrics
}

func TestMetricsLinuxFonts(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux is required")
	}

	fcGotext := NewFontConfigurationGotext(fontmapGotext)

	var descriptions []descriptionAndMetrics
	loadJson(t, "descriptions_metrics_linux.json", &descriptions)

	for _, test := range descriptions {
		got := newMetrics(fcGotext, test.Description)
		tu.AssertEqual(t, got, test.Metrics)
	}
}

func TestResolveFont(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip()
	}

	for _, test := range []struct {
		query    []string
		resolved string
	}{
		{[]string{"Helvetica"}, "Nimbus Sans"},
		{[]string{"BlinkMacSystemFont", "Helvetica"}, "Nimbus Sans"},
		{[]string{"Times"}, "Nimbus Roman"},
		{[]string{"Mononoki"}, "Noto Sans"},
		{[]string{"serif"}, "Noto Serif"},
	} {
		fm := NewFontConfigurationGotext(fontmapGotext).fm
		fm.SetQuery(fontscan.Query{Families: test.query})
		face := fm.ResolveFace('a')
		tu.AssertEqual(t, face.Font.Describe().Family, test.resolved)
	}
}

func Test_heightx(t *testing.T) {
	fcGotext := NewFontConfigurationGotext(fontmapGotext)

	addWeayprintFont(t, fcGotext)

	style := &TextStyle{FontDescription: FontDescription{
		Family:  []string{"weasyprint"},
		Style:   FSty_Normal,
		Stretch: FStr_Normal,
		Weight:  400,
		Size:    100,
	}}
	h := fcGotext.heightx(style)
	assertApprox(t, pr.Float(h), 79.98, "")

	style.Size = 1000
	h = fcGotext.heightx(style)
	assertApprox(t, pr.Float(h), 799.8, "")
}

func BenchmarkMetrics(b *testing.B) {
	var descriptions []descriptionAndMetrics
	loadJson(b, "descriptions_metrics_linux.json", &descriptions)

	fcGotext := NewFontConfigurationGotext(fontmapGotext)

	b.Run("go-text", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			for _, desc := range descriptions {
				_ = newMetrics(fcGotext, desc.Description)
			}
		}
	})
}

func TestFontCacheIntern(t *testing.T) {
	fc := NewFontConfigurationGotext(fontmapGotext)

	style := pr.InitialValues.Copy()
	style.SetFontFamily(pr.Strings{"weasyprint"})
	style.SetFontSize(pr.FToV(16))
	style.SetWhiteSpace(pr.Normal)
	ts := NewTextStyle(style, false)

	first := fc.WrapWordBreak([]rune("a"), ts, pr.Inf, false)
	layout := first.Layout

	f := layout.Line[0].Face
	if got := fc.Intern(f, font.FontID{File: "font-file"}); got.Face != f {
		t.Fatalf("expected cached font with face %v, got %v", f, got.Face)
	}
	if got := fc.Intern(f, font.FontID{File: "font-file"}); got.Face != f {
		t.Fatalf("expected cached font with face %v, got %v", f, got.Face)
	}
}
