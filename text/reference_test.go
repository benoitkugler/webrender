package text

import (
	"runtime"
	"testing"

	pr "github.com/benoitkugler/webrender/css/properties"
)

// Reference values for the tests that had no independent expectations,
// recorded from the former Pango engine (word boundaries from go-text, as
// Pango's were not deterministic). Like the other font-dependent goldens,
// this is linux-only.
const referenceValuesFile = "reference_linux.json"

type referenceValues struct {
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

func loadReferenceValues(t testing.TB) referenceValues {
	if runtime.GOOS != "linux" {
		t.Skip("reference values were recorded with linux fonts")
	}
	var ref referenceValues
	loadJson(t, referenceValuesFile, &ref)
	return ref
}

func gotextFaceRuns(fc *FontConfigurationGotext, text string, style *TextStyle) []faceRunReference {
	var out []faceRunReference
	for _, run := range resolveFaceGotext(fc, text, style) {
		out = append(out, faceRunReference{run.offset, run.length, run.face})
	}
	return out
}
