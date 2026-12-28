package service

import (
	"encoding/xml"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Normalize only a small set of common model output variants. Nothing from
// this parser is rendered directly: validateAnimation checks the final bytes.
type checkDrawing struct {
	tag      string
	attrs    map[string]string
	children []*checkDrawing
}

type checkScene struct {
	ids    map[string]*checkDrawing
	linked []*checkDrawing
	styles checkStyles
	count  int
	out    strings.Builder
	enc    *xml.Encoder
}

var (
	checkFragment = regexp.MustCompile(`^#[a-zA-Z_][a-zA-Z0-9_.-]*$`)
	checkGeometry = regexp.MustCompile(`^(g|path|line|circle|ellipse|rect|polygon|polyline)$`)
	checkNumber   = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)
	svgURLToken   = regexp.MustCompile(`(?i)url\s*\(`)
	svgLocalPaint = regexp.MustCompile(`(?i)^url\(\s*(?:'(#[a-z_][a-z0-9_.-]*)'|"(#[a-z_][a-z0-9_.-]*)"|(#[a-z_][a-z0-9_.-]*))\s*\)$`)
	svgMotionTag  = regexp.MustCompile(`^(animate|animateTransform|animateMotion|set)$`)
	svgGradient   = regexp.MustCompile(`^(linearGradient|radialGradient)$`)
	svgClock      = regexp.MustCompile(`^(-?)(?:([0-9]{2,4}):)?([0-5][0-9]):([0-5][0-9](?:\.[0-9]{1,9})?)$`)
)

// Translate SMIL clock values into seconds. The validator still enforces
// duration limits and rejects event-based or linked timing expressions.
func drawingTime(raw string) string {
	v := strings.TrimPrefix(raw, "+")
	if checkNumber.MatchString(v) {
		return v + "s"
	}
	if m := svgClock.FindStringSubmatch(v); m != nil {
		h, _ := strconv.Atoi(m[2])
		minutes, _ := strconv.Atoi(m[3])
		sec, _ := strconv.ParseFloat(m[4], 64)
		return m[1] + strconv.FormatFloat(float64(3600*h+minutes*60)+sec, 'f', -1, 64) + "s"
	}
	return v
}

// Resolve same-document references after parsing, including forward references.
// Only leaf animation nodes can be moved, and only onto drawable geometry.
// No href or external lookup is needed in the resulting image.
func (s *checkScene) attachMotion() string {
	for _, motion := range s.linked {
		target := s.ids[strings.TrimPrefix(motion.attrs["href"], "#")]
		if target == nil || !checkGeometry.MatchString(target.tag) || len(motion.children) != 0 {
			return "svgReference"
		}
		delete(motion.attrs, "href")
		target.children = append(target.children, motion)
	}
	return ""
}

func localPaint(value string) string {
	if match := svgLocalPaint.FindStringSubmatch(value); match != nil {
		return "url(" + match[1] + match[2] + match[3] + ")"
	}
	return value
}

// A gradient can reuse another gradient's stops. Copy a single, bounded
// level of plain stops, without copying IDs or following chains of hrefs.
func (s *checkScene) gradientSource(n *checkDrawing, attrs map[string]string) (*checkDrawing, string) {
	base := s.ids[strings.TrimPrefix(attrs["href"], "#")]
	if base == nil || base == n || !svgGradient.MatchString(base.tag) || base.attrs["href"] != "" {
		return nil, "svgReference"
	}
	delete(attrs, "href")
	for _, name := range []string{"gradientUnits", "gradientTransform", "spreadMethod", "x1", "y1", "x2", "y2", "cx", "cy", "r", "fx", "fy"} {
		if value := base.attrs[name]; value != "" && attrs[name] == "" {
			attrs[name] = value
		}
	}
	if len(n.children) > 0 {
		return nil, ""
	}
	for _, stop := range base.children {
		if stop.tag != "stop" || len(stop.children) > 0 {
			return nil, "svgReference"
		}
	}
	return base, ""
}

