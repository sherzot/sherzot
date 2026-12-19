package render

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/sherzot/sherzot/internal/application"
)

var ErrSVG = errors.New("invalid preview SVG")

const svgNS = "http://www.w3.org/2000/svg"

// XML validation permits precisely the static visual vocabulary emitted by
// the embedded template. No active, external or user-provided markup.
func ValidateSVG(b []byte) error {
	if len(b) > application.MaxSVG || len(b) == 0 {
		return ErrSVG
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	allowed := map[string]map[string]bool{
		"svg":   {"width": true, "height": true, "viewBox": true, "xmlns": true, "role": true},
		"title": {}, "g": {},
		"rect": {"x": true, "y": true, "width": true, "height": true, "rx": true, "fill": true},
		"text": {"x": true, "y": true, "font-family": true, "font-size": true, "font-weight": true, "fill": true},
	}
	var stack []string
	root := false
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ErrSVG
		}
		switch t := token.(type) {
		case xml.StartElement:
			attrs, ok := allowed[t.Name.Local]
			if !ok || t.Name.Space != svgNS || len(stack) > 4 {
				return ErrSVG
			}
			if len(stack) == 0 {
				if root || t.Name.Local != "svg" {
					return ErrSVG
				}
				root = true
			} else if t.Name.Local == "svg" || stack[len(stack)-1] == "text" || stack[len(stack)-1] == "title" {
				return ErrSVG
			}
			seen := map[string]bool{}
			for _, a := range t.Attr {
				if a.Name.Space != "" || !attrs[a.Name.Local] || seen[a.Name.Local] || !validAttr(t.Name.Local, a.Name.Local, a.Value) {
					return ErrSVG
				}
				seen[a.Name.Local] = true
			}
			if t.Name.Local == "svg" && (!seen["xmlns"] || !seen["width"] || !seen["height"] || !seen["viewBox"]) {
				return ErrSVG
			}
			stack = append(stack, t.Name.Local)
		case xml.EndElement:
			if len(stack) == 0 || t.Name.Space != svgNS || stack[len(stack)-1] != t.Name.Local {
				return ErrSVG
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if strings.TrimSpace(string(t)) != "" && (len(stack) == 0 || (stack[len(stack)-1] != "text" && stack[len(stack)-1] != "title")) {
				return ErrSVG
			}
		default:
			return ErrSVG
		}
	}
	if !root || len(stack) != 0 {
		return ErrSVG
	}
	return nil
}
func validAttr(element, key, value string) bool {
	switch key {
	case "xmlns":
		return element == "svg" && value == svgNS
	case "role":
		return value == "img"
	case "fill":
		if len(value) != 7 || value[0] != '#' {
			return false
		}
		_, err := strconv.ParseUint(value[1:], 16, 24)
		return err == nil
	case "font-family":
		return value == "Arial,Helvetica,sans-serif"
	case "font-weight":
		return value == "400" || value == "700"
	case "viewBox":
		p := strings.Fields(value)
		if len(p) != 4 || p[0] != "0" || p[1] != "0" {
			return false
		}
		for _, v := range p {
			if !boundedNumber(v) {
				return false
			}
		}
		return true
	default:
		return boundedNumber(value)
	}
}
func boundedNumber(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0 && n <= 20000 && strconv.Itoa(n) == s
}
