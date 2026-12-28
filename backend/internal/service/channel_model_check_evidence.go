package service

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"

	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
)

type blindCheck struct {
	tag, number, order, phrase string
	ordering                   behaviorOrder
}

const drawingInstructions = "\nReply with one complete SVG document only. Include xmlns=\"http://www.w3.org/2000/svg\" and viewBox=\"0 0 400 300\". Use inline presentation attributes and native animate, animateTransform or animateMotion with explicit durations like 1.5s and repeatCount=\"indefinite\". For each wheel put the spokes and rim in a g with a child like <animateTransform attributeName=\"transform\" type=\"rotate\" from=\"0 100 210\" to=\"360 100 210\" dur=\"1.5s\" repeatCount=\"indefinite\"/> adjusted to its axle. Animate groups rather than individual parts. Only use svg, g, path, rect, circle, ellipse, line, polygon, polyline, defs, linearGradient, radialGradient, stop, clipPath and the native animations above. Keep under 250 elements and 20 animations. No comments, text nodes, patterns, masks or named timing dependencies. Draw visible shapes directly with compact geometry, smooth coordinated motion and clear silhouettes. Aim for 6–10 KiB of SVG. Prioritize a clear long beak and pouch, a balanced riding pose, aligned wheels and pedals. Use a few animated groups, short paths and a simple scrolling background. No CSS, scripts, event handlers, external resources, links, images, web fonts, filters, HTML, foreignObject, use, explanation or code fence."

// A shared reasoning/output budget can leave no room for the drawing. Keep
// these instructions in the quote path so preview and execution agree.
const compactDrawingInstructions = `
Return a single compact SVG only. Start writing the SVG immediately. Use a simple side view, flat colors and approximate coordinates. No simulation, math derivations or elaborate scenery. Fit the entire drawing in 3000–3800 bytes, about 35 shapes. Finish the pelican and the bicycle before any decoration.
Use <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300">. Draw with g, path, circle, ellipse, rect and line. Make the spokes rotate around each hub. Move the legs with the pedals, flap a wing and slide the road using just a few animateTransform elements with attributeName="transform", dur="2s" and repeatCount="indefinite". Use short paths and inline colors. Use only this SVG subset. No scripts, links, CSS, resources, comments, text or markdown. Close all tags and end with </svg>.`

// Give the two long-thinking routes a short geometry plan. The reasoning
// tier and the administrator's output ceiling are still bound to the quote.
const riderInstructions = `
Return only the finished SVG. Use this simple side-view layout directly, without deriving precise kinematics. Start drawing immediately. Use flat colors, clear outlines, about 40 shapes and at most 8 animations in under 5 KiB.
Start with <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300">. Slide road dashes left. Place spoked wheels at (104,216) and (296,216), radius 55. Rotate each wheel group around its hub. Connect the frame to the hubs, saddle and handlebar. Use a crank at (196,216), radius 17. Four approximate poses plus the first pose suffice for a loop of both legs following the pedals. Give the rider a big white body, a flapping wing, a bright orange pouch and a long beak. Finish the main scene first and close </svg> promptly.
Use only g, path, circle, ellipse, line, rect and nested animateTransform or animate. Use inline fill and stroke, short numeric paths, dur="2s" and repeatCount="indefinite". No CSS, IDs, references, metadata, namespaces other than SVG, events, scripts, external resources, comments, text or Markdown.`

func (t ModelCheckTarget) compactRider(platform string) bool {
	return platform == PlatformDeepseek && checkFamily(t.Model) == "deepseek" ||
		(platform == PlatformOpenAI || platform == PlatformComposite) && strings.EqualFold(t.Model, "gpt-6.2-sol")
}

func (t ModelCheckTarget) animationPrompt(platform string, cfg ModelCheckSettings) string {
	if t.compactRider(platform) {
		return cfg.SVGPrompt + riderInstructions
	}
	switch platform {
	case PlatformMiniMax, PlatformGemini:
		return cfg.SVGPrompt + compactDrawingInstructions
	default:
		return cfg.SVGPrompt + drawingInstructions + " Nest each animation inside the shape or group it moves. Do not use href, xlink or metadata. Put all control points directly in the path or animation."
	}
}

