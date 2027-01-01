package service

import "context"

// Only the account management list opts into an administrator's presentation order.
const AccountDisplaySort = "display_order"

type accountDisplayOwnerKey struct{}

func WithAccountDisplayOwner(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, accountDisplayOwnerKey{}, id)
}

func AccountDisplayOwner(ctx context.Context) int64 {
	id, _ := ctx.Value(accountDisplayOwnerKey{}).(int64)
	return id
}

// Deliberately omit credentials, notes, usage and live scheduling data.
type AccountDisplayItem struct {
	ID           int64                 `json:"id"`
	Name         string                `json:"name"`
	Platform     string                `json:"platform"`
	Status       string                `json:"status"`
	Schedulable  bool                  `json:"schedulable"`
	NamePosition int                   `json:"name_position"`
	Groups       []AccountDisplayGroup `json:"groups"`
}

type AccountDisplayGroup struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Fallback bool   `json:"fallback"`
}

type AccountDisplayOrder struct {
	Version int64                `json:"version"`
	Custom  bool                 `json:"custom"`
	Items   []AccountDisplayItem `json:"items"`
}

type AccountDisplayOrderStore interface {
	GetAccountDisplayOrder(ctx context.Context, adminID int64) (*AccountDisplayOrder, error)
	SaveAccountDisplayOrder(ctx context.Context, adminID, version int64, ids []int64) error
}