// Rebuild from the preview vocabulary. Omit non-rendering metadata and
// unsupported presentation hints, never pass arbitrary attributes through.
func drawingAttribute(tag, key, value string) (keep bool, issue string) {
	lower := strings.ToLower(key)
	if strings.HasPrefix(lower, "on") || lower == "src" || lower == "base" {
		return false, "svgResource"
	}
	if key == "xmlns" || key == "style" {
		return true, "" // namespace and styles are checked separately
	}
	if strings.HasPrefix(lower, "aria-") || strings.HasPrefix(lower, "data-") || lower == "role" {
		return false, ""
	}
	if lower == "href" {
		if key != "href" || !checkFragment.MatchString(value) {
			return false, "svgResource"
		}
		if tag != "use" && !svgMotionTag.MatchString(tag) && !svgGradient.MatchString(tag) {
			return false, "svgReference"
		}
		return true, ""
	}
	if svgURLToken.MatchString(value) && !checkSVGRef.MatchString(value) {
		return false, "svgResource"
	}
	if !checkSVGAttr.MatchString(key) {
		if strings.ContainsAny(value, `\:<>@`) || strings.Contains(value, "/*") || strings.Contains(value, "//") {
			return false, "svgAttribute"
		}
		return false, ""
	}
	return true, ""
}

func normalizeAnimation(src string) (string, string) {
	scene := checkScene{ids: map[string]*checkDrawing{}}
	d := xml.NewDecoder(strings.NewReader(src))
	var stack []*checkDrawing
	var root *checkDrawing
	nodes := 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", "svgXML"
		}
		switch v := token.(type) {
		case xml.StartElement:
			nodes++
			if nodes > 1200 || len(stack) > 32 || len(v.Attr) > 64 {
				return "", "svgLimit"
			}
			tag := v.Name.Local
			if v.Name.Space != svgNS || (tag == "svg") != (nodes == 1) || (nodes > 1 && len(stack) == 0) {
				return "", "svgElement"
			}
			if tag == "style" {
				if len(v.Attr) > 1 || len(v.Attr) == 1 && (v.Attr[0].Name != (xml.Name{Local: "type"}) || v.Attr[0].Value != "text/css") {
					return "", "svgStyle"
				}
				var css strings.Builder
				for {
					t, err := d.Token()
					if err != nil {
						return "", "svgXML"
					}
					if _, ok := t.(xml.EndElement); ok {
						break
					}
					data, ok := t.(xml.CharData)
					if !ok || css.Len()+len(data) > 16384 {
						return "", "svgStyle"
					}
					_, _ = css.Write(data)
				}
				if !scene.styles.parse(css.String()) {
					return "", "svgStyle"
				}
				continue
			}
			if !checkSVGTags.MatchString(tag) && tag != "use" {
				return "", "svgElement"
			}
			node := &checkDrawing{tag: tag, attrs: make(map[string]string, len(v.Attr))}
			for _, a := range v.Attr {
				key, value := a.Name.Local, strings.TrimSpace(a.Value)
				if a.Name.Space == "http://www.w3.org/XML/1998/namespace" {
					if key == "lang" || key == "space" && (value == "preserve" || value == "default") {
						continue
					}
				}
				// Editor namespace declarations are not part of the drawing.
				// Never copy their attributes or accept a foreign element.
				if a.Name.Space == "xmlns" && (key == "inkscape" && value == "http://www.inkscape.org/namespaces/inkscape" ||
					key == "sodipodi" && value == "http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd") {
					continue
				}
				if a.Name.Space == "http://www.inkscape.org/namespaces/inkscape" && (key == "label" || key == "groupmode" || key == "version") {
					continue
				}
				if a.Name.Space == "xmlns" && key == "xlink" && value == "http://www.w3.org/1999/xlink" {
					continue
				}
				localHref := key == "href" && (a.Name.Space == "http://www.w3.org/1999/xlink" || a.Name.Space == "xlink")
				if a.Name.Space != "" && !localHref {
					return "", "svgAttribute"
				}
				if key == "clip-path" || key == "fill" || key == "stroke" {
					value = localPaint(value)
				}
				if keep, issue := drawingAttribute(tag, key, value); issue != "" {
					return "", issue
				} else if !keep {
					continue
				}
				if _, dup := node.attrs[key]; dup {
					return "", "svgXML"
				}
				node.attrs[key] = value
			}
			if id := node.attrs["id"]; id != "" {
				if scene.ids[id] != nil {
					return "", "svgReference"
				}
				scene.ids[id] = node
			}
			if len(stack) == 0 {
				root = node
			} else if svgMotionTag.MatchString(tag) && node.attrs["href"] != "" {
				scene.linked = append(scene.linked, node)
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			}
			stack = append(stack, node)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData, xml.Comment:
		default:
			return "", "svgXML"
		}
	}
	if root == nil || len(stack) != 0 {
		return "", "svgXML"
	}
	if issue := scene.attachMotion(); issue != "" {
		return "", issue
	}
	scene.enc = xml.NewEncoder(&scene.out)
	if issue := scene.write(root, 0, false); issue != "" {
		return "", issue
	}
	if scene.enc.Close() != nil {
		return "", "svgXML"
	}
	return scene.out.String(), ""
}

