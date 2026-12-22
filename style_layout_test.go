// SPDX-License-Identifier: MIT
// Copyright (c) 2024-2026 Misael Monterroca
//
// See LICENSE for the full copyright notice, including predecessor authors,
// and CREDITS.md for the project genealogy.

package docx

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mmonterroca/docxgo/v2/domain"
	"github.com/mmonterroca/docxgo/v2/pkg/constants"
)

// styleXML writes a document whose style manager was changed by edit and
// returns the <w:style> element with the given ID.
func styleXML(t *testing.T, styleID string, edit func(domain.StyleManager) error) string {
	t.Helper()
	doc := NewDocument()
	if _, err := doc.AddParagraph(); err != nil {
		t.Fatalf("AddParagraph: %v", err)
	}
	if err := edit(doc.StyleManager()); err != nil {
		t.Fatalf("edit styles: %v", err)
	}
	styles := string(zipPart(t, writeDocx(t, doc), constants.PathStyles))
	re := regexp.MustCompile(`(?s)<w:style [^>]*w:styleId="` + regexp.QuoteMeta(styleID) + `".*?</w:style>`)
	frag := re.FindString(styles)
	if frag == "" {
		t.Fatalf("style %q not found in styles.xml", styleID)
	}
	return frag
}

func customStyle(set func(domain.ParagraphStyle) error) func(domain.StyleManager) error {
	return func(m domain.StyleManager) error {
		style := NewParagraphStyle("Custom", "Custom")
		if err := set(style); err != nil {
			return err
		}
		return m.AddStyle(style)
	}
}

// Layout set on a style is written even when it equals the library default:
// otherwise the style inherits the layout of the style it is based on.
func TestParagraphStyle_LayoutIsWritten(t *testing.T) {
	tests := []struct {
		name string
		set  func(domain.ParagraphStyle) error
		want []string
	}{
		{"line spacing", func(s domain.ParagraphStyle) error { return s.SetLineSpacing(300) }, []string{`w:line="300"`, `w:lineRule="auto"`}},
		{"single line spacing", func(s domain.ParagraphStyle) error { return s.SetLineSpacing(240) }, []string{`w:line="240"`, `w:lineRule="auto"`}},
		{"justified", func(s domain.ParagraphStyle) error { return s.SetAlignment(domain.AlignmentJustify) }, []string{`<w:jc w:val="both">`}},
		{"left", func(s domain.ParagraphStyle) error { return s.SetAlignment(domain.AlignmentLeft) }, []string{`<w:jc w:val="left">`}},
		{
			"no indentation", func(s domain.ParagraphStyle) error { return s.SetIndentation(domain.Indentation{}) },
			[]string{`<w:ind w:left="0" w:right="0" w:firstLine="0">`},
		},
		{
			"hanging", func(s domain.ParagraphStyle) error {
				return s.SetIndentation(domain.Indentation{Left: 720, Hanging: 360})
			},
			[]string{`<w:ind w:left="720" w:right="0" w:hanging="360">`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frag := styleXML(t, "Custom", customStyle(tt.set))
			for _, want := range tt.want {
				if !strings.Contains(frag, want) {
					t.Errorf("expected style to contain %s, got:\n%s", want, frag)
				}
			}
		})
	}
}

func TestParagraphStyle_UnsetLayoutIsOmitted(t *testing.T) {
	frag := styleXML(t, "Custom", customStyle(func(domain.ParagraphStyle) error { return nil }))
	if strings.Contains(frag, "<w:pPr>") {
		t.Errorf("style with nothing set must not contain w:pPr, got:\n%s", frag)
	}
}
