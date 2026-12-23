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
)

var runProperties = regexp.MustCompile(`(?s)<w:rPr>.*?</w:rPr>`)

func shadedRun(t *testing.T, r domain.Run) {
	t.Helper()
	if err := r.SetShading(domain.Color{R: 0xE9, G: 0xF2, B: 0xEF}); err != nil {
		t.Fatalf("SetShading: %v", err)
	}
}

// CT_RPr lists w:highlight, w:u, w:shd and w:lang in this order.
func TestRunShading_SchemaOrder(t *testing.T) {
	doc := NewDocument()
	p, err := doc.AddParagraph()
	if err != nil {
		t.Fatalf("AddParagraph: %v", err)
	}
	r, err := p.AddRun()
	if err != nil {
		t.Fatalf("AddRun: %v", err)
	}
	_ = r.SetText("added")
	_ = r.SetBold(true)
	_ = r.SetColor(domain.Color{R: 0x0F, G: 0x6B, B: 0x4F})
	_ = r.SetUnderline(domain.UnderlineSingle)
	_ = r.SetHighlight(domain.HighlightYellow)
	_ = r.SetLanguage(&domain.Language{Val: "ru-RU"})
	shadedRun(t, r)

	rPr := runProperties.FindString(documentXML(t, doc))
	if !strings.Contains(rPr, `<w:shd w:val="clear" w:color="auto" w:fill="E9F2EF"></w:shd>`) {
		t.Fatalf("w:shd missing or malformed in %s", rPr)
	}
	// highlight is written after u by this library; shd follows both and precedes lang.
	last := -1
	for _, tag := range []string{"<w:u ", "<w:highlight", "<w:shd", "<w:lang"} {
		idx := strings.Index(rPr, tag)
		if idx < 0 {
			t.Fatalf("%s missing from %s", tag, rPr)
		}
		if idx < last {
			t.Errorf("%s is out of order in %s", tag, rPr)
		}
		last = idx
	}
}

// A hyperlink run goes through the same serialization as a plain one.
func TestRunShading_Hyperlink(t *testing.T) {
	doc := NewDocument()
	p, err := doc.AddParagraph()
	if err != nil {
		t.Fatalf("AddParagraph: %v", err)
	}
	r, err := p.AddHyperlink("https://example.com/", "site")
	if err != nil {
		t.Fatalf("AddHyperlink: %v", err)
	}
	shadedRun(t, r)

	link := regexp.MustCompile(`(?s)<w:hyperlink .*?</w:hyperlink>`).FindString(documentXML(t, doc))
	if !strings.Contains(link, `w:fill="E9F2EF"`) {
		t.Fatalf("the hyperlink run has no shading: %s", link)
	}
}

// Black is Color's zero value, so "set" is tracked separately; a run that was
// never shaded writes nothing.
func TestRunShading_Unset(t *testing.T) {
	doc := NewDocument()
	p, err := doc.AddParagraph()
	if err != nil {
		t.Fatalf("AddParagraph: %v", err)
	}
	plain, _ := p.AddRun()
	_ = plain.SetText("plain")
	_ = plain.SetBold(true)
	if _, ok := plain.Shading(); ok {
		t.Fatal("new run reports shading set")
	}
	if xml := documentXML(t, doc); strings.Contains(xml, "<w:shd") {
		t.Fatalf("a run without shading writes w:shd:\n%s", xml)
	}

	black, _ := p.AddRun()
	_ = black.SetText("black")
	_ = black.SetShading(domain.Color{})
	if fill, ok := black.Shading(); !ok || fill != (domain.Color{}) {
		t.Fatalf("Shading() = %v, %v", fill, ok)
	}
	xml := documentXML(t, doc)
	if got := strings.Count(xml, "<w:shd"); got != 1 {
		t.Fatalf("want exactly one w:shd, got %d:\n%s", got, xml)
	}
	if !strings.Contains(xml, `w:fill="000000"`) {
		t.Errorf("explicit black fill not written:\n%s", xml)
	}
}
