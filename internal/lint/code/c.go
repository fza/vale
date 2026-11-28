package code

import (
	"regexp"

	"github.com/vale-cli/vale/v3/internal/core"
)

func C() *Language {
	return &Language{
		Delims:     regexp.MustCompile(`//|/\*|\*/`),
		Prefix:     cStylePrefix,
		Grammar:    "c",
		CodeFrames: [][2]string{{"", ""}, {"void _() {\n", "\n}"}},
		Queries: []core.Scope{
			{Name: "", Expr: "(comment) @comment", Type: ""},
		},
		Padding:       cStyle,
		Directive:     cDirective,
		OpensWithName: true,
	}
}
