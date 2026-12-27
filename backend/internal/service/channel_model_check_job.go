package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

// Limit retained reply buffers per worker even when many users confirm at once.
var modelCheckSlots = make(chan struct{}, 12)

func WaitModelChecks(ctx context.Context) {
	if len(modelCheckSlots) == 0 {
		return
	}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for len(modelCheckSlots) > 0 {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// A single max-effort drawing can stream for several minutes. These budgets
// apply only to in-process checks, independently of the public HTTP gateway.
func (t ModelCheckTarget) timeout() time.Duration {
	if t.Kind == svgKind {
		return 15 * time.Minute
	}
	return 5 * time.Minute
}

func (t ModelCheckTarget) leaseTTL() time.Duration {
	if t.Kind == svgKind {
		// Keep polling and duplicate protection alive during the gateway's
		// post-deadline drain, settlement, and report persistence.
		return t.timeout() + 5*time.Minute
	}
	return t.timeout() + 3*time.Minute
}

func (t ModelCheckTarget) active(user int64) string {
	return fmt.Sprintf("%sactive:%d:%s", checkPrefix, user, t.suffix())
}

func (m *modelChecks) pending(ctx context.Context, user int64, t ModelCheckTarget) (*ModelCheckReport, error) {
	key := t.active(user)
	values, err := m.store.GetMany(ctx, []string{key})
	if err != nil {
		return nil, errCheckUnavailable
	}
	raw := values[key]
	if raw == "" {
		return nil, nil
	}
	var job ModelCheckReport
	if json.Unmarshal([]byte(raw), &job) != nil || job.ModelCheckTarget != t || job.Status != "running" {
		return nil, errCheckUnavailable
	}
	return &job, nil
}

// The handler has checked current group visibility. Status polling is private,
// bounded and read-only. It does not recompute the 30-day market or call a model.
func (s *ChannelMonitorV2Service) CheckJob(ctx context.Context, user int64, t ModelCheckTarget, id string) (*ModelCheckReport, error) {
	if _, err := uuid.Parse(id); err != nil || user <= 0 || !t.valid() {
		return nil, errCheckScope
	}
	if s.checks == nil || s.checks.store == nil {
		return nil, errCheckUnavailable
	}
	job, err := s.checks.pending(ctx, user, t)
	if err != nil {
		return nil, err
	}
	if job != nil && job.ID == id {
		return job, nil
	}
	records, err := s.checks.store.List(ctx, t.mine(user), 0, 5)
	if err != nil {
		return nil, errCheckUnavailable
	}
	for _, raw := range records {
		var r ModelCheckReport
		if json.Unmarshal([]byte(raw), &r) == nil && r.ModelCheckTarget == t && r.ID == id && r.At.After(time.Now().Add(-checkTTL)) {
			r.projectFingerprint()
			return &r, nil
		}
	}
	return nil, infraerrors.New(404, "CHECK_NOT_FOUND", "任务记录不可用，请刷新历史并核对使用记录。")
}

func (s *ChannelMonitorV2Service) RunModelCheck(ctx context.Context, user int64, ip string, input ModelCheckInput) (*ModelCheckReport, error) {
	if _, err := uuid.Parse(input.QuoteID); err != nil || !input.Confirm {
		return nil, errCheckChanged
	}
	p, err := s.planCheck(ctx, user, input)
	if err != nil {
		return nil, err
	}
	select {
	case modelCheckSlots <- struct{}{}:
	default:
		return nil, errCheckUnavailable
	}
	report := ModelCheckReport{ID: uuid.NewString(), ModelCheckTarget: input.ModelCheckTarget, Status: "running", At: time.Now().UTC(), KeyID: input.KeyID, RequestedEffort: p.quote.Effort}
	raw, _ := json.Marshal(report)
	report.runningData = string(raw)
	// The single-use ticket, user cooldown and exclusive per-target lease are
	// committed together. A lost HTTP response can be recovered from history.
	if err = s.checks.claim(ctx, user, input.QuoteID, p.version(input), p.config.Cooldown, input.ModelCheckTarget, report.runningData); err != nil {
		<-modelCheckSlots
		return nil, err
	}
	go s.executeCheck(user, ip, p, input, report)
	return &report, nil
}

func (s *ChannelMonitorV2Service) executeCheck(user int64, ip string, p *checkPlan, input ModelCheckInput, r ModelCheckReport) {
	defer func() { <-modelCheckSlots }()
	started := time.Now()
	defer func() {
		if recover() != nil {
			r.Status = "failed"
			r.Reason = "internalError"
			log.Printf("model check failed, job=%s", r.ID)
		}
		r.At = time.Now().UTC()
		r.Duration = time.Since(started).Milliseconds()
		save, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.checks.save(save, user, r); err != nil {
			log.Printf("model check result unavailable, job=%s user=%d", r.ID, user)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), input.timeout())
	defer cancel()
	for n := 0; n < p.requests; n++ {
		if ctx.Err() != nil {
			r.Reason = "timedOut"
			break
		}
		if n > 0 {
			p.prompt, p.challenge, _ = makeFingerprintPrompt(p.config)
		}
		r.Attempts++
		sample, art := s.checkOnce(ctx, user, ip, p, input)
		r.Samples = append(r.Samples, sample)
		if sample.Valid {
			r.Valid++
		}
		if r.Kind == svgKind {
			r.SVG = art
			r.Reason = sample.Reason
			r.Status = "incomplete"
			if sample.Valid && art != "" {
				r.Status = "ready"
			}
			return
		}
		if sample.Reason == "rejected" || sample.Reason == "internalError" || sample.Reason == "timedOut" {
			break
		}
	}
	r.summarize(p.config.References, p.key.User.IsAdmin())
	r.assessBehavior(p.config, p.key.User.IsAdmin())
}

func (s *ChannelMonitorV2Service) checkOnce(ctx context.Context, user int64, ip string, p *checkPlan, in ModelCheckInput) (sample CheckSample, art string) {
	usage := &checkUsage{prioritizeOutput: in.PrioritizeOutput}
	started := time.Now()
	defer func() {
		if recover() != nil {
			sample = CheckSample{Reason: "internalError"}
			art = ""
		}
		sample.Duration = time.Since(started).Milliseconds()
		// Keep supplier usage. Only failures in the local collector/preview
		// qualify for a waiver, never an upstream 408/504 or a normal refusal.
		waive := in.Kind == svgKind && (sample.Reason == "tooLarge" || sample.Reason == "previewBlocked" ||
			sample.Reason == "internalError" || sample.Reason == "animationDeadline")
		sample.Charges = usage.settle(user, in.KeyID, waive)
	}()
	body, path := modelCheckRequest(p, in)
	req, err := http.NewRequestWithContext(context.WithValue(ctx, checkUsageKey{}, usage), http.MethodPost, "http://localhost"+path, bytes.NewReader(body))
	if err != nil {
		sample.Reason = "internalError"
		return
	}
	probe := &paidProbe{owner: user, credential: p.key.Key, ip: ip}
	if in.Kind == svgKind {
		probe.animation = &checkSVGStream{}
	}
	res, err := s.probe.localProbeRequest(req, in.KeyID, in.GroupID, probe)
	if err != nil || res == nil {
		switch {
		case errors.Is(err, errProbeOverflow):
			sample.Reason = "tooLarge"
		case in.Kind == svgKind && ctx.Err() == context.DeadlineExceeded:
			sample.Reason = "animationDeadline"
		case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded):
			sample.Reason = "timedOut"
		default:
			sample.Reason = "rejected"
		}
		return
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		sample.Reason = "rejected"
		sample.HTTP = res.StatusCode
		if res.StatusCode == http.StatusGatewayTimeout || res.StatusCode == http.StatusRequestTimeout || res.StatusCode == 524 {
			sample.Reason = "timedOut"
		}
		return
	}
	// A detached gateway can finish during its usage drain. Validate the
	// actual response first, even if the job deadline has just elapsed.
	late := in.Kind == svgKind && ctx.Err() == context.DeadlineExceeded
	if probe.animation != nil && probe.animation.started {
		return probe.animation.result(late)
	}
	sample, art = readCheckSample(res.Body, in.ModelCheckTarget, p.challenge)
	if late && sample.Reason == "badResponse" {
		sample.Reason = "animationDeadline"
	}
	return sample, art
}
