package service

import (
	"encoding/xml"
	"io"
	"regexp"
	"strconv"
	"strings"
)

const maxAnimationBytes = 512 << 10
const svgNS = "http://www.w3.org/2000/svg"

var (
	checkSVGTags     = regexp.MustCompile(`^(svg|g|path|rect|circle|ellipse|line|polygon|polyline|animate|animateTransform|animateMotion|set|desc|title|defs|linearGradient|radialGradient|stop|clipPath)$`)
	checkSVGAttr     = regexp.MustCompile(`^(id|version|class|role|aria-label|aria-hidden|focusable|viewBox|width|height|preserveAspectRatio|x|y|x1|y1|x2|y2|cx|cy|r|rx|ry|fx|fy|d|points|transform|fill|fill-rule|fill-opacity|stroke|stroke-width|stroke-opacity|stroke-linecap|stroke-linejoin|stroke-dasharray|stroke-dashoffset|stroke-miterlimit|opacity|clip-path|offset|stop-color|stop-opacity|gradientUnits|gradientTransform|attributeName|attributeType|path|rotate|type|values|keyPoints|keyTimes|keySplines|calcMode|from|to|by|dur|begin|repeatCount|repeatDur|accumulate|additive|pathLength|vector-effect|clip-rule|clipPathUnits|color|paint-order|shape-rendering|spreadMethod|transform-origin|transform-box)$`)
	checkAnimateAttr = regexp.MustCompile(`^(transform|x|y|cx|cy|x1|y1|x2|y2|r|rx|ry|d|points|opacity|stroke-dashoffset|fill-opacity|stroke-opacity|stroke-width|fill|stroke|visibility)$`)
	checkSVGRef      = regexp.MustCompile(`^url\(#[A-Za-z_][A-Za-z0-9_-]*\)$`)
	checkDuration    = regexp.MustCompile(`^([0-9]+(?:\.[0-9]*)?|\.[0-9]+)(m?s)$`)
)

// Only a bounded, self-contained SVG subset can be replayed. The UI additionally
// renders it in an image context, never as HTML or an interactive document.
func checkAnimation(text string) (string, bool) {
	first, last := strings.Index(text, "<svg"), strings.LastIndex(text, "</svg>")
	if first < 0 || last <= first || last+6-first > maxAnimationBytes {
		return "", false
	}
	art := text[first : last+6]
	if n := strings.IndexByte(art, '>'); n > 3 && !strings.Contains(art[:n], "xmlns") && (art[4] == ' ' || art[4] == '>' || art[4] == '\n') {
		art = "<svg xmlns=\"" + svgNS + "\"" + art[4:]
	}
	if len(art) > maxAnimationBytes {
		return "", false
	}
	d := xml.NewDecoder(strings.NewReader(art))
	depth, nodes, motion := 0, 0, 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false
		}
		switch v := tok.(type) {
		case xml.StartElement:
			tag := v.Name.Local
			nodes++
			if nodes > 1200 || depth > 32 || !checkSVGTags.MatchString(tag) || v.Name.Space != svgNS || (tag == "svg") != (nodes == 1) || (depth == 0 && nodes > 1) {
				return "", false
			}
			depth++
			var attr, dur string
			if len(v.Attr) > 64 {
				return "", false
			}
			seen := make(map[xml.Name]bool, len(v.Attr))
			for _, a := range v.Attr {
				name, value := a.Name.Local, strings.TrimSpace(a.Value)
				if seen[a.Name] {
					return "", false
				}
				seen[a.Name] = true
				if a.Name.Space == "xmlns" && name == "xlink" && value == "http://www.w3.org/1999/xlink" {
					continue
				}
				if name == "style" && a.Name.Space == "" && safeSVGPresentation(value) {
					continue
				}
				if name == "xmlns" && a.Name.Space == "" && value == svgNS {
					continue
				}
				if a.Name.Space != "" || !checkSVGAttr.MatchString(name) || strings.ContainsAny(value, `\:<>@`) || strings.Contains(value, "/*") || (strings.Contains(strings.ToLower(value), "url") && !checkSVGRef.MatchString(value)) {
					return "", false
				}
				if name == "begin" && value != "" && !checkDuration.MatchString(strings.TrimPrefix(value, "-")) {
					return "", false
				}
				if name == "attributeName" {
					attr = value
				}
				if name == "dur" {
					dur = value
				}
			}
			if tag == "animate" || tag == "animateTransform" || tag == "animateMotion" || tag == "set" {
				if tag == "animateMotion" && attr == "" {
					attr = "transform"
				}
				units := checkDuration.FindStringSubmatch(dur)
				if len(units) != 3 || !checkAnimateAttr.MatchString(attr) {
					return "", false
				}
				seconds, err := strconv.ParseFloat(units[1], 64)
				if units[2] == "ms" {
					seconds /= 1000
				}
				if err != nil || seconds < 0.05 || seconds > 120 {
					return "", false
				}
				motion++
			}
		case xml.EndElement:
			depth--
		case xml.CharData, xml.Comment:
		default:
			return "", false
		}
	}
	return art, depth == 0 && motion > 0 && motion <= 80
}

var presentationName = regexp.MustCompile(`^(fill|fill-rule|fill-opacity|stroke|stroke-width|stroke-opacity|stroke-linecap|stroke-linejoin|stroke-dasharray|stroke-dashoffset|opacity|stop-color|stop-opacity|transform-origin|transform-box|color)$`)
var presentationValue = regexp.MustCompile(`^[A-Za-z0-9(),.%# +_-]{1,128}$`)

// Accept common inline paint declarations only, never stylesheets, CSS
// animations, imports, variables, escaped names or resource loading.
func safeSVGPresentation(value string) bool {
	if len(value) > 1024 || value == "" {
		return false
	}
	for _, part := range strings.Split(value, ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		name, v, ok := strings.Cut(part, ":")
		lower := strings.ToLower(v)
		if !ok || !presentationName.MatchString(strings.TrimSpace(name)) || !presentationValue.MatchString(v) || strings.Contains(lower, "url") || strings.Contains(lower, "var(") {
			return false
		}
	}
	return true
}

// Public replays only need drawing and motion. Drop comments, text and
// accessibility metadata that a model may have embedded in the document.
// Private originals and receipts are kept under the owner's history key.
func publicAnimation(src string) string {
	art, ok := checkAnimation(src)
	if !ok {
		return ""
	}
	d := xml.NewDecoder(strings.NewReader(art))
	var b strings.Builder
	enc := xml.NewEncoder(&b)
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ""
		}
		switch elem := token.(type) {
		case xml.StartElement:
			if elem.Name.Local == "title" || elem.Name.Local == "desc" {
				if d.Skip() != nil {
					return ""
				}
				continue
			}
			// checkAnimation enforces one SVG namespace. Retain its default
			// declaration without emitting a separate namespace on each child.
			elem.Name.Space = ""
			attrs := elem.Attr[:0]
			for _, a := range elem.Attr {
				if a.Name.Space == "" && a.Name.Local != "aria-label" && a.Name.Local != "class" {
					attrs = append(attrs, a)
				}
			}
			elem.Attr = attrs
			if enc.EncodeToken(elem) != nil {
				return ""
			}
		case xml.EndElement:
			elem.Name.Space = ""
			if enc.EncodeToken(elem) != nil {
				return ""
			}
		}
	}
	if enc.Close() != nil {
		return ""
	}
	replay, _ := checkAnimation(b.String())
	return replay
}
