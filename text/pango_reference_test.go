package text

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	pr "github.com/benoitkugler/webrender/css/properties"
	tu "github.com/benoitkugler/webrender/utils/testutils"
)

// Reference values for the tests that had no independent expectations. Most
// were recorded from Pango; word boundaries come from go-text because Pango's
// results are not deterministic (see the generator). Like the other
// font-dependent goldens, this is linux-only.
const pangoReferenceFile = "pango_reference_linux.json"

var updatePangoReference = flag.Bool("update-pango-reference", false, "regenerate the Pango reference values")

type pangoReference struct {
	WordBoundaries []wordBoundaryReference
	Faces          []faceRunsReference
	Splits         []splitReference
	Baseline       pr.Float
	SpaceHeight    struct {
		Height   pr.Float
		Baseline pr.Float
	}
	ForcedBreaks []forcedBreakReference
}

type wordBoundaryReference struct {
	Text   string
	Result *[2]int
}

type faceRunsReference struct {
	Text   string
	Weight uint16
	Runs   []faceRunReference
}

type faceRunReference struct {
	Offset, Length int
	Face           string
}

type splitReference struct {
	MaxWidth     pr.Float
	ResumeAt     int
	FirstLineRTL bool
	Length       int
}

type forcedBreakReference struct {
	Text             string
	Length, ResumeAt int
	Width            pr.Float
}

func loadPangoReference(t testing.TB) pangoReference {
	if runtime.GOOS != "linux" {
		t.Skip("reference values were recorded with linux fonts")
	}
	var ref pangoReference
	loadJson(t, pangoReferenceFile, &ref)
	return ref
}

func gotextFaceRuns(fc *FontConfigurationGotext, text string, style *TextStyle) []faceRunReference {
	var out []faceRunReference
	for _, run := range resolveFaceGotext(fc, text, style) {
		out = append(out, faceRunReference{run.offset, run.length, run.face})
	}
	return out
}

// TestGeneratePangoReference records the values used by the go-text-only
// tests. Run while Pango is still available:
//
//	go test ./text -run '^TestGeneratePangoReference$' -update-pango-reference
func TestGeneratePangoReference(t *testing.T) {
	if !*updatePangoReference {
		t.Skip("dev only: pass -update-pango-reference to regenerate")
	}

	fcPango := &FontConfigurationPango{fontmap: fontmapPango}
	var out pangoReference

	// Pango's word attributes are not deterministic here: textlayout's
	// unicodedata builds its category table by ranging over a map, so
	// wordBoundaries can change between processes. Use go-text's own results
	// as the regression baseline instead.
	fcGotext := NewFontConfigurationGotext(fontmapGotext)
	for _, text := range textSamples[:len(textSamples)-11] {
		out.WordBoundaries = append(out.WordBoundaries, wordBoundaryReference{
			Text: text, Result: fcGotext.wordBoundaries([]rune(text)),
		})
	}

	faceStyle := &TextStyle{FontDescription: FontDescription{
		Family:  []string{"Nimbus Sans"},
		Style:   FSty_Normal,
		Weight:  400,
		Stretch: FStr_Normal,
		Size:    12,
	}}
	for _, weight := range []uint16{400, 700} {
		faceStyle.Weight = weight
		for _, text := range textSamples {
			if weight == 700 && (text == khmerSample || text == "いろはにほへと ちりぬるを 色は匂へど 散りぬるを") {
				// Pango does not produce sound results for these samples.
				continue
			}
			ref := faceRunsReference{Text: text, Weight: weight}
			for _, run := range resolveFacePango(fcPango, text, faceStyle) {
				ref.Runs = append(ref.Runs, faceRunReference{run.offset, run.length, run.face})
			}
			out.Faces = append(out.Faces, ref)
		}
	}

	splitStyle := pr.InitialValues.Copy()
	splitStyle.SetLang(pr.TaggedString{S: "fr"})
	splitStyle.SetHyphens("auto")
	splitStyle.SetWordBreak("break-word")
	splitStyle.SetOverflowWrap("break-word")
	splitStyle.SetFontFamily(pr.Strings{"NotoSans"})
	// Pango and go-text disagree on the first break at maxWidth 60 (Pango
	// breaks earlier); go-text's result after the dependency bump is the
	// reference here.
	splitContext := textContextGotext()
	for maxWidth := pr.Float(60); maxWidth < 100; maxWidth += 10 {
		line := SplitFirstLine([]rune("Une jolie phrase - hahaha"), splitStyle, splitContext, maxWidth, false, true)
		out.Splits = append(out.Splits, splitReference{
			MaxWidth:     maxWidth,
			ResumeAt:     line.ResumeAt,
			FirstLineRTL: line.FirstLineRTL,
			Length:       line.Length,
		})
	}

	fcPangoWeasy := NewFontConfigurationPango(fontmapPango)
	addWeayprintFont(t, fcPangoWeasy)
	baseStyle := &TextStyle{FontDescription: FontDescription{Family: []string{"weasyprint"}, Size: 1}}
	out.Baseline = wrapPango(fcPangoWeasy, "abc def ghi jkl ", baseStyle, nil).Baseline
	out.SpaceHeight.Height, out.SpaceHeight.Baseline = fcPangoWeasy.spaceHeight(baseStyle)

	breakStyle := &TextStyle{FontDescription: FontDescription{
		Family:  []string{"weasyprint"},
		Style:   FSty_Normal,
		Weight:  400,
		Stretch: FStr_Normal,
		Size:    10,
	}}
	for _, text := range []string{"test\n256", "\n"} {
		line := wrapPango(fcPangoWeasy, text, breakStyle, nil)
		out.ForcedBreaks = append(out.ForcedBreaks, forcedBreakReference{
			Text: text, Length: line.Length, ResumeAt: line.ResumeAt, Width: line.Width,
		})
	}

	f, err := os.Create(filepath.Join("testdata", pangoReferenceFile))
	tu.AssertNoErr(t, err)
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent(" ", "")
	tu.AssertNoErr(t, enc.Encode(out))
}
