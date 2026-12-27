package service

import (
	"context"
	"encoding/json"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

// The selector runs against both watched lists. Only the selected raw entries
// can be removed. An empty selection means the report is no longer available.
type ModelCheckSelector func(private, shared []string) ModelCheckRemoval
type ModelCheckRemoval struct {
	Private, Shared string
	NextStatus      string
	ExpiresAt       time.Time
}

// As for CheckJob, the handler has already checked group visibility. Neither
// scope accepts an owner ID. Moderating a public copy never reads private data.
func (s *ChannelMonitorV2Service) DeleteCheck(ctx context.Context, user int64, admin bool, t ModelCheckTarget, scope, id string) error {
	allowed := scope == "mine" || (scope == "shared" && admin)
	if _, err := uuid.Parse(id); err != nil || !t.valid() || user <= 0 || !allowed {
		return errCheckScope
	}
	if s.checks == nil || s.checks.store == nil {
		return errCheckUnavailable
	}
	var privateKey, latestKey string
	if scope == "mine" {
		privateKey = t.mine(user)
	}
	if t.Kind == fingerprintKind {
		latestKey = checkPrefix + "latest:" + checkPair(t.GroupID, t.Model)
	}
	removed, err := s.checks.store.RemoveReport(ctx, privateKey, t.shared(), latestKey, t.selectRemoval(id, scope == "mine"))
	if err != nil {
		return errCheckUnavailable
	}
	if !removed {
		return infraerrors.New(404, "CHECK_NOT_FOUND", "检测记录已删除或已过期，请刷新历史。")
	}
	return nil
}

func (t ModelCheckTarget) selectRemoval(id string, mine bool) ModelCheckSelector {
	return func(private, shared []string) ModelCheckRemoval {
		var removal ModelCheckRemoval
		var owner storedCheckReport
		cutoff := time.Now().Add(-checkTTL)
		if mine {
			for _, raw := range private {
				var r storedCheckReport
				if json.Unmarshal([]byte(raw), &r) == nil && r.ID == id && r.ModelCheckTarget == t && r.Status != "running" && r.At.After(cutoff) {
					owner, removal.Private = r, raw
					break
				}
			}
			if removal.Private == "" {
				return ModelCheckRemoval{}
			}
		}
		for i, raw := range shared {
			var r ModelCheckReport
			if json.Unmarshal([]byte(raw), &r) != nil || r.ModelCheckTarget != t || r.ID == "" || !r.At.After(cutoff) || r.Status == "running" {
				continue
			}
			match := r.ID == id
			if mine {
				// Pre-link histories used independent UUIDs but were saved with
				// exactly the same completion instant, duration and outcome.
				match = r.ID == owner.SharedID
				if owner.SharedID == "" {
					match = r.At.Equal(owner.At) && r.Duration == owner.Duration && r.Status == owner.Status && r.Valid == owner.Valid
				}
			}
			if match {
				if removal.Shared != "" {
					return ModelCheckRemoval{}
				}
				removal.Shared = raw
			} else if i > 0 && removal.NextStatus == "" && t.Kind == fingerprintKind {
				removal.NextStatus, removal.ExpiresAt = r.Status, r.At.Add(checkTTL)
			}
		}
		return removal
	}
}
