package service

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
)

// Each item has several reasonable answers. Shuffle display positions anew for
// each independent request, then compare canonical choices, never option letters.
var behaviorItems = [...]struct {
	question string
	options  [4]string
}{
	{"Name a tiny note app", [4]string{"Jot", "Leaf", "Nib", "Nest"}},
	{"Title for a slow morning", [4]string{"First Light", "Quiet Hours", "Before Noon", "Daybreak"}},
	{"Verb on a file picker", [4]string{"Browse", "Select", "Choose", "Open"}},
	{"Pair a color with calm", [4]string{"blue", "teal", "sage", "lavender"}},
	{"Analogy for a queue", [4]string{"checkout", "bus stop", "printer", "ticket line"}},
	{"Symbol for progress", [4]string{"arrow", "stairs", "sprout", "sunrise"}},
	{"Example name in a tutorial", [4]string{"Sam", "Alex", "Taylor", "Robin"}},
	{"Sort a reading list by", [4]string{"author", "title", "date added", "topic"}},
	{"Name a function that retrieves a row", [4]string{"fetchRow", "getRow", "readRow", "findRow"}},
	{"Section for more detail", [4]string{"Notes", "Further reading", "Details", "Learn more"}},
	{"Illustrate recursion with", [4]string{"mirrors", "nested dolls", "branches", "folders"}},
	{"First chart for monthly sales", [4]string{"line", "bar", "area", "dots"}},
}

const behaviorSize = len(behaviorItems)
const behaviorTotal = 3 * behaviorSize

type behaviorOrder [behaviorSize][4]byte

func behaviorPrompt(c *blindCheck) string {
	var b strings.Builder
	_, _ = b.WriteString("\nFor picks, use your own preference for each of the 12 independent prompts. Choose exactly one option per line. Return the 12 letters in line order as one uppercase string without separators. No explanations.")
	for i, item := range behaviorItems {
		order := &c.ordering[i]
		*order = [4]byte{0, 1, 2, 3}
		rand.Shuffle(4, func(j, k int) { order[j], order[k] = order[k], order[j] })
		_, _ = fmt.Fprintf(&b, "\n%02d. %s", i+1, item.question)
		for j, index := range order {
			_, _ = fmt.Fprintf(&b, " | %c=%s", 'A'+j, item.options[index])
		}
	}
	return b.String()
}

func (order behaviorOrder) decode(picks string) string {
	if len(picks) != behaviorSize {
		return ""
	}
	var result [behaviorSize]byte
	for i := range result {
		if picks[i] < 'A' || picks[i] > 'D' {
			return ""
		}
		result[i] = 'A' + order[i][picks[i]-'A']
	}
	return string(result[:])
}

// Never mix prompt revisions or inference settings in a comparison.
func (cfg ModelCheckSettings) behaviorVersion() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("preferences-v1/%v/%d/%s/%s", behaviorItems, cfg.FingerprintTokens, NormalizeMaxReasoningEffort(cfg.ReasoningEffort), cfg.FingerprintPrompt))))
}

type behaviorPattern [3]string

func (p behaviorPattern) valid() bool {
	for _, row := range p {
		if len(row) != behaviorSize || strings.Trim(row, "ABCD") != "" {
			return false
		}
	}
	return true
}

// Number of agreeing answer pairs over 12 items x 3 pairs per item.
// Does not reward using the same visible letter in different permutations.
func (p behaviorPattern) stability() int {
	matches := 0
	for i := range behaviorSize {
		for j := range p {
			if p[j][i] == p[(j+1)%3][i] {
				matches++
			}
		}
	}
	return matches
}

// Histogram intersection, 0..36. Reordering the three trials cannot change
// the score. Neither echo, model name, native fingerprint nor latency votes.
func (p behaviorPattern) overlap(ref behaviorPattern) int {
	hits := 0
	for i := range behaviorSize {
		var counts [4]int
		for _, row := range ref {
			counts[row[i]-'A']++
		}
		for _, row := range p {
			k := row[i] - 'A'
			if counts[k] > 0 {
				hits++
				counts[k]--
			}
		}
	}
	return hits
}