func (s *checkScene) write(n *checkDrawing, depth int, copying bool) string {
	s.count++
	if s.count > 1200 || depth > 32 || s.out.Len() > maxAnimationBytes {
		return "svgLimit"
	}
	attrs := make(map[string]string, len(n.attrs))
	for k, v := range n.attrs {
		attrs[k] = v
	}
	motion, ok := s.styles.apply(attrs)
	if !ok {
		return "svgStyle"
	}
	if copying {
		delete(attrs, "id")
	}
	tag := n.tag
	children := n.children
	if svgGradient.MatchString(tag) && attrs["href"] != "" {
		base, issue := s.gradientSource(n, attrs)
		if issue != "" {
			return issue
		}
		if base != nil {
			children = base.children
			copying = true
		}
	}
	var ref *checkDrawing
	var position string
	if tag == "use" {
		// Inline only one level of local geometry. A use inside a copy
		// cannot be followed, even indirectly. No href reaches the browser.
		href := attrs["href"]
		ref = s.ids[strings.TrimPrefix(href, "#")]
		if copying || !checkFragment.MatchString(href) || ref == nil || !checkGeometry.MatchString(ref.tag) {
			return "svgReference"
		}
		delete(attrs, "href")
		x, y := attrs["x"], attrs["y"]
		if x == "" {
			x = "0"
		}
		if y == "" {
			y = "0"
		}
		if !checkNumber.MatchString(x) || !checkNumber.MatchString(y) {
			return "svgReference"
		}
		delete(attrs, "x")
		delete(attrs, "y")
		position = "translate(" + x + " " + y + ")"
		tag = "g"
	}
	if tag == "animateTransform" && attrs["attributeName"] == "" {
		attrs["attributeName"] = "transform"
	}
	for _, key := range []string{"begin", "dur", "repeatDur"} {
		if v := attrs[key]; v != "" {
			attrs[key] = drawingTime(v)
		}
	}
	start := xml.StartElement{Name: xml.Name{Local: tag}}
	for k, v := range attrs {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: k}, Value: v})
	}
	slices.SortFunc(start.Attr, func(a, b xml.Attr) int { return strings.Compare(a.Name.Local, b.Name.Local) })
	if s.enc.EncodeToken(start) != nil {
		return "svgXML"
	}
	if ref != nil {
		// Keep the use offset separate from its animated transform. A
		// replacing rotate animation must not move the wheel to (0, 0).
		offset := xml.StartElement{Name: xml.Name{Local: "g"}, Attr: []xml.Attr{{Name: xml.Name{Local: "transform"}, Value: position}}}
		if s.enc.EncodeToken(offset) != nil {
			return "svgXML"
		}
		if issue := s.write(ref, depth+2, true); issue != "" {
			return issue
		}
		if s.enc.EncodeToken(offset.End()) != nil {
			return "svgXML"
		}
	}
	for _, child := range children {
		if issue := s.write(child, depth+1, copying); issue != "" {
			return issue
		}
	}
	if motion != nil {
		if s.enc.EncodeToken(*motion) != nil || s.enc.EncodeToken(motion.End()) != nil {
			return "svgXML"
		}
	}
	if s.enc.EncodeToken(start.End()) != nil {
		return "svgXML"
	}
	return ""
}