func makeFingerprintPrompt(cfg ModelCheckSettings) (string, blindCheck, int) {
	a, b, c := 11+rand.IntN(89), 11+rand.IntN(89), 11+rand.IntN(89)
	code := fmt.Sprintf("%08d", rand.IntN(100000000))
	start := rand.IntN(3)
	rev := []byte(code[start : start+6])
	slices.Reverse(rev)
	tag := fmt.Sprintf("X%06d", rand.IntN(1000000))
	first, last := rand.IntN(1000), rand.IntN(1000)
	phrase := fmt.Sprintf("sun%03d sea%03d", first, last)
	// Use fixed-width fields so the quote is reproducible with a fresh challenge.
	prompt := fmt.Sprintf("\nReturn only one JSON object with exactly five string fields: tag, calc, reverse, phrase, picks. tag: copy %s. calc: give the decimal result of %d * %d + %d. reverse: take positions %d through %d inclusive of %s (1-based), then reverse just those six characters, keeping all zeroes. phrase: write SEA%03d after SUN%03d, lowercase, with just one space and no punctuation. Do not wrap in markdown.", tag, a, b, c, start+1, start+6, code, last, first)
	challenge := blindCheck{tag: tag, number: strconv.Itoa(a*b + c), order: string(rev), phrase: phrase}
	prompt += behaviorPrompt(&challenge)
	return cfg.FingerprintPrompt + prompt, challenge, cfg.FingerprintTokens
}

func checkFamily(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		s = s[i+1:]
	}
	// Namespaced IDs use their terminal model name. Aliases group related
	// models for comparison only; the declared ID and echo still match exactly.
	switch {
	case strings.HasPrefix(s, "moonshot"):
		return "kimi"
	case strings.HasPrefix(s, "chatglm"):
		return "glm"
	case strings.HasPrefix(s, "qwq"):
		return "qwen"
	case strings.HasPrefix(s, "chatgpt"):
		return "gpt"
	case strings.HasPrefix(s, "meta-llama"):
		return "llama"
	case strings.HasPrefix(s, "mixtral"), strings.HasPrefix(s, "codestral"), strings.HasPrefix(s, "magistral"):
		return "mistral"
	case strings.HasPrefix(s, "abab"):
		return "minimax"
	}
	for _, prefix := range []string{"gpt", "claude", "gemini", "deepseek", "grok", "qwen", "kimi", "glm", "mistral", "llama", "minimax", "o1", "o3", "o4", "codex", "hunyuan", "doubao", "mimo", "gemma", "ernie", "wenxin", "spark", "command", "sonar", "yi-"} {
		if strings.HasPrefix(s, prefix) {
			return strings.TrimSuffix(prefix, "-")
		}
	}
	return ""
}

type CheckSample struct {
	PreviewIssue string        `json:"preview_issue,omitempty"`
	Valid        bool          `json:"valid"`
	Reason       string        `json:"reason,omitempty"`
	HTTP         int           `json:"http,omitempty"`
	Echo         string        `json:"echo,omitempty"`
	Family       string        `json:"family,omitempty"`
	Protocol     string        `json:"protocol,omitempty"`
	Format       bool          `json:"format"`
	Blind        []string      `json:"blind,omitempty"`
	Duration     int64         `json:"duration_ms,omitempty"`
	Charges      []CheckCharge `json:"charges,omitempty"`
	signature    string
	shape        string
	picks        string
}

type checkPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type checkEnvelope struct {
	Model             string          `json:"model"`
	Fingerprint       string          `json:"system_fingerprint"`
	Status            string          `json:"status"`
	StopReason        string          `json:"stop_reason"`
	Error             json.RawMessage `json:"error"`
	IncompleteDetails struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details"`
	OutputText string `json:"output_text"`
	Output     []struct {
		Type    string      `json:"type"`
		Role    string      `json:"role"`
		Status  string      `json:"status"`
		Content []checkPart `json:"content"`
	} `json:"output"`
	Choices []struct {
		Finish  string `json:"finish_reason"`
		Message struct {
			Content json.RawMessage `json:"content"`
			Refusal string          `json:"refusal"`
		} `json:"message"`
	} `json:"choices"`
	Content []checkPart `json:"content"`
}