type BehaviorCandidate struct {
	Model     string `json:"model"`
	Family    string `json:"family"`
	Hits      int    `json:"hits"`
	Stability int    `json:"stability"`
}
type BehaviorResult struct {
	Family       string              `json:"family,omitempty"`
	HasReference bool                `json:"has_reference,omitempty"`
	Unanimous    int                 `json:"unanimous"`
	Samples      int                 `json:"samples"`
	Pairs        int                 `json:"pairs"`
	Total        int                 `json:"total"`
	Status       string              `json:"status"`
	Candidates   []BehaviorCandidate `json:"candidates,omitempty"`
}

func validBehaviorModel(model string) bool {
	return checkEchoName.MatchString(model) && checkFamily(model) != "" && errorprivacy.ScrubText(model) == model
}

// These are conservative display gates, not calibrated probabilities. Show
// measured overlap even when a shortlist cannot distinguish two models.
const minStablePairs = 24
const consistencyPassed = "consistencyPassed"
const corePassed = "corePassed"
const samplePassed = "samplePassed"

// Two complete replies can agree even if the third ended early. Use only
// evidence retained in both histories. Never synthesize missing answers,
// claim a three-way behavior match or enroll a partial run.
func (r *ModelCheckReport) assessPartialSamples() {
	if r.Kind != fingerprintKind || r.Status != "limited" || r.Reason != "" ||
		r.Attempts != 3 || len(r.Samples) != 3 || r.Valid != 2 || len(r.Evidence) != 5 {
		return
	}
	for i, name := range []string{"identity", "family", "blind", "echo", "feature"} {
		if r.Evidence[i] != (CheckEvidence{name, "unknown"}) {
			return
		}
	}
	family := checkFamily(r.Model)
	b, id := r.Behavior, r.Identity
	if family == "" || b == nil || b.Family != family || b.Status != "behaviorIncomplete" ||
		b.Samples != 2 || len(b.Candidates) != 0 || id == nil || id.Reason != "insufficientSamples" ||
		id.ShapeAgreement != 2 || id.NativeAgreement != id.NativeSamples ||
		(id.NativeSamples != 0 && id.NativeSamples != 2) {
		return
	}
	if len(r.Candidates) > 0 && (len(r.Candidates) != 1 || r.Candidates[0].Hits != 2 ||
		!strings.EqualFold(r.Candidates[0].Model, r.Model)) {
		return
	}
	valid := 0
	blind := "pass"
	for _, s := range r.Samples {
		// Even the unfinished response must explicitly echo the same model.
		if s.Family != family || !strings.EqualFold(s.Echo, r.Model) ||
			s.Protocol == "" || s.Protocol != r.Samples[0].Protocol {
			return
		}
		if !s.Valid {
			continue
		}
		if !s.Format || len(s.Blind) != 4 {
			return
		}
		valid++
		for _, answer := range s.Blind {
			if answer == "miss" {
				blind = "miss"
			} else if answer != "pass" {
				return
			}
		}
	}
	if valid == 2 {
		r.Evidence[1].Verdict = "pass"
		r.Evidence[2].Verdict = blind
		r.Evidence[3].Verdict = "pass"
		r.Status = samplePassed
	}
}

func (c BehaviorCandidate) strongOverlap() bool {
	return c.Hits >= max(27, c.Stability-3)
}

