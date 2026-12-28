//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestModelCheckSVGCompatibility(t *testing.T) {
	for _, tc := range []struct{ name, src, expected string }{
		{"reuse", `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><defs><g id="rim"><circle r="30"/><path d="M0 30V-30"/></g></defs><use xlink:href="#rim" x="80" y="210"/><use href="#rim" x="320" y="210"/><animate attributeName="x" begin="0" dur="1.2" values="0;5;0"/></svg>`, `translate(320 210)`},
		{"separators", `<svg xml:space="preserve" aria-labelledby="t"><!-- ----- spokes ----- --><circle><animate attributeName="r" values="1;2" dur="2s"/></circle></svg>`, `dur="2s"`},
		{"unitless", `<svg><g><path d="M10 0L0 10"/><animateTransform type="rotate" from="0" to="360" dur=".75" begin="+0"/></g></svg>`, `dur=".75s"`},
		{"css", `<svg><style><![CDATA[/* wheel */ .rim, .pedal {stroke: #123; transform-origin: 50% 50%; animation: roll 1.6s linear infinite} @keyframes roll {from {transform:rotate(0deg)} to {transform: rotate(360deg);}}]]></style><g class="rim"><circle r="10"/></g></svg>`, `values="0;360"`},
		{"road", `<svg><style>@keyframes move {0%{transform:translateX(0)}50%{transform:translateX(-15px)}100%{transform:translateX(-30px)}}</style><rect style="fill:url(#paint);animation: 1500ms linear -0.5s infinite move"/></svg>`, `keyTimes="0;0.5;1"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sample, art := checkSVGText("```svg\n"+tc.src+"\n```", CheckSample{})
			require.True(t, sample.Valid, sample.PreviewIssue)
			require.Empty(t, sample.PreviewIssue)
			for _, result := range []string{art, publicAnimation(art)} {
				require.Contains(t, result, tc.expected)
				require.Empty(t, validateAnimation(result))
				for _, bad := range []string{"<use", "href=", "<style", "@keyframes", "animation:"} {
					require.NotContains(t, result, bad)
				}
			}
		})
	}
}
func TestModelCheckSVGCompatibilityRejectsUnsafeAndStatic(t *testing.T) {
	for _, fragment := range []string{`<use href="https://example.invalid"/>`, `<g id="a"><use href="#a"/></g>`, `<use href="#a"/><g id="a"/><g id="a"/>`, `<style>.x{fill:url(http://example.invalid)}</style><g class="x"/>`, `<style>@import "a"</style>`, `<circle style="fill:url(#a)" onclick="x"/>`, `<style><script/></style>`, `<animate attributeName="href" dur="1"/>`, `<animate attributeName="x" dur="0.001"/>`, `<g id="a"/><use href="#a" onload="x"/>`, strings.Repeat(`<animate attributeName="x" dur="1"/>`, 81)} {
		sample, art := checkSVGText(`<svg><circle r="2"><animate attributeName="x" dur="1" values="0;1"/></circle>`+fragment+`</svg>`, CheckSample{})
		require.False(t, sample.Valid, fragment)
		require.Empty(t, art)
		require.Equal(t, "previewBlocked", sample.Reason)
		require.NotEmpty(t, sample.PreviewIssue)
	}
	sample, art := checkSVGText("<svg><circle/></svg>", CheckSample{})
	require.Empty(t, art)
	require.Equal(t, "svgStatic", sample.PreviewIssue)
}
func TestModelCheckChatArraySVG(t *testing.T) {
	for _, field := range []string{"delta", "message"} {
		var stream checkSVGStream
		stream.write([]byte(fmt.Sprintf(`data: {"choices":[{"%s":{"content":[{"type":"reasoning","text":"<svg><script/></svg>"},{"type":"text","text":"<svg><g>"},{"type":"text","text":"<animateTransform dur=\"2\" type=\"rotate\" from=\"0\" to=\"360\"/></g></svg>"}]},"finish_reason":"stop"}]}`, field)))
		sample, art := stream.result(false)
		require.True(t, sample.Valid)
		require.Equal(t, "Chat", sample.Protocol)
		require.NotContains(t, art, "script")
	}
}

type removalStore struct {
	ModelCheckStore
	calls int
}

func (s *removalStore) RemoveReport(ctx context.Context, private, public, latest string, selectRows ModelCheckSelector) (bool, error) {
	s.calls++
	return false, nil
}

func TestModelCheckRemoval(t *testing.T) {
	ctx := context.Background()
	m, _ := checkTestStore(t)
	target := ModelCheckTarget{GroupID: 8, Model: "deepseek-v4.1-flash-1214", Kind: fingerprintKind}
	report := ModelCheckReport{ID: uuid.NewString(), ModelCheckTarget: target, Status: "limited", Valid: 3, At: time.Now(), Duration: 123}
	require.NoError(t, m.save(ctx, 12, report))
	mine, _ := m.store.List(ctx, target.mine(12), 0, 5)
	shared, _ := m.store.List(ctx, target.shared(), 0, 5)
	require.Len(t, mine, 1)
	require.Len(t, shared, 1)
	var owner storedCheckReport
	require.NoError(t, json.Unmarshal([]byte(mine[0]), &owner))
	require.NotEmpty(t, owner.SharedID)
	require.NotContains(t, shared[0], "shared_id")
	require.NotContains(t, shared[0], report.ID)
	selectRows := target.selectRemoval(report.ID, true)
	got := selectRows(mine, shared)
	require.Equal(t, mine[0], got.Private)
	require.Equal(t, shared[0], got.Shared)
	require.Empty(t, selectRows(nil, shared))
	require.Empty(t, target.selectRemoval(owner.SharedID, true)(mine, shared))
	require.Equal(t, ModelCheckRemoval{Shared: shared[0]}, target.selectRemoval(owner.SharedID, false)(nil, shared))
	require.Equal(t, ModelCheckRemoval{Private: mine[0]}, selectRows(mine, nil))
	legacy, err := json.Marshal(report)
	require.NoError(t, err)
	require.Equal(t, shared[0], selectRows([]string{string(legacy)}, shared).Shared)
	require.Empty(t, selectRows([]string{string(legacy)}, append(shared, shared...)))
	report.At = report.At.Add(time.Nanosecond)
	other, err := json.Marshal(report)
	require.NoError(t, err)
	require.Empty(t, selectRows([]string{string(other)}, shared).Shared)
	target.GroupID++
	require.Empty(t, target.selectRemoval(report.ID, true)(mine, shared))
	store := &removalStore{}
	s := ChannelMonitorV2Service{checks: &modelChecks{store: store}}
	require.ErrorIs(t, s.DeleteCheck(ctx, 1, false, target, "shared", owner.SharedID), errCheckScope)
	require.ErrorIs(t, s.DeleteCheck(ctx, 0, true, target, "shared", owner.SharedID), errCheckScope)
	require.ErrorIs(t, s.DeleteCheck(ctx, 1, true, target, "mine:12", report.ID), errCheckScope)
	require.ErrorIs(t, s.DeleteCheck(ctx, 1, true, target, "mine", "invalid"), errCheckScope)
	require.Zero(t, store.calls)
	require.Error(t, s.DeleteCheck(ctx, 1, false, target, "mine", report.ID))
	require.Error(t, s.DeleteCheck(ctx, 1, true, target, "shared", owner.SharedID))
	require.Equal(t, 2, store.calls)
}

func TestModelCheckSplitSVGNames(t *testing.T) {
	const doc = "<\nsvg viewBox=\"0 0 400 300\"><\ng><\r\ncircle r=\"12\"><\tanimate attributeName=\"cx\" values=\"0;20;0\" dur=\"2s\"/></\ncircle></\ng></\nsvg>"
	var stream checkSVGStream
	for _, part := range []string{doc[:1], doc[1:38], doc[38:]} {
		stream.write([]byte(fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", part)))
	}
	stream.write([]byte("data: {\"choices\":[{\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	sample, art := stream.result(false)
	require.True(t, sample.Valid, sample.PreviewIssue)
	for _, drawing := range []string{art, publicAnimation(art)} {
		require.Contains(t, drawing, "<animate")
		require.Empty(t, validateAnimation(drawing))
	}
	for _, extra := range []string{"<\nscript/>", "<\nimage href=\"https://example.invalid\"/>", "<\ng onload=\"x\"/>", "<\ng>", "<\nsvg/>", "<\npath fill=\"url(//example.invalid)\"/>"} {
		_, ok := checkAnimation(strings.Replace(doc, "</\nsvg>", extra+"</\nsvg>", 1))
		require.False(t, ok, extra)
	}
	partial, art := checkSVGText(doc[:len(doc)-8], CheckSample{})
	require.Empty(t, art)
	require.Equal(t, "truncated", partial.Reason)
}

func TestModelCheckAnimationInstructions(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	cfg.SVGPrompt = "Custom subject"
	for _, platform := range []string{PlatformGemini, PlatformMiniMax, PlatformDeepseek, PlatformOpenAI} {
		prompt := (ModelCheckTarget{Model: "demo", Kind: svgKind}).animationPrompt(platform, cfg)
		require.True(t, strings.HasPrefix(prompt, cfg.SVGPrompt))
		require.Equal(t, platform == PlatformGemini || platform == PlatformMiniMax, strings.Contains(prompt, "3000–3800"))
		p := &checkPlan{group: &Group{Platform: platform}, key: &APIKey{}, prompt: prompt, config: cfg, requests: 1, quote: ModelCheckQuote{OutputTokens: cfg.SVGTokens}}
		input := ModelCheckInput{ModelCheckTarget: ModelCheckTarget{Model: "demo", Kind: svgKind}}
		body, _ := modelCheckRequest(p, input)
		var request struct {
			Input    string `json:"input"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
			Stream bool   `json:"stream"`
			Max    int    `json:"max_tokens"`
			Effort string `json:"reasoning_effort"`
		}
		require.NoError(t, json.Unmarshal(body, &request))
		require.True(t, request.Stream)
		if platform == PlatformOpenAI {
			require.Equal(t, prompt, request.Input)
		} else {
			require.Len(t, request.Messages, 1)
			require.Equal(t, prompt, request.Messages[0].Content)
			require.Equal(t, cfg.SVGTokens, request.Max)
			require.Equal(t, "max", request.Effort)
		}
		version := p.version(input)
		p.prompt += " changed"
		require.NotEqual(t, version, p.version(input))
	}
}

func TestModelCheckOptionalOutputPriority(t *testing.T) {
	for _, tc := range []struct{ platform, model, effort, want string }{
		{PlatformGemini, "gemini-4-hydrogen", "max", "medium"},
		{PlatformMiniMax, "MiniMax-M4", "max", "high"},
		{PlatformMiniMax, "MiniMax-M4", "high", ""},
		{PlatformGemini, "gemini-4-hydrogen", "medium", ""},
		{PlatformGemini, "gemini-4-carbon", "max", ""},
		{PlatformDeepseek, "MiniMax-M4", "max", ""},
		{PlatformDeepseek, "deepseek-v4.1-flash-1214", "max", "high"},
		{PlatformDeepseek, "deepseek-v4.1-flash-1214", "high", ""},
		{PlatformOpenAI, "gpt-6.2-sol", "max", "high"},
		{PlatformComposite, "GPT-6.2-SOL", "xhigh", "high"},
		{PlatformOpenAI, "gpt-6.3-astra", "max", ""},
	} {
		in := ModelCheckInput{ModelCheckTarget: ModelCheckTarget{Model: tc.model, Kind: fingerprintKind}}
		require.Empty(t, in.outputEffort(tc.platform, tc.effort))
		in.Kind = svgKind
		effort := in.outputEffort(tc.platform, tc.effort)
		require.Equal(t, tc.want, effort)
		if effort == "" {
			continue
		}
		p := &checkPlan{group: &Group{Platform: tc.platform}, key: &APIKey{}, config: DefaultModelCheckSettings(), requests: 1, quote: ModelCheckQuote{Effort: tc.effort, OutputTokens: 32000}}
		initial := p.version(in)
		in.PrioritizeOutput = true
		require.NotEqual(t, initial, p.version(in))
		p.quote.Effort = effort
		body, path := modelCheckRequest(p, in)
		if tc.platform == PlatformOpenAI || tc.platform == PlatformComposite {
			require.Equal(t, "/v1/responses", path)
			require.Equal(t, tc.want, gjson.GetBytes(body, "reasoning.effort").String())
			require.Equal(t, int64(32000), gjson.GetBytes(body, "max_output_tokens").Int())
			continue
		}
		require.Equal(t, "/v1/chat/completions", path)
		require.Contains(t, string(body), `"reasoning_effort":"`+tc.want+`"`)
		require.Contains(t, string(body), `"max_tokens":32000`)
	}
}

func TestModelCheckRiderPrompt(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	for _, tc := range []struct{ platform, model string }{
		{PlatformDeepseek, "deepseek-v4.1-flash-1214"},
		{PlatformOpenAI, "gpt-6.2-sol"},
	} {
		in := ModelCheckInput{ModelCheckTarget: ModelCheckTarget{Kind: svgKind, Model: tc.model}}
		p := checkPlan{group: &Group{Platform: tc.platform}, config: cfg, prompt: in.animationPrompt(tc.platform, cfg), requests: 1, quote: ModelCheckQuote{OutputTokens: cfg.SVGTokens}}
		require.Equal(t, cfg.SVGPrompt+riderInstructions, p.prompt)
		body, _ := modelCheckRequest(&p, in)
		require.Contains(t, string(body), `"max"`)
		require.True(t, gjson.GetBytes(body, "stream").Bool())
	}
}

func TestModelCheckSVGClockAndMetadata(t *testing.T) {
	const drawing = `<svg xml:lang="en" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape">
<g inkscape:label="wheel"><circle r="20"/><animateTransform type="rotate" from="0" to="360" dur="00:00:01.50" begin="-00:00.25" repeatCount="indefinite"/></g></svg>`
	sample, art := checkSVGText(drawing, CheckSample{})
	require.True(t, sample.Valid, sample.PreviewIssue)
	for _, doc := range []string{art, publicAnimation(art)} {
		require.Empty(t, validateAnimation(doc))
		require.Contains(t, doc, `dur="1.5s"`)
		require.Contains(t, doc, `begin="-0.25s"`)
		require.NotContains(t, doc, "inkscape")
		require.NotContains(t, doc, "xml:lang")
	}
	for _, attr := range []string{`xml:base="https://example.invalid"`, `inkscape:href="#x"`, `onbegin="load()"`, `fill="url(https://example.invalid)"`} {
		_, ok := checkAnimation(strings.Replace(drawing, `xml:lang="en"`, attr, 1))
		require.False(t, ok, attr)
	}
	for _, clock := range []string{"00:02:01", "00:00.001", "00:70", "click", "url(#bad)"} {
		_, ok := checkAnimation(strings.Replace(drawing, "00:00:01.50", clock, 1))
		require.False(t, ok, clock)
	}
}

func TestModelCheckGeminiAnimationUpstreamThinking(t *testing.T) {
	upstream := &gemini5MDFixUpstreamStub{
		respond: func(_ int, _ *http.Request, _ []byte) *http.Response {
			sse := "data: " + `{"candidates":[{"content":{"role":"model","parts":[{"text":"test"}]},"finishReason":"STOP"}]}` + "\n\n"
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse))}
		},
	}
	svc := newGemini5MDTestService(upstream, nil)
	for i, tc := range []struct {
		effort, want string
		prefer       bool
	}{
		{"max", "high", false},
		{"medium", "medium", true},
		{"medium", "high", false},
	} {
		ctx := context.WithValue(context.Background(), checkUsageKey{}, &checkUsage{prioritizeOutput: tc.prefer})
		p := &checkPlan{group: &Group{Platform: PlatformGemini}, prompt: "test", requests: 1, quote: ModelCheckQuote{Effort: tc.effort, OutputTokens: 32000}}
		body, path := modelCheckRequest(p, ModelCheckInput{ModelCheckTarget: ModelCheckTarget{Model: "gemini-4-hydrogen", Kind: svgKind}, PrioritizeOutput: tc.prefer})
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, path, strings.NewReader(string(body)))
		_, err := svc.ForwardAsChatCompletions(ctx, c, newGemini5MDTestAccount(), body)
		require.NoError(t, err)
		require.Len(t, upstream.capturedBody, i+1)
		require.Equal(t, tc.want, gjson.GetBytes(upstream.capturedBody[i], "generationConfig.thinkingConfig.thinkingLevel").String())
	}
}

func TestModelCheckRebuildDrawingAttributes(t *testing.T) {
	const doc = `<svg viewBox="0 0 400 300" xmlns:xlink="http://www.w3.org/1999/xlink" overflow="hidden" aria-label="Pelican: riding">
<defs><linearGradient id="sky.blue" href="#ocean"/><linearGradient id="ocean"><stop id="tint" offset="0" stop-color="#086"/></linearGradient></defs>
<animateTransform xlink:href="#wheel" type="rotate" from="0 80 170" to="360 80 170" dur="2s" repeatCount="indefinite"/>
<g id="wheel" data-artist="private" pointer-events="none"><circle cx="80" cy="170" r="50" fill="url( '#sky.blue' )"/><path stroke="white" d="M30 170h100"/></g>
<circle id="sun" r="12" cy="32" style="fill:url(&quot;#sky.blue&quot;)"/>
<animate href="#sun" attributeName="cx" values="80;300;80" dur="2s" repeatCount="indefinite"/>
</svg>`
	s, art := checkSVGText(doc, CheckSample{})
	require.True(t, s.Valid, s.PreviewIssue)
	for _, drawing := range []string{art, publicAnimation(art)} {
		require.NotEmpty(t, drawing)
		require.Empty(t, validateAnimation(drawing))
		require.NotContains(t, drawing, "href")
		require.NotContains(t, drawing, "private")
		require.NotContains(t, drawing, "pointer-events")
		require.Equal(t, 2, strings.Count(drawing, "<stop "))
		require.Equal(t, 1, strings.Count(drawing, `id="tint"`))
		require.Contains(t, drawing, `</path><animateTransform`)
		require.Contains(t, drawing, `id="sun" r="12"><animate `)
		require.Equal(t, 2, strings.Count(drawing, "url(#sky.blue)"))
	}
	for _, change := range []struct{ from, to string }{
		{"#wheel", "#unknown"}, {"#wheel", "https://example.invalid/wheel"}, {"#wheel", "#sky.blue"},
		{"#sun", "#wheel/child"}, {"#sun", "//example.invalid/shape"},
		{"#ocean", "#sky.blue"}, {"#ocean", "#sun"}, {"#ocean", "https://example.invalid/sky"},
		{"overflow", "onload"}, {"overflow", "ONCLICK"}, {"'#sky.blue'", "'//example.invalid'"},
		{"attributeName=\"cx\"", "attributeName=\"href\""}, {"pointer-events=\"none\"", "unknown=\"url(https://example.invalid)\""},
	} {
		s, art := checkSVGText(strings.Replace(doc, change.from, change.to, 1), CheckSample{})
		require.False(t, s.Valid, change)
		require.Equal(t, "previewBlocked", s.Reason)
		require.Empty(t, art)
	}
}
