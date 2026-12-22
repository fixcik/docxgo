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

// Borders and shading of a style come in schema order: Word reads pBdr and shd
// before spacing, and the sides of pBdr as top, left, bottom, right.
func TestParagraphStyle_BordersAndShadingAreWritten(t *testing.T) {
	line := func(width, space int) domain.BorderStyle {
		return domain.BorderStyle{Style: domain.BorderSingle, Width: width, Space: space, Color: domain.Color{R: 0x1F, G: 0x38, B: 0x64}}
	}
	frag := styleXML(t, "Custom", customStyle(func(s domain.ParagraphStyle) error {
		if err := s.SetShading(domain.ColorWhite); err != nil {
			return err
		}
		if err := s.SetSpacingBefore(120); err != nil {
			return err
		}
		return s.SetBorders(domain.ParagraphBorders{Top: line(4, 1), Bottom: line(8, 0), Left: line(12, 10), Right: line(16, 31)})
	}))
	pos := 0
	for _, want := range []string{
		`<w:pBdr>`,
		`<w:top w:val="single" w:sz="4" w:space="1" w:color="1F3864">`,
		`<w:left w:val="single" w:sz="12" w:space="10" w:color="1F3864">`,
		`<w:bottom w:val="single" w:sz="8" w:color="1F3864">`,
		`<w:right w:val="single" w:sz="16" w:space="31" w:color="1F3864">`,
		`<w:shd w:val="clear" w:color="auto" w:fill="FFFFFF">`,
		`<w:spacing w:before="120">`,
	} {
		i := strings.Index(frag[pos:], want)
		if i < 0 {
			t.Fatalf("expected %s after offset %d, got:\n%s", want, pos, frag)
		}
		pos += i
	}
}

func TestParagraphStyle_SideWithoutBorderIsOmitted(t *testing.T) {
	frag := styleXML(t, "Custom", customStyle(func(s domain.ParagraphStyle) error {
		return s.SetBorders(domain.ParagraphBorders{Bottom: domain.BorderStyle{Style: domain.BorderSingle, Width: 6}})
	}))
	for _, side := range []string{"<w:top ", "<w:left ", "<w:right "} {
		if strings.Contains(frag, side) {
			t.Errorf("style must not contain %s, got:\n%s", side, frag)
		}
	}
}

func TestParagraphStyle_InvalidBordersAreRejected(t *testing.T) {
	for name, side := range map[string]domain.BorderStyle{
		"negative width": {Style: domain.BorderSingle, Width: -1},
		"negative space": {Style: domain.BorderSingle, Space: -1},
		"space over 31":  {Style: domain.BorderSingle, Space: 32},
	} {
		for i := 0; i < 4; i++ {
			sides := make([]domain.BorderStyle, 4)
			sides[i] = side
			style := NewParagraphStyle("Custom", "Custom")
			err := style.SetBorders(domain.ParagraphBorders{Top: sides[0], Left: sides[1], Bottom: sides[2], Right: sides[3]})
			if err == nil {
				t.Errorf("%s on side %d: SetBorders succeeded, want an error", name, i)
			}
		}
	}
}

func TestParagraphStyle_ShadingIsUnsetByDefault(t *testing.T) {
	style := NewParagraphStyle("Custom", "Custom")
	if fill, ok := style.Shading(); ok {
		t.Errorf("Shading() = %v, true on a new style, want unset", fill)
	}
	if err := style.SetShading(domain.ColorBlack); err != nil {
		t.Fatalf("SetShading: %v", err)
	}
	if fill, ok := style.Shading(); !ok || fill != domain.ColorBlack {
		t.Errorf("Shading() = %v, %v, want black, true", fill, ok)
	}
}

// The space of a table border survives opening and saving the document.
func TestBorderSpace_RoundTripsOnATable(t *testing.T) {
	doc := NewDocument()
	table, err := doc.AddTable(1, 1)
	if err != nil {
		t.Fatalf("AddTable: %v", err)
	}
	want := domain.BorderStyle{Style: domain.BorderSingle, Width: 4, Space: 7, Color: domain.Color{R: 0x33}}
	if err := table.SetBorders(domain.TableLevelBorders{Top: want}); err != nil {
		t.Fatalf("SetBorders: %v", err)
	}
	opened, err := OpenDocumentFromBytes(writeDocx(t, doc))
	if err != nil {
		t.Fatalf("OpenDocumentFromBytes: %v", err)
	}
	if got := opened.Tables()[0].Borders().Top; got != want {
		t.Errorf("top border = %+v, want %+v", got, want)
	}
}