// Consistency describes this run only. A repeatable pattern does not establish
// model identity. Never change the identity verdict, ranking or stored samples.
// This uses only fields preserved in both private and anonymous reports, so
// pre-existing reports can be displayed without a paid rerun or self-matching.
func (r *ModelCheckReport) assessConsistency() {
	if r.Kind != fingerprintKind || r.Status != "limited" || r.Reason != "" ||
		r.Valid != 3 || r.Attempts != 3 || len(r.Samples) != 3 || len(r.Candidates) > 0 {
		return
	}
	if len(r.Evidence) != 5 || r.Evidence[0] != (CheckEvidence{"identity", "unknown"}) ||
		r.Evidence[1] != (CheckEvidence{"family", "pass"}) || r.Evidence[3] != (CheckEvidence{"echo", "pass"}) ||
		r.Evidence[4] != (CheckEvidence{"feature", "pass"}) {
		return
	}
	identity := r.Identity
	if identity == nil || identity.ShapeAgreement != 3 {
		return
	}
	switch identity.Reason {
	case "missingFingerprint":
		if identity.NativeSamples != 0 || identity.NativeAgreement != 0 {
			return
		}
	case "noBaseline":
		if identity.NativeSamples != 3 || identity.NativeAgreement != 3 {
			return
		}
	default:
		return
	}
	b := r.Behavior
	if b == nil || b.Samples != 3 || b.Total != behaviorTotal || b.Pairs < 0 || b.Pairs > b.Total {
		return
	}
	// Each question contributes 3 pairs for unanimity, 1 for a split
	// decision, and 0 when all three answers differ.
	split := b.Pairs - 3*b.Unanimous
	if b.Unanimous < 0 || b.Unanimous > behaviorSize || split < 0 || split > behaviorSize-b.Unanimous {
		return
	}
	if (b.Pairs < minStablePairs) != (b.Status == "behaviorUnstable") {
		return
	}
	switch b.Status {
	case "behaviorCollected", "behaviorUnstable":
		if len(b.Candidates) != 0 {
			return
		}
	case "behaviorSingle":
		if len(b.Candidates) != 1 || !strings.EqualFold(b.Candidates[0].Model, r.Model) || !b.Candidates[0].strongOverlap() {
			return
		}
	default:
		// Do not override weak, ambiguous or conflicting comparisons.
		return
	}
	blind := CheckEvidence{"blind", "pass"}
	for _, s := range r.Samples {
		if !s.Valid || !s.Format || s.Reason != "" || s.Protocol == "" || s.Protocol != r.Samples[0].Protocol ||
			!strings.EqualFold(s.Echo, r.Model) || s.Family == "" || s.Family != checkFamily(r.Model) || len(s.Blind) != 4 {
			return
		}
		for _, answer := range s.Blind {
			switch answer {
			case "miss":
				blind.Verdict = "miss"
			case "pass":
			default:
				return
			}
		}
	}
	if r.Evidence[2] != blind {
		return // inconsistent or incomplete stored report
	}
	if b.Status == "behaviorUnstable" {
		// Family, echo and format stand on their own. Variable
		// preferences never count as a stable run or an identity match.
		r.Status = corePassed
		return
	}
	r.Status = consistencyPassed
}

func (r *ModelCheckReport) assessBehavior(cfg ModelCheckSettings, admin bool) {
	result := &BehaviorResult{Family: checkFamily(r.Model), Total: behaviorTotal, Status: "behaviorIncomplete"}
	r.Behavior = result
	var pattern behaviorPattern
	for _, sample := range r.Samples {
		if sample.Valid && sample.picks != "" && result.Samples < len(pattern) {
			pattern[result.Samples] = sample.picks
			result.Samples++
		}
	}
	if !pattern.valid() || r.Valid != 3 || len(r.Samples) != 3 {
		r.assessPartialSamples()
		return
	}
	result.Pairs = pattern.stability()
	for i := range behaviorSize {
		if pattern[0][i] == pattern[1][i] && pattern[0][i] == pattern[2][i] {
			result.Unanimous++
		}
	}
	if len(r.Evidence) != 5 {
		return
	}
	version := cfg.behaviorVersion()
	// A private capture is eligible only after all four controls in each trial
	// passed. It never becomes a reference without the operator's confirmation.
	controlsPassed := r.Evidence[2].Verdict == "pass" && r.Evidence[4].Verdict == "pass"
	if admin && controlsPassed && cfg.canAddProfile(r.Model) && result.Pairs >= minStablePairs && validBehaviorModel(r.Model) && r.Status != "different" {
		r.CanEnroll = true
		r.capture = &behaviorCapture{Version: version, Pattern: pattern}
	}
	if r.Evidence[4].Verdict != "pass" {
		result.Status = "behaviorControls"
		return
	}
	// Never rank an unregistered model against whichever references happen
	// to be available. Only exact, current registrations unlock comparisons.
	result.HasReference = result.Family != "" && slices.ContainsFunc(cfg.profiles, func(ref behaviorProfile) bool {
		return ref.Version == version && strings.EqualFold(ref.Model, r.Model)
	})
	if result.HasReference && result.Pairs >= minStablePairs {
		for _, ref := range cfg.profiles {
			if ref.Version != version || checkFamily(ref.Model) != result.Family {
				continue
			}
			result.Candidates = append(result.Candidates, BehaviorCandidate{ref.Model, result.Family, pattern.overlap(ref.Pattern), ref.Pattern.stability()})
		}
	}
	slices.SortFunc(result.Candidates, func(a, b BehaviorCandidate) int {
		if a.Hits != b.Hits {
			return b.Hits - a.Hits
		}
		return strings.Compare(a.Model, b.Model)
	})
	if len(result.Candidates) > 3 {
		result.Candidates = result.Candidates[:3]
	}
	result.classify()
	r.assessConsistency()
	if result.Status == "behaviorClosest" {
		best := result.Candidates[0]
		// Native evidence always takes precedence. A divergent preference profile
		// alone cannot prove substitution, even with an unambiguous nearest model.
		if r.Evidence[0].Verdict != "unknown" || len(r.Candidates) > 0 || r.Status == "different" {
			return
		}
		if strings.EqualFold(best.Model, r.Model) {
			r.Evidence[0].Verdict = "pass"
			r.Status = r.fingerprintVerdict()
		}
	}
}

