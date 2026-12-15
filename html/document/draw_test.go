package document

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"
	"text/template"
	"time"

	"github.com/benoitkugler/webrender/html/tree"
	"github.com/benoitkugler/webrender/logger"
	"github.com/benoitkugler/webrender/text"
	"github.com/benoitkugler/webrender/utils"
	tu "github.com/benoitkugler/webrender/utils/testutils"
	"github.com/benoitkugler/webrender/utils/testutils/fonts"
	"github.com/benoitkugler/webrender/utils/testutils/tracer"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
)

var fc = fonts.FontConfig

func TestStacking(t *testing.T) {
	var s StackingContext
	if s.Type().IsClassical() {
		t.Fatal("should not be a classical box")
	}
}

func TestSVG(t *testing.T) {
	tmp := headerSVG + crop + cross
	tp := template.Must(template.New("svg").Parse(tmp))
	if err := tp.Execute(io.Discard, svgArgs{}); err != nil {
		t.Fatal(err)
	}
}

func TestWriteSimpleDocument(t *testing.T) {
	htmlContent := `      
	<style>
		@page { @top-left  { content: "[" string(left) "]" } }
		p { page-break-before: always }
		.initial { string-set: left "initial" }
		.empty   { string-set: left ""        }
		.space   { string-set: left " "       }
	</style>

	<p class="initial">Initial</p>
	<p class="empty">Empty</p>
	<p class="space">Space</p>
	`

	doc, err := tree.NewHTML(utils.InputString(htmlContent), "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	finalDoc := Render(doc, nil, true, fc)
	finalDoc.Write(tracer.NewDrawerNoOp(), 1, nil)
}

func TestWriteDocument(t *testing.T) {
	doc, err := tree.NewHTML(utils.InputFilename("../../resources_test/acid2-test.html"), "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	finalDoc := Render(doc, nil, true, fc)
	finalDoc.Write(tracer.NewDrawerNoOp(), 1, nil)
}

func TestCrash(t *testing.T) {
	doc, err := tree.NewHTML(utils.InputFilename("../../resources_test/preserveAspectRatio.html"), "https://developer.mozilla.org/en-US/docs/Web/SVG/Attribute/preserveAspectRatio", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	finalDoc := Render(doc, nil, true, fc)
	finalDoc.Write(tracer.NewDrawerNoOp(), 1, nil)
}

func renderUrl(t testing.TB, url string) {
	doc, err := tree.NewHTML(utils.InputUrl(url), "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	finalDoc := Render(doc, nil, true, fc)
	finalDoc.Write(tracer.NewDrawerNoOp(), 1, nil)
}

func TestRealPage(t *testing.T) {
	t.Skip()

	logger.WarningLogger.SetOutput(io.Discard)
	defer logger.WarningLogger.SetOutput(os.Stdout)

	renderUrl(t, "http://www.google.com")
	renderUrl(t, "https://weasyprint.org/")
	renderUrl(t, "https://en.wikipedia.org/wiki/Go_(programming_language)") // rather big document
	renderUrl(t, "https://golang.org/doc/go1.17")                           // slow because of text layout
	renderUrl(t, "https://github.com/Kozea/WeasyPrint")
	// renderUrl(t, "https://developer.mozilla.org/en-US/docs/Web/SVG/Attribute/preserveAspectRatio") // large page, very slow !
}

func BenchmarkRender(b *testing.B) {
	logger.ProgressLogger.SetOutput(io.Discard)
	logger.WarningLogger.SetOutput(io.Discard)
	defer func() {
		logger.WarningLogger.SetOutput(os.Stdout)
		logger.ProgressLogger.SetOutput(os.Stdout)
	}()

	doc, err := tree.NewHTML(utils.InputFilename("../../resources_test/acid2-test.html"), "", nil, "")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		out := Render(doc, nil, true, fc)
		out.Write(tracer.NewDrawerNoOp(), 1, nil)
	}
}

func BenchmarkRenderText(b *testing.B) {
	logger.ProgressLogger.SetOutput(io.Discard)
	logger.WarningLogger.SetOutput(io.Discard)
	defer func() {
		logger.WarningLogger.SetOutput(os.Stdout)
		logger.ProgressLogger.SetOutput(os.Stdout)
	}()

	doc, err := tree.NewHTML(utils.InputFilename("testdata/go1.17.html"), "", nil, "")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		out := Render(doc, nil, true, fc)
		out.Write(tracer.NewDrawerNoOp(), 1, nil)
	}
}

func TestLeaderCrash(t *testing.T) {
	input := `
	<style>
		@font-face {src: url(../../resources_test/weasyprint.otf); font-family: weasyprint}
		@page {
		background: white;
		size: 16px 6px;
		}
		body {
		color: red;
		counter-reset: count;
		direction: rtl;
		font-family: weasyprint;
		font-size: 2px;
		line-height: 1;
		}
		div::after {
		color: blue;
		/* RTL Mark used in second space */
		content: ' ' leader(dotted) '\u200f ' counter(count, lower-roman);
		counter-increment: count;
		}
  	</style>
	<div>a</div>
	<div>bb</div>
	<div>c</div>`
	doc, err := tree.NewHTML(utils.InputString(input), ".", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	doc.UAStyleSheet = fonts.UAStylesheet(".")
	finalDoc := Render(doc, nil, true, fc)
	finalDoc.Write(tracer.NewDrawerNoOp(), 4./30, nil)
}

func TestGlyphWidths(t *testing.T) {
	// glyph widths are advance widths (not ink widths), in thousandths of em,
	// whatever the units per em of the font (1024 for weasyprint, 1000 for Ahem)
	doc, err := tree.NewHTML(utils.InputString(`
	<style>@font-face { src: url(AHEM____.TTF); font-family: ahem }</style>
	<p style="font-family: weasyprint">a b</p>
	<p style="font-family: ahem">a b</p>
	`), baseUrl, nil, "")
	tu.AssertNoErr(t, err)
	doc.UAStyleSheet = fonts.UAStylesheet(baseUrl)
	finalDoc := Render(doc, nil, false, fc)
	var rec recordingDrawer
	finalDoc.Write(&rec, 1, nil)

	upems := map[uint16]bool{}
	for _, f := range rec.fonts {
		face, err := font.ParseTTF(bytes.NewReader(f.content))
		tu.AssertNoErr(t, err)
		upems[face.Upem()] = true
		for gid, extents := range f.chars.Extents {
			advance := int(face.HorizontalAdvance(font.GID(gid)) * 1000 / float32(face.Upem()))
			if extents.Width != advance {
				t.Errorf("glyph %d: expected width %d, got %d", gid, advance, extents.Width)
			}
		}
	}
	if !upems[1000] || !upems[1024] {
		t.Fatalf("expected fonts with 1000 and 1024 units per em, got %v", upems)
	}
}

// drawAllTexts renders input and returns the drawn texts, in order.
func drawAllTexts(t *testing.T, input string) (out []string) {
	t.Helper()
	doc, err := tree.NewHTML(utils.InputString(input), baseUrl, nil, "")
	tu.AssertNoErr(t, err)
	doc.UAStyleSheet = fonts.UAStylesheet(baseUrl)
	finalDoc := Render(doc, nil, false, fc)
	var rec recordingDrawer
	finalDoc.Write(&rec, 1, nil)
	for _, batch := range rec.texts {
		for _, td := range batch {
			out = append(out, string(td.Text))
		}
	}
	return out
}

func TestBlockEllipsisHyphenation(t *testing.T) {
	// With line-clamp, a last line that was hyphenated during layout must
	// have its trailing hyphenated fragment removed before the ellipsis is
	// appended, unless it is the only word (mirrors the former Pango drawer).
	for _, test := range []struct {
		name  string
		input string
		want  []string
	}{
		{
			name: "hyphenated fragment removed",
			input: `
			<style>@font-face {src: url(weasyprint.otf); font-family: weasyprint}</style>
			<html style="width: 5em; font-family: weasyprint" lang="fr">
			<body style="hyphens: auto; hyphenate-character: '!'; line-clamp: 1">mmmmm hyphénation</body>`,
			want: []string{"mmmmm…"},
		},
		{
			name: "single hyphenated word kept",
			input: `
			<style>@font-face {src: url(weasyprint.otf); font-family: weasyprint}</style>
			<html style="width: 5em; font-family: weasyprint" lang="fr">
			<body style="hyphens: manual; hyphenate-character: '!'; line-clamp: 1">hyphé&shy;ation hyphénation</body>`,
			want: []string{"hyphé­!…"},
		},
		{
			name: "no hyphenation",
			input: `
			<style>@font-face {src: url(weasyprint.otf); font-family: weasyprint}</style>
			<html style="width: 5em; font-family: weasyprint">
			<body style="line-clamp: 1">aaa bbb ccc ddd eee fff ggg</body>`,
			want: []string{"aaa…"},
		},
		{
			name: "empty hyphenate-character",
			input: `
			<style>@font-face {src: url(weasyprint.otf); font-family: weasyprint}</style>
			<html style="width: 5em; font-family: weasyprint" lang="fr">
			<body style="hyphens: auto; hyphenate-character: ''; line-clamp: 1">hyphénation hyphénation</body>`,
			want: []string{"hyphé…"},
		},
		{
			name: "multi-rune hyphenate-character",
			input: `
			<style>@font-face {src: url(weasyprint.otf); font-family: weasyprint}</style>
			<html style="width: 5em; font-family: weasyprint" lang="fr">
			<body style="hyphens: auto; hyphenate-character: 'ù ù'; line-clamp: 1">hyphénation hyphénation</body>`,
			want: []string{"hyù…"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := drawAllTexts(t, test.input)
			if len(got) != len(test.want) {
				t.Fatalf("expected %v, got %v", test.want, got)
			}
			for i := range got {
				if got[i] != test.want[i] {
					t.Errorf("text %d: expected %q, got %q", i, test.want[i], got[i])
				}
			}
		})
	}
}

func TestDebug(t *testing.T) {
	// t.Skip("dev only test")

	input := `
    <style>
        @font-face { src: url(../resources_test/weasyprint.otf); font-family: weasyprint }
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="2.5" font-family="weasyprint" font-size="2"
              fill="transparent" stroke="blue" stroke-width="2">
          A B C
        </text>
      </svg>
    `

	parsedHTML, err := tree.NewHTML(utils.InputString(input), baseUrl, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	parsedHTML.UAStyleSheet = fonts.UAStylesheet(baseUrl)
	finalDoc := Render(parsedHTML, nil, false, fc)
	var rec recordingDrawer
	finalDoc.Write(&rec, 4./30, nil)
	for _, text := range rec.texts {
		for _, runs := range text {
			fmt.Println("runs position :", runs.Matrix())
			for _, r := range runs.Runs {
				fmt.Println("font", r.Font.Origin(), "glyphs", r.Glyphs)
			}
		}
	}
}

func BenchmarkRenderAttestation(b *testing.B) {
	logger.ProgressLogger.SetOutput(io.Discard)
	logger.WarningLogger.SetOutput(io.Discard)
	defer func() {
		logger.WarningLogger.SetOutput(os.Stdout)
		logger.ProgressLogger.SetOutput(os.Stdout)
	}()

	doc, err := tree.NewHTML(utils.InputFilename("../../resources_test/modele.html"), "", nil, "")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		out := Render(doc, nil, true, fc)
		out.Write(tracer.NewDrawerNoOp(), 1, nil)
	}
}

func TestLayoutTime(t *testing.T) {
	t.Skip("dev only test")
	logger.ProgressLogger.SetOutput(io.Discard)
	logger.WarningLogger.SetOutput(io.Discard)
	defer func() {
		logger.WarningLogger.SetOutput(os.Stdout)
		logger.ProgressLogger.SetOutput(os.Stdout)
	}()

	fm := fontscan.NewFontMap(nil)
	fm.UseSystemFonts(os.TempDir())
	fcGotext := text.NewFontConfigurationGotext(fm)

	doc, err := tree.NewHTML(utils.InputFilename("testdata/fiche_sanitaire.html"), baseUrl, nil, "")
	if err != nil {
		t.Fatal(err)
	}

	ti := time.Now()
	_ = Render(doc, nil, true, fc)
	fmt.Println(time.Since(ti))

	ti = time.Now()
	_ = Render(doc, nil, true, fcGotext)
	fmt.Println(time.Since(ti))
}

func BenchmarkDraw(b *testing.B) {
	logger.ProgressLogger.SetOutput(io.Discard)
	logger.WarningLogger.SetOutput(io.Discard)
	defer func() {
		logger.WarningLogger.SetOutput(os.Stdout)
		logger.ProgressLogger.SetOutput(os.Stdout)
	}()

	fm := fontscan.NewFontMap(nil)
	fm.UseSystemFonts(os.TempDir())
	fcGotext := text.NewFontConfigurationGotext(fm)

	doc, err := tree.NewHTML(utils.InputFilename("testdata/fiche_sanitaire_1.html"), baseUrl, nil, "")
	if err != nil {
		b.Fatal(err)
	}

	b.Run("gotext", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = Render(doc, nil, true, fcGotext)
		}
	})

	// b.Run("pango", func(b *testing.B) {
	// 	b.ResetTimer()
	// 	for i := 0; i < b.N; i++ {
	// 		_ = Render(doc, nil, true, fc)
	// 	}
	// })
}
