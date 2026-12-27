package service

import (
	"encoding/xml"
	"regexp"
	"strconv"
	"strings"
)

// Compile simple class/ID paint rules and single-transform keyframes into
// presentation attributes and native motion. Do not pass CSS through to users.
type checkStyles struct {
	rules  map[string]string
	frames map[string]string
	size   int
}

var (
	checkCSSComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	checkSelector   = regexp.MustCompile(`^[.#][A-Za-z_][A-Za-z0-9_-]{0,63}$`)
	checkFrameName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,63}$`)
	checkFrames     = regexp.MustCompile(`(?s)^@keyframes\s+([A-Za-z_][A-Za-z0-9_-]*)\s*\{((?:[^{}]*\{[^{}]*\}\s*)+)\}`)
	checkFrame      = regexp.MustCompile(`^(from|to|[0-9.]+%)\s*\{\s*transform\s*:\s*(rotate|translate|translateX|translateY|scale|skewX|skewY)\(([^()]{1,80})\)\s*;?\s*\}`)
)

func (s *checkStyles) parse(css string) bool {
	s.size += len(css)
	if s.size > 16384 {
		return false
	}
	if s.rules == nil {
		s.rules = map[string]string{}
		s.frames = map[string]string{}
	}
	css = strings.TrimSpace(checkCSSComment.ReplaceAllString(css, ""))
	if css == "" {
		return false
	}
	for css != "" {
		if strings.HasPrefix(css, "@keyframes") {
			match := checkFrames.FindStringSubmatch(css)
			if match == nil {
				return false
			}
			s.frames[match[1]] = strings.TrimSpace(match[2])
			css = strings.TrimSpace(css[len(match[0]):])
			continue
		}
		head, rest, ok := strings.Cut(css, "{")
		if !ok {
			return false
		}
		body, rest, ok := strings.Cut(rest, "}")
		if !ok || len(body) > 1024 || strings.Count(head, ",") > 15 {
			return false
		}
		for _, key := range strings.Split(head, ",") {
			key = strings.TrimSpace(key)
			if !checkSelector.MatchString(key) || len(s.rules[key])+len(body) > 2048 {
				return false
			}
			s.rules[key] += body + ";"
		}
		css = strings.TrimSpace(rest)
	}
	return true
}

func (s *checkStyles) apply(attrs map[string]string) (*xml.StartElement, bool) {
	var declarations strings.Builder
	if len(s.rules) > 0 {
		classes := strings.Fields(attrs["class"])
		if len(classes) > 16 {
			return nil, false
		}
		for _, class := range classes {
			_, _ = declarations.WriteString(s.rules["."+class])
		}
		_, _ = declarations.WriteString(s.rules["#"+attrs["id"]])
	}
	_, _ = declarations.WriteString(attrs["style"])
	delete(attrs, "style")
	if declarations.Len() > 4096 {
		return nil, false
	}
	var animation string
	for _, part := range strings.Split(declarations.String(), ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		name, value, ok := strings.Cut(part, ":")
		if !ok {
			return nil, false
		}
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		switch {
		case name == "animation":
			animation = value
		case name == "transform" || name == "clip-path" || presentationName.MatchString(name):
			value = localPaint(value)
			if !presentationValue.MatchString(value) && !checkSVGRef.MatchString(value) {
				return nil, false
			}
			if strings.Contains(strings.ToLower(value), "var(") {
				return nil, false
			}
			attrs[name] = value
		default:
			return nil, false
		}
	}
	if animation == "" || animation == "none" {
		return nil, true
	}
	return s.motion(animation)
}

func (s *checkStyles) motion(rule string) (*xml.StartElement, bool) {
	var frames, duration, delay string
	repeat := "1"
	for _, part := range strings.Fields(rule) {
		switch {
		case part == "infinite":
			repeat = "indefinite"
		case part == "linear" || part == "ease" || part == "ease-in-out" || part == "ease-in" || part == "ease-out" || part == "normal":
			// Interpolate linearly between the supplied poses.
		case checkDuration.MatchString(strings.TrimPrefix(part, "-")):
			if duration == "" {
				duration = part
			} else if delay == "" {
				delay = part
			} else {
				return nil, false
			}
		case frames == "" && checkFrameName.MatchString(part) && s.frames[part] != "":
			frames = s.frames[part]
		default:
			return nil, false
		}
	}
	var kind string
	var poses, times []string
	last := -1.0
	for frames != "" {
		frame := checkFrame.FindStringSubmatch(frames)
		if frame == nil || len(poses) >= 32 {
			return nil, false
		}
		if kind == "" {
			kind = frame[2]
		}
		if kind != frame[2] {
			return nil, false
		}
		var at float64
		switch frame[1] {
		case "from":
			at = 0
		case "to":
			at = 1
		default:
			pct, err := strconv.ParseFloat(strings.TrimSuffix(frame[1], "%"), 64)
			if err != nil {
				return nil, false
			}
			at = pct / 100
		}
		if at <= last || at > 1 {
			return nil, false
		}
		last = at
		values := strings.Fields(strings.ReplaceAll(frame[3], ",", " "))
		if len(values) < 1 || len(values) > 2 || len(values) == 2 && kind != "translate" && kind != "scale" {
			return nil, false
		}
		for i, v := range values {
			if strings.HasPrefix(kind, "translate") {
				v = strings.TrimSuffix(v, "px")
			} else if kind != "scale" {
				v = strings.TrimSuffix(v, "deg")
			}
			if !checkNumber.MatchString(v) {
				return nil, false
			}
			values[i] = v
		}
		if kind == "translateY" {
			values = []string{"0", values[0]}
		}
		if kind == "translateX" {
			values = append(values, "0")
		}
		poses = append(poses, strings.Join(values, " "))
		times = append(times, strconv.FormatFloat(at, 'f', -1, 64))
		frames = strings.TrimSpace(frames[len(frame[0]):])
	}
	if len(poses) < 2 || times[0] != "0" || last != 1 || duration == "" {
		return nil, false
	}
	if strings.HasPrefix(kind, "translate") {
		kind = "translate"
	}
	start := &xml.StartElement{Name: xml.Name{Local: "animateTransform"}}
	add := func(key, value string) {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: key}, Value: value})
	}
	add("attributeName", "transform")
	add("type", kind)
	add("dur", duration)
	add("repeatCount", repeat)
	add("values", strings.Join(poses, ";"))
	add("keyTimes", strings.Join(times, ";"))
	if delay != "" {
		add("begin", delay)
	}
	return start, true
}
