//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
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