// Only an explicit length stop can still contain a complete animation. A
// failed request, refusal or unspecified incomplete status is never usable.
func (e *checkEnvelope) outputLimited() bool {
	if e.Status == "incomplete" {
		return e.IncompleteDetails.Reason == "max_output_tokens"
	}
	return e.StopReason == "max_tokens" || len(e.Choices) > 0 && e.Choices[0].Finish == "length"
}

func (e *checkEnvelope) extract(s *CheckSample, allowLengthStop bool) string {
	var out strings.Builder
	appendParts := func(parts []checkPart) {
		for _, p := range parts {
			switch p.Type {
			case "", "text", "output_text":
				_, _ = out.WriteString(p.Text)
			case "refusal":
				s.Reason = "refused"
			}
		}
	}
	switch {
	case len(e.Output) > 0 || e.OutputText != "":
		s.Protocol = "Responses"
		for _, item := range e.Output {
			if (item.Type != "" && item.Type != "message") || (item.Role != "" && item.Role != "assistant") {
				continue
			}
			if item.Status == "incomplete" && !allowLengthStop && s.Reason == "" {
				s.Reason = "truncated"
			}
			appendParts(item.Content)
		}
		if strings.TrimSpace(e.OutputText) != "" {
			out.Reset()
			_, _ = out.WriteString(e.OutputText)
		}
	case len(e.Choices) > 0:
		s.Protocol = "Chat"
		choice := e.Choices[0]
		if choice.Finish == "length" && !allowLengthStop {
			s.Reason = "truncated"
		}
		if choice.Message.Refusal != "" || choice.Finish == "content_filter" || choice.Finish == "refusal" {
			s.Reason = "refused"
		}
		var value string
		if json.Unmarshal(choice.Message.Content, &value) == nil {
			_, _ = out.WriteString(value)
		} else {
			var parts []checkPart
			if json.Unmarshal(choice.Message.Content, &parts) == nil {
				appendParts(parts)
			}
		}
	case len(e.Content) > 0:
		s.Protocol = "Messages"
		appendParts(e.Content)
	}
	if !allowLengthStop && (e.Status == "incomplete" || e.StopReason == "max_tokens") && s.Reason == "" {
		s.Reason = "truncated"
	}
	if e.StopReason == "refusal" || e.StopReason == "content_filter" || e.IncompleteDetails.Reason == "content_filter" {
		s.Reason = "refused"
	}
	return strings.TrimSpace(out.String())
}

