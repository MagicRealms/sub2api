package service

import (
	"encoding/xml"
	"io"
	"regexp"
	"slices"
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
	styles checkStyles
	count  int
	out    strings.Builder
	enc    *xml.Encoder
}

var (
	checkFragment = regexp.MustCompile(`^#[a-zA-Z_][a-zA-Z0-9_.-]*$`)
	checkGeometry = regexp.MustCompile(`^(g|path|line|circle|ellipse|rect|polygon|polyline)$`)
	checkNumber   = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)
)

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
				if a.Name.Space == "http://www.w3.org/XML/1998/namespace" && key == "space" && (value == "preserve" || value == "default") {
					continue
				}
				if a.Name.Space == "" && (key == "aria-labelledby" || key == "aria-describedby" || key == "data-name") {
					continue
				}
				if a.Name.Space == "xmlns" && key == "xlink" && value == "http://www.w3.org/1999/xlink" {
					continue
				}
				localHref := tag == "use" && key == "href" && (a.Name.Space == "http://www.w3.org/1999/xlink" || a.Name.Space == "xlink")
				if a.Name.Space != "" && !localHref {
					return "", "svgAttribute"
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
			v = strings.TrimPrefix(v, "+")
			if checkNumber.MatchString(v) {
				v += "s"
			}
			attrs[key] = v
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
	for _, child := range n.children {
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
