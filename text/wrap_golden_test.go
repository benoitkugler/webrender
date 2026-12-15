package text

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	pr "github.com/benoitkugler/webrender/css/properties"
	tu "github.com/benoitkugler/webrender/utils/testutils"
)

// Golden wrap results, recorded from Pango before its removal.
//
// The file is intentionally normalized: texts and families appear only once,
// cases refer to them by index, and each result is the tuple
// [Length, ResumeAt, Width, Height, Baseline] (in the same order as MaxWidths).
const wrapGoldenFile = "wrap_results_linux.json"

var updateWrapGolden = flag.Bool("update-wrap-golden", false, "regenerate the Pango wrap golden file")

var (
	goldenFamilies  = []string{"Nimbus Sans", "Nimbus Roman", "DejaVu Sans", "Liberation Mono", "Arimo"}
	goldenSizes     = []pr.Fl{12, 13, 16, 18, 32, 33}
	goldenMaxWidths = []pr.Float{-1, 10, 50, 101, 201, 1000} // -1 means no constraint
)

// Samples whose Pango result is not a valid reference. All of them are
// covered by dedicated tests below.
const (
	khmerSample  = "ខ្ញុំអាចញុំកញ្ចក់បាន ដោយគ្មានបញ្ហារ"
	laoSample    = "ຂອ້ຍກິນແກ້ວໄດ້ໂດຍທີ່ມັນບໍ່ໄດ້ເຮັດໃຫ້ຂອ້ຍເຈັບ"
	gothicSample = "𐌼𐌰𐌲 𐌲𐌻𐌴𐍃 𐌹̈𐍄𐌰𐌽, 𐌽𐌹 𐌼𐌹𐍃 𐍅𐌿 𐌽𐌳𐌰𐌽 𐌱𐍂𐌹𐌲𐌲𐌹𐌸."
	miSaveSample = "Mi save kakae glas, hemi no save katem mi."
	jePuisSample = "Je puis mangier del voirre. Ne me nuit."
	siñaSample   = "Siña yo' chumocho krestat, ti ha na'lalamen yo'."
)

func isWrapGoldenException(text string) bool {
	switch text {
	// Handled by dedicated tests below.
	case khmerSample, laoSample, gothicSample,
		miSaveSample, jePuisSample, siñaSample:
		return true
	}
	return false
}

type goldenWrap struct {
	Weight    uint16
	MaxWidths []pr.Float
	Texts     []string
	Families  []string
	Entries   []goldenTextEntry
}

type goldenTextEntry struct {
	Text    int // index into goldenWrap.Texts
	Layouts []goldenLayout
}

type goldenLayout struct {
	Family  int // index into goldenWrap.Families
	Size    pr.Fl
	Results [][5]float64 // Length, ResumeAt, Width, Height, Baseline; index i ↔ MaxWidths[i]
}

func newGoldenResult(line FirstLine) [5]float64 {
	return [5]float64{
		float64(line.Length), float64(line.ResumeAt),
		float64(line.Width), float64(line.Height), float64(line.Baseline),
	}
}

func wrapGoldenStyle(family string, weight uint16, size pr.Fl) *TextStyle {
	return &TextStyle{
		WhiteSpace: pr.Normal,
		FontDescription: FontDescription{
			Family:  []string{family},
			Weight:  weight,
			Size:    size,
			Stretch: FStr_Normal,
		},
	}
}

// -1 -> Inf
func goldenMaxWidth(v pr.Float) pr.Float {
	if v < 0 {
		return pr.Inf
	}
	return pr.Float(v)
}

