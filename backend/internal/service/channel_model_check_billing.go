package service

import (
	"context"
	"log"
	"sync"
	"time"
)

// This capability is only created by the in-process, paid checker. No HTTP
// header, prompt or upstream field selects a billing policy.
type checkUsageKey struct{}
type receiptKey struct{}
type checkUsage struct {
	prioritizeOutput bool
	mu               sync.Mutex
	tasks            []UsageRecordTask
	closed           bool
}

func HoldModelCheckUsage(ctx context.Context, task UsageRecordTask) bool {
	if ctx == nil || task == nil {
		return false
	}
	u, _ := ctx.Value(checkUsageKey{}).(*checkUsage)
	if u == nil {
		return false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed {
		return false
	}
	u.tasks = append(u.tasks, task)
	return true
}

type CheckCharge struct {
	RequestID string  `json:"request_id"`
	Input     int     `json:"input_tokens"`
	Output    int     `json:"output_tokens"`
	Cost      float64 `json:"cost"`
	State     string  `json:"state"`
	Effort    string  `json:"effort,omitempty"`
}

type checkReceipt struct {
	user, key int64
	waive     bool
	charges   []CheckCharge
}

// Execute the normal mandatory recorders once, as soon as the local response
// has been checked. Their wrappers own the balance reservation until return.
func (u *checkUsage) settle(user, key int64, waive bool) []CheckCharge {
	u.mu.Lock()
	tasks := u.tasks
	u.tasks = nil
	u.closed = true
	u.mu.Unlock()
	receipt := &checkReceipt{user: user, key: key, waive: waive}
	for _, task := range tasks {
		func() {
			defer func() {
				if recover() != nil {
					log.Printf("model check usage recording failed, user=%d", user)
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			task(context.WithValue(ctx, receiptKey{}, receipt))
		}()
	}
	return receipt.charges
}

func checkReceiptFromContext(ctx context.Context, p *postUsageBillingParams) *checkReceipt {
	if ctx == nil {
		return nil
	}
	r, _ := ctx.Value(receiptKey{}).(*checkReceipt)
	if r == nil || p.Cost == nil || p.IsSubscriptionBill || p.SimpleModeKeyRateLimitOnly || p.User == nil || p.APIKey == nil || p.User.ID != r.user || p.APIKey.ID != r.key || p.APIKey.UserID != r.user {
		return nil
	}
	return r
}

func (r *checkReceipt) prepare(usage *UsageLog, p *postUsageBillingParams) {
	if !r.waive {
		return
	}
	// Preserve nominal and upstream costs, deduplication and usage statistics.
	cost := *p.Cost
	cost.ActualCost = 0
	cost.beforeMembership = 0
	p.Cost = &cost
	if usage != nil {
		usage.ActualCost = 0
	}
}

func (r *checkReceipt) record(id string, usage *UsageLog, p *postUsageBillingParams, applied bool, err error) {
	c := CheckCharge{RequestID: id, State: "unconfirmed"}
	if usage != nil {
		c.Input = usage.InputTokens + usage.CacheReadTokens + usage.CacheCreationTokens
		c.Output = usage.OutputTokens
		if usage.ReasoningEffort != nil {
			c.Effort = *usage.ReasoningEffort
		}
	}
	if applied && err == nil {
		c.State = "settled"
		c.Cost = p.Cost.ActualCost
		if r.waive {
			c.State = "waived"
			log.Printf("model check local preview waived, user=%d request_id=%q", r.user, id)
		}
	}
	r.charges = append(r.charges, c)
}
