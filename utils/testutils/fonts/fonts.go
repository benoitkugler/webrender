package fonts

import (
	"fmt"
	"log"

	"github.com/benoitkugler/webrender/html/tree"
	resourcestest "github.com/benoitkugler/webrender/resources_test"
	"github.com/benoitkugler/webrender/text"
	"github.com/benoitkugler/webrender/utils"
	"github.com/go-text/typesetting/fontscan"
)

// FontConfig is loaded with [UAStylesheet]
var FontConfig *text.FontConfigurationGotext

func init() {
	fontmapGotext := fontscan.NewFontMap(log.Default())
	err := fontmapGotext.UseSystemFonts("../../text/testdata")
	if err != nil {
		panic(fmt.Errorf("loading system fonts: %w", err))
	}
	FontConfig = text.NewFontConfigurationGotext(fontmapGotext)
}

func UAStylesheet(baseURL string) tree.CSS {
	out, err := tree.NewCSSExt(utils.InputString(resourcestest.TestUACSS), baseURL, FontConfig)
	if err != nil {
		panic(fmt.Sprintf("invalid embedded stylesheet: %s", err))
	}
	return out
}