// TestGenerateGoldenWrap records the Pango reference results.
// Run with `go test ./text -run '^TestGenerateGoldenWrap$' -update-wrap-golden`
// while the Pango engine is still available.
func TestGenerateGoldenWrap(t *testing.T) {
	if !*updateWrapGolden {
		t.Skip("dev only: pass -update-wrap-golden to regenerate")
	}

	fcPango := &FontConfigurationPango{fontmap: fontmapPango}
	const weight = uint16(400)

	out := goldenWrap{
		Weight:    weight,
		MaxWidths: goldenMaxWidths,
		Texts:     nil,
		Families:  goldenFamilies,
	}
	for _, text := range textSamples {
		if isWrapGoldenException(text) {
			continue
		}
		entry := goldenTextEntry{Text: len(out.Texts)}
		out.Texts = append(out.Texts, text)

		for fi, family := range goldenFamilies {
			for _, size := range goldenSizes {
				style := wrapGoldenStyle(family, weight, size)
				layout := goldenLayout{Family: fi, Size: size}
				for _, maxWidth := range goldenMaxWidths {
					var ref FirstLine
					if maxWidth < 0 {
						ref = wrapPango(fcPango, text, style, nil)
					} else {
						ref = wrapPango(fcPango, text, style, maxWidth)
					}
					layout.Results = append(layout.Results, newGoldenResult(ref))
				}
				entry.Layouts = append(entry.Layouts, layout)
			}
		}
		out.Entries = append(out.Entries, entry)
	}

	f, err := os.Create(filepath.Join("testdata", wrapGoldenFile))
	tu.AssertNoErr(t, err)
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent(" ", "")
	tu.AssertNoErr(t, enc.Encode(out))
}

func TestWrap(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("golden was recorded with linux fonts")
	}

	var golden goldenWrap
	loadJson(t, wrapGoldenFile, &golden)
	fcGotext := NewFontConfigurationGotext(fontmapGotext)

	for _, entry := range golden.Entries {
		text := golden.Texts[entry.Text]
		for _, layout := range entry.Layouts {
			family := golden.Families[layout.Family]
			style := wrapGoldenStyle(family, golden.Weight, layout.Size)
			for i, exp := range layout.Results {
				maxWidth := golden.MaxWidths[i]
				got := fcGotext.wrap([]rune(text), style, goldenMaxWidth(maxWidth))
				context := fmt.Sprintf("family=%s size=%v text=%q maxWidth=%v",
					family, layout.Size, text, maxWidth)

				if got.Length != int(exp[0]) {
					t.Errorf("%s Length: expected %v, got %v", context, int(exp[0]), got.Length)
				}
				if got.ResumeAt != int(exp[1]) {
					t.Errorf("%s ResumeAt: expected %v, got %v", context, int(exp[1]), got.ResumeAt)
				}
				assertApprox(t, got.Width, pr.Float(exp[2]), context+" Width")
				assertApprox(t, got.Height, pr.Float(exp[3]), context+" Height")
				assertApprox(t, got.Baseline, pr.Float(exp[4]), context+" Baseline")
			}
		}
	}
}

// TestWrapGothicCombiningMark isolates the one sample where Pango's result
// cannot be used as a reference: the combining diaeresis in "𐌹̈" is itemized
// in its own run (TeX Gyre Heros), and Pango then chooses a later break,
// producing a line wider than the available width (123.7 > 101).
// Removing the combining mark makes both engines agree, so go-text's earlier
// break (which respects maxWidth) is the correct behavior.
func TestWrapGothicCombiningMark(t *testing.T) {
	fcGotext := NewFontConfigurationGotext(fontmapGotext)
	for _, test := range []struct {
		family           string
		size             pr.Fl
		maxWidth, width  pr.Float
		length, resumeAt int
	}{
		{"Nimbus Sans", 16, 101, 66.546875, 8, 9},
		{"Nimbus Roman", 12, 50, 50, 8, 9},
		{"DejaVu Sans", 18, 101, 74.828125, 8, 9},
		{"Arimo", 32, 201, 133.04688, 8, 9},
	} {
		style := wrapGoldenStyle(test.family, 400, test.size)
		line := fcGotext.wrap([]rune(gothicSample), style, test.maxWidth)
		context := fmt.Sprintf("family=%s size=%v maxWidth=%v", test.family, test.size, test.maxWidth)

		if line.Length != test.length || line.ResumeAt != test.resumeAt {
			t.Errorf("%s: expected Length=%d ResumeAt=%d, got Length=%d ResumeAt=%d",
				context, test.length, test.resumeAt, line.Length, line.ResumeAt)
		}
		assertApprox(t, line.Width, test.width, context+" Width")
		if line.Width > test.maxWidth+0.001 {
			t.Errorf("%s: line is wider than maxWidth: %v", context, line.Width)
		}
	}
}