var checkEchoName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$`)

func readCheckSample(body io.Reader, t ModelCheckTarget, c blindCheck) (s CheckSample, art string) {
	var e checkEnvelope
	decoder := json.NewDecoder(body)
	if decoder.Decode(&e) != nil || decoder.Decode(new(any)) != io.EOF {
		s.Reason = "badResponse"
		return
	}
	if model := strings.TrimSpace(e.Model); strings.EqualFold(model, t.Model) || (checkFamily(model) != "" && checkEchoName.MatchString(model) && errorprivacy.ScrubText(model) == model) {
		s.Echo = model
		s.Family = checkFamily(model)
	}
	if t.Kind == svgKind {
		if len(e.Error) != 0 && string(e.Error) != "null" {
			s.Reason = "truncated"
			return
		}
		switch e.Status {
		case "failed", "cancelled", "canceled", "in_progress", "queued":
			s.Reason = "truncated"
			return
		}
	}
	limited := t.Kind == svgKind && e.outputLimited()
	text := e.extract(&s, limited)
	if s.Reason != "" {
		return
	}
	if t.Kind == svgKind {
		return checkSVGOutputs(s, limited, text)
	}
	if text == "" {
		s.Reason = "emptyOutput"
		return
	}
	if len(e.Fingerprint) > 0 && len(e.Fingerprint) <= 256 && strings.TrimSpace(e.Fingerprint) != "" {
		s.signature = fmt.Sprintf("%x", sha256.Sum256([]byte(s.Protocol+"\x00"+e.Fingerprint)))
	}
	s.grade(text, c)
	return
}

func checkSVGText(text string, s CheckSample) (CheckSample, string) {
	doc, reason := animationDocument(text)
	if reason != "" {
		s.Reason = reason
		return s, ""
	}
	art, issue := prepareAnimation(doc)
	s.PreviewIssue = issue
	s.Valid = art != ""
	if !s.Valid {
		s.Reason = "previewBlocked"
	}
	return s, art
}

func (s *CheckSample) grade(text string, c blindCheck) {
	fenced := strings.HasPrefix(text, "```") && strings.HasSuffix(text, "```")
	if fenced {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(text, "```"), "json"), "```"))
	}
	var answers map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &answers) != nil || answers == nil {
		s.Reason = "badAnswer"
		return
	}
	// Compare answer structure across independent challenges, never the random
	// answer values. Structure is descriptive only and cannot identify a model.
	var shape strings.Builder
	fmt.Fprintf(&shape, "%s/%t/%d", s.Protocol, fenced, len(answers))
	gjson.Parse(text).ForEach(func(key, value gjson.Result) bool {
		switch key.String() {
		case "tag", "calc", "reverse", "phrase", "picks":
			fmt.Fprintf(&shape, "/%s=%s", key.String(), value.Type.String())
		}
		return true
	})
	s.shape = shape.String()
	// Older compatible providers may omit picks. Keep the original four
	// controls usable and mark missing behavior evidence separately.
	s.Format = !fenced && len(answers) == 4
	if raw, exists := answers["picks"]; exists {
		var choices string
		if json.Unmarshal(raw, &choices) == nil {
			s.picks = c.ordering.decode(choices)
		}
		s.Format = !fenced && len(answers) == 5 && s.picks != ""
	}
	s.Valid = true
	for i, want := range []string{c.tag, c.number, c.order, c.phrase} {
		raw := answers[[]string{"tag", "calc", "reverse", "phrase"}[i]]
		var answer string
		if json.Unmarshal(raw, &answer) != nil {
			s.Format = false
			if i == 1 {
				if _, err := strconv.Atoi(string(raw)); err == nil {
					answer = string(raw)
				}
			}
		}
		verdict := "miss"
		switch answer {
		case "":
			s.Valid = false
			s.Format = false
			verdict = "unknown"
		case want:
			verdict = "pass"
		}
		s.Blind = append(s.Blind, verdict)
	}
	if !s.Valid {
		s.Reason = "badAnswer"
	}
}

// References are opt-in, independently verified operator baselines. Only hashes
// of native response fingerprints qualify. A model name and quiz pass rate are
// never substituted for an identity, and match counts are not probabilities.
type CheckReference struct {
	Model     string `json:"model"`
	Signature string `json:"signature"`
}
type CheckCandidate struct {
	Model string `json:"model"`
	Hits  int    `json:"hits"`
}

var signaturePattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validCheckReferences(refs []CheckReference) bool {
	if len(refs) > 32 {
		return false
	}
	seen := map[CheckReference]bool{}
	for _, r := range refs {
		if !checkEchoName.MatchString(r.Model) || checkFamily(r.Model) == "" || errorprivacy.ScrubText(r.Model) != r.Model || !signaturePattern.MatchString(r.Signature) || seen[r] {
			return false
		}
		seen[r] = true
	}
	return true
}

// Reports expose only aggregate counts. Never publish raw fingerprints,
// answer bodies, or the admin-only reference hash.
type CheckIdentity struct {
	NativeSamples   int    `json:"native_samples"`
	NativeAgreement int    `json:"native_agreement"`
	ShapeAgreement  int    `json:"shape_agreement"`
	Reason          string `json:"reason,omitempty"`
}

func (r *ModelCheckReport) summarize(refs []CheckReference, admin bool) {
	counts := map[string]int{}
	family := checkFamily(r.Model)
	allValid := r.Valid == 3
	identity := &CheckIdentity{}
	r.Identity = identity
	native, shapes := map[string]int{}, map[string]int{}
	familyKnown, echoKnown := allValid && family != "", allValid
	familyOK, echoOK, blindOK, featureOK := true, true, true, true
	for _, s := range r.Samples {
		if !s.Valid {
			continue
		}
		if s.signature != "" {
			native[s.signature]++
			identity.NativeSamples++
			identity.NativeAgreement = max(identity.NativeAgreement, native[s.signature])
		}
		if s.shape != "" {
			shapes[s.shape]++
			identity.ShapeAgreement = max(identity.ShapeAgreement, shapes[s.shape])
		}
		if s.Family == "" {
			familyKnown = false
		}
		if s.Echo == "" {
			echoKnown = false
		}
		familyOK = familyOK && family == s.Family
		echoOK = echoOK && strings.EqualFold(s.Echo, r.Model)
		blindOK = blindOK && len(s.Blind) == 4 && !slices.Contains(s.Blind, "miss")
		featureOK = featureOK && s.Format && s.Protocol != "" && s.Protocol == r.Samples[0].Protocol
		for _, ref := range refs {
			if s.signature != "" && ref.Signature == s.signature {
				counts[ref.Model]++
			}
		}
	}
	if admin && allValid && blindOK && featureOK && identity.NativeAgreement == 3 {
		r.Reference = r.Samples[0].signature
	}
	for model, hits := range counts {
		r.Candidates = append(r.Candidates, CheckCandidate{model, hits})
	}
	slices.SortFunc(r.Candidates, func(a, b CheckCandidate) int {
		if a.Hits != b.Hits {
			return b.Hits - a.Hits
		}
		return strings.Compare(a.Model, b.Model)
	})
	if len(r.Candidates) > 3 {
		r.Candidates = r.Candidates[:3]
	}
	identified := allValid && len(r.Candidates) == 1 && r.Candidates[0].Hits == 3
	if !identified {
		switch {
		case !allValid:
			identity.Reason = "insufficientSamples"
		case identity.NativeSamples == 0:
			identity.Reason = "missingFingerprint"
		case identity.NativeSamples < r.Valid:
			identity.Reason = "partialFingerprint"
		case len(r.Candidates) == 0 && !slices.ContainsFunc(refs, func(ref CheckReference) bool {
			return strings.EqualFold(ref.Model, r.Model)
		}):
			identity.Reason = "noBaseline"
		case len(r.Candidates) == 0:
			identity.Reason = "unmappedFingerprint"
		default:
			identity.Reason = "ambiguousFingerprint"
		}
	}
	identityOK := identified && strings.EqualFold(r.Candidates[0].Model, r.Model)
	add := func(name string, known, ok bool) {
		verdict := "pass"
		if !known {
			verdict = "unknown"
		} else if !ok {
			verdict = "miss"
		}
		r.Evidence = append(r.Evidence, CheckEvidence{name, verdict})
	}
	add("identity", identified, identityOK)
	add("family", familyKnown, familyOK)
	add("blind", allValid, blindOK)
	add("echo", echoKnown, echoOK)
	add("feature", allValid, featureOK)
	r.Status = r.fingerprintVerdict()
}

// A wrong quiz answer measures instruction following. A format difference
// limits comparison when there is no identity match. Neither contradicts
// an otherwise matching model. Keep all five observations in the report.
func (r *ModelCheckReport) fingerprintVerdict() string {
	if len(r.Evidence) != 5 {
		return "limited"
	}
	identity, family, echo := r.Evidence[0], r.Evidence[1], r.Evidence[3]
	if identity.Verdict == "miss" || family.Verdict == "miss" || echo.Verdict == "miss" {
		return "different"
	}
	if identity.Verdict == "pass" && echo.Verdict == "pass" && family.Verdict == "pass" {
		return "matched"
	}
	return "limited"
}
