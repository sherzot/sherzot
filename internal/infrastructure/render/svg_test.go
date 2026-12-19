package render

import (
	"github.com/sherzot/sherzot/internal/application"
	"strings"
	"testing"
)

const svgGood = `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 20 20" role="img"><title>Safe</title><rect x="0" y="0" width="20" height="20" rx="1" fill="#123456"/><text x="1" y="2" font-family="Arial,Helvetica,sans-serif" font-size="10" font-weight="400" fill="#123456">A &amp; B</text></svg>`

func TestSVGValidation(t *testing.T) {
	if e := ValidateSVG([]byte(svgGood)); e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{
		"", strings.Repeat("x", application.MaxSVG+1), "<svg", "<x/>", svgGood + svgGood,
		strings.Replace(svgGood, "<title>", "<script>", 1), strings.Replace(svgGood, "<title>", "<foreignObject>", 1),
		strings.Replace(svgGood, "<rect ", "<rect onload=\"x\" ", 1), strings.Replace(svgGood, "<rect ", "<rect href=\"https://example.org\" ", 1),
		strings.Replace(svgGood, "#123456", "url(http://example.org)", 1), strings.Replace(svgGood, "#123456", "#gggggg", 1),
		strings.Replace(svgGood, "viewBox=\"0 0 20 20\"", "viewBox=\"0 0 20\" ", 1),
		strings.Replace(svgGood, "viewBox=\"0 0 20 20\"", "viewBox=\"1 0 20 20\" ", 1),
		strings.Replace(svgGood, "width=\"20\"", "width=\"-1\" ", 1), strings.Replace(svgGood, "width=\"20\"", "width=\"999999\" ", 1),
		strings.Replace(svgGood, "font-family=\"Arial,Helvetica,sans-serif\"", "font-family=\"external\" ", 1),
		strings.Replace(svgGood, "font-weight=\"400\"", "font-weight=\"800\" ", 1),
		strings.Replace(svgGood, "role=\"img\"", "role=\"script\" ", 1),
		strings.Replace(svgGood, "width=\"20\"", "width=\"20\" width=\"20\"", 1),
		strings.Replace(svgGood, "width=\"20\"", "", 1), strings.Replace(svgGood, "<title>Safe</title>", "raw", 1),
		strings.Replace(svgGood, "<title>Safe</title>", "<title><g/></title>", 1),
		"<!DOCTYPE svg [<!ENTITY external SYSTEM \"file:///etc/passwd\">]>" + svgGood,
		"<?xml version=\"1.0\"?>" + svgGood, "<!-- hi -->" + svgGood,
	} {
		if ValidateSVG([]byte(s)) == nil {
			t.Fatalf("unsafe SVG accepted %.100s", s)
		}
	}
	if err := ValidateSVG([]byte(strings.Replace(svgGood, "<title>Safe</title>", "<g><g><g><g><g/></g></g></g></g>", 1))); err == nil {
		t.Fatal("nesting")
	}
}