// TestWrapBoundaryCases isolates the three cases where Pango and go-text
// disagree by one word because the next word makes the line width land
// exactly on maxWidth. Pango leaves that word for the next line, while
// go-text keeps it (the result still fits), which is also valid per CSS.
func TestWrapBoundaryCases(t *testing.T) {
	fcGotext := NewFontConfigurationGotext(fontmapGotext)
	for _, test := range []struct {
		text             string
		family           string
		size             pr.Fl
		maxWidth, width  pr.Float
		length, resumeAt int
	}{
		{miSaveSample, "Nimbus Sans", 18, 201, 157.01562, 19, 20},
		{jePuisSample, "DejaVu Sans", 13, 101, 101, 15, 16},
		{siñaSample, "Arimo", 12, 101, 101, 17, 18},
	} {
		style := wrapGoldenStyle(test.family, 400, test.size)
		line := fcGotext.wrap([]rune(test.text), style, test.maxWidth)
		context := fmt.Sprintf("family=%s size=%v maxWidth=%v text=%q",
			test.family, test.size, test.maxWidth, test.text)

		if line.Length != test.length || line.ResumeAt != test.resumeAt {
			t.Errorf("%s: expected Length=%d ResumeAt=%d, got Length=%d ResumeAt=%d",
				context, test.length, test.resumeAt, line.Length, line.ResumeAt)
		}
		assertApprox(t, line.Width, test.width, context+" Width")
		if line.Width > test.maxWidth+0.001 {
			t.Errorf("%s: line is wider than maxWidth: %v", context, line.Width)
		}
	}
}

// TestWrapKhmerFontFallback covers the Khmer sample, excluded from the Pango
// golden because the two engines resolve different fonts for it: go-text
// falls back to Noto Sans Khmer / Noto Looped Thai (several runs) where Pango
// uses Khmer OS. These are go-text's reference values on the linux font set.
func TestWrapKhmerFontFallback(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("values depend on the linux test fonts")
	}

	fcGotext := NewFontConfigurationGotext(fontmapGotext)
	for _, test := range []struct {
		family           string
		size             pr.Fl
		maxWidth, width  pr.Float
		length, resumeAt int
	}{
		{"Nimbus Sans", 12, pr.Inf, 189.70312, 35, -1},
		{"Nimbus Sans", 12, 101, 99.890625, 20, 21},
		{"DejaVu Sans", 16, 201, 133.23438, 20, 21},
		{"Liberation Mono", 12, pr.Inf, 164.57812, 35, -1},
		{"Liberation Mono", 12, 101, 90.828125, 20, 21},
	} {
		style := wrapGoldenStyle(test.family, 400, test.size)
		line := fcGotext.wrap([]rune(khmerSample), style, test.maxWidth)
		context := fmt.Sprintf("family=%s size=%v maxWidth=%v", test.family, test.size, test.maxWidth)

		if line.Length != test.length || line.ResumeAt != test.resumeAt {
			t.Errorf("%s: expected Length=%d ResumeAt=%d, got Length=%d ResumeAt=%d",
				context, test.length, test.resumeAt, line.Length, line.ResumeAt)
		}
		assertApprox(t, line.Width, test.width, context+" Width")
		if test.maxWidth != pr.Inf && line.Width > test.maxWidth+0.001 {
			t.Errorf("%s: line is wider than maxWidth: %v", context, line.Width)
		}
	}
}

// TestWrapLaoNoBreak covers the Lao sample, excluded from the Pango golden
// because Pango selects a different fallback font. Unlike the Gothic sample,
// the line exceeding maxWidth is expected here: this text has no Unicode word
// boundaries, so there is no valid break point and the line must stay whole.
func TestWrapLaoNoBreak(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("values depend on the linux test fonts")
	}

	fcGotext := NewFontConfigurationGotext(fontmapGotext)
	for _, test := range []struct {
		family          string
		size            pr.Fl
		maxWidth, width pr.Float
	}{
		{"Nimbus Sans", 12, pr.Inf, 225.5625},
		{"Nimbus Sans", 12, 50, 225.5625},
		{"Liberation Mono", 12, pr.Inf, 206.78125},
		{"Liberation Mono", 12, 101, 206.78125},
	} {
		style := wrapGoldenStyle(test.family, 400, test.size)
		line := fcGotext.wrap([]rune(laoSample), style, test.maxWidth)
		context := fmt.Sprintf("family=%s size=%v maxWidth=%v", test.family, test.size, test.maxWidth)

		if line.Length != len([]rune(laoSample)) || line.ResumeAt != -1 {
			t.Errorf("%s: expected an unbroken line, got Length=%d ResumeAt=%d",
				context, line.Length, line.ResumeAt)
		}
		assertApprox(t, line.Width, test.width, context+" Width")
	}
}