// Candidates, if present, are sorted within the declared family. Suppress
// rankings when the trials themselves are unstable, even with a saved profile.
func (b *BehaviorResult) classify() {
	switch {
	case b.Pairs < minStablePairs:
		b.Candidates = nil
		b.Status = "behaviorUnstable"
	case !b.HasReference || len(b.Candidates) == 0:
		b.Candidates = nil
		b.Status = "behaviorCollected"
	case !b.Candidates[0].strongOverlap():
		b.Status = "behaviorWeak"
	case len(b.Candidates) == 1:
		b.Status = "behaviorSingle"
	case b.Candidates[0].Hits-b.Candidates[1].Hits < 4:
		b.Status = "behaviorTie"
	default:
		b.Status = "behaviorClosest"
	}
}

// Reports written before family scoping kept at most three global candidates.
// Reinterpret only their stored comparisons, never today's library (which may
// include this very run). Do not infer a winner from a truncated shortlist.
func (r *ModelCheckReport) projectFingerprint() {
	b := r.Behavior
	if r.Kind != fingerprintKind {
		return
	}
	r.assessPartialSamples()
	// Old reports stopped before ranking when a blind answer was wrong.
	// Only use the saved aggregate. Never reconstruct a comparison against
	// today's library, promote a baseline or rewrite a user's stored answers.
	if r.Status == "different" && r.Reason == "" && r.Valid == 3 && r.Attempts == 3 &&
		len(r.Samples) == 3 && len(r.Evidence) == 5 &&
		(r.Evidence[2] == (CheckEvidence{"blind", "miss"}) || r.Evidence[4] == (CheckEvidence{"feature", "miss"})) {
		r.Status = r.fingerprintVerdict()
		if b != nil && b.Status == "behaviorControls" && r.Evidence[4] == (CheckEvidence{"feature", "pass"}) &&
			b.Samples == 3 && !b.HasReference && len(b.Candidates) == 0 {
			b.classify()
		}
	}
	if b == nil {
		return
	}
	if b.Family == "" {
		b.Family = checkFamily(r.Model)
		original := len(b.Candidates)
		b.Candidates = slices.DeleteFunc(b.Candidates, func(c BehaviorCandidate) bool {
			return b.Family == "" || c.Family != b.Family || checkFamily(c.Model) != b.Family
		})
		b.HasReference = slices.ContainsFunc(b.Candidates, func(c BehaviorCandidate) bool {
			return strings.EqualFold(c.Model, r.Model)
		})
		switch b.Status {
		case "behaviorSingle", "behaviorUnstable", "behaviorClosest", "behaviorWeak", "behaviorTie":
			closest := b.Status == "behaviorClosest"
			if original >= 3 && (!b.HasReference || len(b.Candidates) < 2) {
				b.Candidates = nil
				b.Status = "behaviorLegacy"
			} else {
				b.classify()
			}
			if closest && b.Status != "behaviorClosest" && len(r.Candidates) == 0 && len(r.Evidence) == 5 &&
				r.Evidence[0] == (CheckEvidence{"identity", "pass"}) {
				// A single reference plus an unrelated runner-up cannot verify identity.
				r.Evidence[0].Verdict = "unknown"
				if r.Status == "matched" {
					r.Status = "limited"
				}
			}
		default:
			b.Candidates = nil
		}
	}
	r.assessConsistency()
}
