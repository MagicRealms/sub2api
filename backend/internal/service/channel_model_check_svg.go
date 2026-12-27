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
	checkAnimateAttr = regexp.MustCompile(`^(transform|x|y|cx|cy|x1|y1|x2|y2|r|rx|ry|d|points|opacity|stroke-dasharray|stroke-dashoffset|fill-opacity|stroke-opacity|stroke-width|fill|stroke|visibility|color|stop-color|stop-opacity|offset|gradientTransform)$`)
	checkSVGRef      = regexp.MustCompile(`^url\(#[A-Za-z_][A-Za-z0-9_-]*\)$`)
	checkDuration    = regexp.MustCompile(`^([0-9]+(?:\.[0-9]*)?|\.[0-9]+)(m?s)$`)
)

// Only a bounded, self-contained SVG subset can be replayed. The UI additionally
// renders it in an image context, never as HTML or an interactive document.
func checkAnimation(text string) (string, bool) {
	doc, reason := animationDocument(text)
	if reason != "" {
		return "", false
	}
	art, _ := prepareAnimation(doc)
	return art, art != ""
}

func animationDocument(text string) (string, string) {
	first, last := strings.Index(text, "<svg"), strings.LastIndex(text, "</svg>")
	if first < 0 || last <= first {
		// The root name may be split across lines too. Bound the repair
		// before making another copy and keep multiple roots invalid.
		if len(text) > maxAnimationBytes {
			return "", "tooLarge"
		}
		text = joinSVGTagNames(text)
		first, last = strings.Index(text, "<svg"), strings.LastIndex(text, "</svg>")
	}
	switch {
	case first < 0:
		return "", "missingSVG"
	case last <= first:
		return "", "truncated"
	case last+6-first > maxAnimationBytes:
		return "", "tooLarge"
	}
	return text[first : last+6], ""
}

// Keep conforming documents byte-identical. Rebuild compatible dialects once
// locally, then apply the same validation to the entire rebuilt document.
func prepareAnimation(art string) (string, string) {
	if n := strings.IndexByte(art, '>'); n > 3 && !svgDefaultNamespace.MatchString(art[:n]) && strings.ContainsAny(art[4:5], " >\n\r\t") {
		art = "<svg xmlns=\"" + svgNS + "\"" + art[4:]
	}
	issue := validateAnimation(art)
	if issue == "" {
		return art, ""
	}
	// Some models use runs of hyphens as comment separators, invalid
	// inside XML comments. Strip only delimited comments and reparse.
	if issue != "svgLimit" && strings.Contains(art, "<!--") {
		art = svgDrawingComment.ReplaceAllString(art, "")
		issue = validateAnimation(art)
		if issue == "" {
			return art, ""
		}
	}
	// Some streamed answers split the XML name from "<" or "</" with
	// whitespace. Only join an existing, supported name. Never invent a
	// closing tag or accept a partial drawing. Revalidate the entire result.
	if issue == "svgXML" {
		repaired := joinSVGTagNames(art)
		if repaired != art {
			art = repaired
			issue = validateAnimation(art)
			if issue == "" {
				return art, ""
			}
		}
	}
	if issue == "svgLimit" || issue == "svgXML" || issue == "svgStatic" {
		return "", issue
	}
	normalized, problem := normalizeAnimation(art)
	if problem != "" {
		return "", problem
	}
	if problem = validateAnimation(normalized); problem != "" {
		return "", problem
	}
	return normalized, ""
}

var splitSVGName = regexp.MustCompile(`</?[ \t\r\n]+[A-Za-z]+`)

func joinSVGTagNames(src string) string {
	return splitSVGName.ReplaceAllStringFunc(src, func(part string) string {
		prefix := "<"
		if strings.HasPrefix(part, "</") {
			prefix = "</"
		}
		name := strings.TrimLeft(part[len(prefix):], " \t\r\n")
		if !checkSVGTags.MatchString(name) && name != "use" && name != "style" {
			return part
		}
		return prefix + name
	})
}

var svgDrawingComment = regexp.MustCompile(`(?s)<!--.*?-->`)
var svgDefaultNamespace = regexp.MustCompile(`\sxmlns\s*=`)

func validateAnimation(art string) string {
	if len(art) > maxAnimationBytes {
		return "svgLimit"
	}
	d := xml.NewDecoder(strings.NewReader(art))
	depth, nodes, motion := 0, 0, 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "svgXML"
		}
		switch v := tok.(type) {
		case xml.StartElement:
			tag := v.Name.Local
			nodes++
			if nodes > 1200 || depth > 32 {
				return "svgLimit"
			}
			if !checkSVGTags.MatchString(tag) || v.Name.Space != svgNS || (tag == "svg") != (nodes == 1) || (depth == 0 && nodes > 1) {
				return "svgElement"
			}
			depth++
			var attr, dur string
			if len(v.Attr) > 64 {
				return "svgLimit"
			}
			seen := make(map[xml.Name]bool, len(v.Attr))
			for _, a := range v.Attr {
				name, value := a.Name.Local, strings.TrimSpace(a.Value)
				if seen[a.Name] {
					return "svgXML"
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
					return "svgAttribute"
				}
				if name == "begin" && value != "" && !checkDuration.MatchString(strings.TrimPrefix(value, "-")) {
					return "svgTiming"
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
					return "svgTiming"
				}
				seconds, err := strconv.ParseFloat(units[1], 64)
				if units[2] == "ms" {
					seconds /= 1000
				}
				if err != nil || seconds < 0.05 || seconds > 120 {
					return "svgTiming"
				}
				motion++
			}
		case xml.EndElement:
			depth--
		case xml.CharData, xml.Comment:
		default:
			return "svgXML"
		}
	}
	if depth != 0 {
		return "svgXML"
	}
	if motion == 0 {
		return "svgStatic"
	}
	if motion > 80 {
		return "svgLimit"
	}
	return ""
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
