package handler

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tidwall/gjson"
)

type replayCompletion uint8

const (
	noCompletion replayCompletion = iota
	keepFullResult
	useFullResult
)

// Only accept a completed Codex exec result and its own middle-truncated
// rendering. A common prefix, a blank result or matching call IDs alone cannot
// establish this. No inference across turns, item IDs, failures or extra fields.
func (r *toolOutputReplay) completion(call, first, extra *historyToolItem, x, y string) replayCompletion {
	// After stripping transport-only fields, require precisely the type,
	// call_id and output. An error indicator on either copy vetoes completion.
	if extra.index != first.index+1 || len(r.fields) != 3 || len(r.metadata) != 0 || len(r.codex) != 0 ||
		len(x)+len(y) > toolItemComparisonLimit || gjson.Get(call.raw, "status").Str == "failed" {
		return noCompletion
	}
	if codexRecoveryPair(call, first, extra, x, y) {
		return useFullResult
	}
	if first.kind != "function_call" || (r.call.name != "exec_command" && r.call.name != "write_stdin") ||
		gjson.Get(first.raw, "id").Raw != gjson.Get(extra.raw, "id").Raw {
		return noCompletion
	}
	if codexPreviewOf(x, y) {
		return useFullResult
	}
	if codexPreviewOf(y, x) {
		return keepFullResult
	}
	return noCompletion
}

// Match the complete response header, including chunk, duration, successful
// exit and original token count. Never interpret arbitrary tool JSON as text.
var codexExecHeader = regexp.MustCompile(`^Chunk ID: [0-9a-f]{6,64}\nWall time: [0-9]+\.[0-9]{4} seconds\nProcess exited with code 0\nOriginal token count: ([1-9][0-9]*)$`)
var codexOmission = regexp.MustCompile(`…([1-9][0-9]*) (tokens|chars) truncated…`)

func codexPreviewOf(preview, full string) bool {
	const delimiter = "\nOutput:\n"
	const warning = "Warning: truncated output (original token count: "
	header, partial, ok := strings.Cut(preview, delimiter)
	if !ok || len(header) > 256 || !strings.HasPrefix(partial, warning) {
		return false
	}
	body, ok := strings.CutPrefix(full, header+delimiter)
	if !ok || strings.HasPrefix(body, warning) || !utf8.ValidString(body) {
		return false
	}
	match := codexExecHeader.FindStringSubmatch(header)
	tokens := strconv.Itoa((len(body) + 3) / 4)
	if match == nil || match[1] != tokens {
		return false
	}
	lines := strings.Count(body, "\n")
	if !strings.HasSuffix(body, "\n") {
		lines++
	}
	snippet, ok := strings.CutPrefix(partial, warning+tokens+")\nTotal output lines: "+strconv.Itoa(lines)+"\n\n")
	if !ok {
		return false
	}
	markers := codexOmission.FindAllStringSubmatchIndex(snippet, 2)
	if len(markers) != 1 || codexOmission.MatchString(body) {
		return false
	}
	m := markers[0]
	head, tail := snippet[:m[0]], snippet[m[1]:]
	if len(head) == 0 || len(tail) == 0 || len(head)+len(tail) >= len(body) ||
		!strings.HasPrefix(body, head) || !strings.HasSuffix(body, tail) {
		return false
	}
	// Codex splits its byte budget in half, rounding the two retained
	// slices down to UTF-8 boundaries. Verify the reported omission too.
	return matchesCodexOmission(body, head, tail, snippet[m[2]:m[3]], snippet[m[4]:m[5]])
}

func matchesCodexOmission(body, head, tail, count, unit string) bool {
	middle := body[len(head) : len(body)-len(tail)]
	_, left := utf8.DecodeRuneInString(middle)
	_, right := utf8.DecodeLastRuneInString(middle)
	for half := len(head); half < len(head)+left; half++ {
		for budget := 2 * half; budget <= 2*half+1 && budget < len(body); budget++ {
			rest := budget - half
			if rest < len(tail) || rest >= len(tail)+right {
				continue
			}
			if unit == "chars" {
				return count == strconv.Itoa(utf8.RuneCountInString(middle))
			}
			if budget%4 == 0 && count == strconv.Itoa((len(body)-budget+3)/4) {
				return true
			}
		}
	}
	return false
}
