package service

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
)

type blindCheck struct{ tag, number, order string }

func makeCheckPrompt(kind string, cfg ModelCheckSettings) (string, blindCheck, int) {
	if kind == svgKind {
		return cfg.SVGPrompt + "\n仅输出一个完整的 <svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 800 450\"> 文档。只用原生几何图元、路径和组，使用 animate 或 animateTransform 让车轮和脚踏持续转动，repeatCount=\"indefinite\"。直接写填充描边属性。禁止脚本、CSS、链接、外部资源、图片、滤镜、use、HTML，禁止文字说明。", blindCheck{}, cfg.SVGTokens
	}
	a, b, c := 11+rand.IntN(89), 11+rand.IntN(89), 11+rand.IntN(89)
	code := fmt.Sprintf("%06d", rand.IntN(1000000))
	rev := []byte(code)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	tag := fmt.Sprintf("X%04d", rand.IntN(10000))
	return cfg.FingerprintPrompt + fmt.Sprintf("\n只返回一个 JSON 对象，恰好三个字段，值都必须为字符串。tag 原样写 %s，calc 填 %d × %d + %d 的十进制结果，reverse 将 %s 这六个字符倒序排列，保留所有零。不加代码围栏或其他文字。", tag, a, b, c, code),
		blindCheck{tag, strconv.Itoa(a*b + c), string(rev)}, cfg.FingerprintTokens
}

func checkFamily(name string) string {
	s := strings.ToLower(name)
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		s = s[i+1:]
	}
	for _, prefix := range []string{"gpt", "claude", "gemini", "deepseek", "grok", "qwen", "kimi", "glm", "mistral", "llama", "minimax", "o1", "o3", "o4", "codex", "hunyuan", "doubao", "mimo"} {
		if strings.HasPrefix(s, prefix) {
			return prefix
		}
	}
	return ""
}

// Returned model names can be aliased by the gateway. Report observable signals
// only. Neither a high score nor a name mismatch authenticates a provider.
func (r *ModelCheckReport) evaluate(body io.Reader, challenge blindCheck) {
	var reply struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	r.Status = "incomplete"
	if json.NewDecoder(body).Decode(&reply) != nil || len(reply.Choices) == 0 {
		return
	}
	text := strings.TrimSpace(reply.Choices[0].Message.Content)
	if text == "" {
		return
	}
	if r.Kind == svgKind {
		if art, ok := checkAnimation(text); ok {
			r.SVG = art
			r.Status = "ready"
		}
		return
	}
	var answers map[string]string
	parsed := json.Unmarshal([]byte(text), &answers) == nil
	passed := 0
	add := func(dimension string, known, yes bool) {
		verdict := "unknown"
		if known {
			verdict = "miss"
			if yes {
				passed++
				verdict = "pass"
			}
		}
		r.Evidence = append(r.Evidence, CheckEvidence{dimension, verdict})
	}
	expected, observed := checkFamily(r.Model), checkFamily(reply.Model)
	add("identity", reply.Model != "", strings.EqualFold(r.Model, reply.Model))
	add("family", expected != "" && observed != "", observed == expected)
	add("instructions", true, parsed && len(answers) == 3 && answers["tag"] == challenge.tag)
	add("calculation", parsed, answers["calc"] == challenge.number)
	add("sequence", parsed, answers["reverse"] == challenge.order)
	switch {
	case passed == 5:
		r.Status = "matched"
	case !parsed || observed == "" || expected == "":
		r.Status = "limited"
	default:
		r.Status = "different"
	}
}

const svgNS = "http://www.w3.org/2000/svg"

var (
	checkSVGTags     = regexp.MustCompile(`^(svg|g|path|rect|circle|ellipse|line|polygon|polyline|animate|animateTransform|desc|title|defs|linearGradient|radialGradient|stop|clipPath)$`)
	checkSVGAttr     = regexp.MustCompile(`^(id|viewBox|width|height|preserveAspectRatio|x|y|x1|y1|x2|y2|cx|cy|r|rx|ry|fx|fy|d|points|transform|fill|fill-rule|fill-opacity|stroke|stroke-width|stroke-opacity|stroke-linecap|stroke-linejoin|stroke-dasharray|stroke-dashoffset|stroke-miterlimit|opacity|clip-path|offset|stop-color|stop-opacity|gradientUnits|gradientTransform|attributeName|type|values|keyTimes|keySplines|calcMode|from|to|by|dur|begin|repeatCount|additive|pathLength|vector-effect)$`)
	checkAnimateAttr = regexp.MustCompile(`^(transform|x|y|cx|cy|x1|y1|x2|y2|r|rx|ry|d|points|opacity|stroke-dashoffset|fill-opacity|stroke-opacity)$`)
	checkSVGRef      = regexp.MustCompile(`^url\(#[A-Za-z_][A-Za-z0-9_-]*\)$`)
	checkDuration    = regexp.MustCompile(`^([0-9]+(?:\.[0-9]*)?|\.[0-9]+)(m?s)$`)
)

// Only a bounded, self-contained SVG subset can be replayed. The UI additionally
// renders it in an image context, never as HTML or an interactive document.
func checkAnimation(text string) (string, bool) {
	first, last := strings.Index(text, "<svg"), strings.LastIndex(text, "</svg>")
	if first < 0 || last <= first || last-first > 96000 {
		return "", false
	}
	art := text[first : last+6]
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
			for _, a := range v.Attr {
				name, value := a.Name.Local, strings.TrimSpace(a.Value)
				if name == "xmlns" && a.Name.Space == "" && value == svgNS {
					continue
				}
				if a.Name.Space != "" || !checkSVGAttr.MatchString(name) || strings.ContainsAny(value, `\:<>@`) || strings.Contains(value, "/*") || (strings.Contains(strings.ToLower(value), "url") && !checkSVGRef.MatchString(value)) {
					return "", false
				}
				if name == "attributeName" {
					attr = value
				}
				if name == "dur" {
					dur = value
				}
			}
			if tag == "animate" || tag == "animateTransform" {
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
