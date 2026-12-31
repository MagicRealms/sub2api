package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const MaxPayoutCodeBytes = 2 << 20

var (
	ErrPayoutUnavailable = infraerrors.ServiceUnavailable("PAYOUT_UNAVAILABLE", "payout processing unavailable")
	ErrPayoutCode        = infraerrors.BadRequest("PAYOUT_CODE_INVALID", "invalid payment code image")
	ErrPayoutInvalid     = infraerrors.BadRequest("PAYOUT_INVALID", "invalid payout details")
	ErrPayoutNotFound    = infraerrors.NotFound("PAYOUT_NOT_FOUND", "payment code or payout unavailable")
	ErrPayoutOpen        = infraerrors.Conflict("PAYOUT_OPEN", "an application is already in progress")
	ErrPayoutState       = infraerrors.Conflict("PAYOUT_STATE", "request already processed or assigned to another reviewer")
	ErrPayoutReference   = infraerrors.Conflict("PAYOUT_REFERENCE", "payment reference already used")
	payoutAmountPattern  = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,8})?$`)
)

// Monetary inputs stay decimal strings through the SQL transaction.
type AffiliatePayout struct {
	ID               int64      `json:"id"`
	UserID           int64      `json:"user_id"`
	Email            string     `json:"email,omitempty"`
	Amount           string     `json:"amount"`
	Method           string     `json:"method"`
	Status           string     `json:"status"`
	ReviewerID       *int64     `json:"reviewer_id,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	ReviewedAt       *time.Time `json:"reviewed_at,omitempty"`
	ClosedAt         *time.Time `json:"closed_at,omitempty"`
	RejectionReason  string     `json:"rejection_reason,omitempty"`
	PaymentReference string     `json:"payment_reference,omitempty"`
}
type AffiliatePayoutRequest struct {
	UserID                                                  int64
	Amount, Method, EncryptedCode, OperationID, RequestHash string
}
type AffiliateAdjustment struct {
	UserID, OperatorID         int64
	Delta, Reason, OperationID string
}
type AffiliatePayoutCounts struct {
	Pending    int64 `json:"pending"`
	AwaitingMe int64 `json:"awaiting_me"`
}

type AffiliatePayoutRepository interface {
	PayoutCounts(ctx context.Context, actor int64) (AffiliatePayoutCounts, error)
	SubmitPayout(ctx context.Context, req AffiliatePayoutRequest) (int64, error)
	ListPayouts(ctx context.Context, userID int64, status string, limit, offset int) ([]AffiliatePayout, int64, error)
	PayoutCode(ctx context.Context, id, actor int64) (int64, string, string, error)
	ReviewPayout(ctx context.Context, id, actor int64, decision, note string) error
	AdjustAffiliateQuota(ctx context.Context, req AffiliateAdjustment) (int64, error)
}

func ProvideAffiliateService(repo AffiliateRepository, settings *SettingService, auth APIKeyAuthCacheInvalidator, billing *BillingCacheService, cipher SecretEncryptor, cfg *config.Config) *AffiliateService {
	s := NewAffiliateService(repo, settings, auth, billing)
	// Ephemeral keys would make open applications unreadable after a restart.
	if cfg.Totp.EncryptionKeyConfigured {
		s.payoutCipher = cipher
	}
	return s
}

func payoutOperation(scope string, actor int64, key string) (string, error) {
	k, err := NormalizeIdempotencyKey(key)
	if err != nil {
		return "", err
	}
	if k == "" {
		return "", ErrIdempotencyKeyRequired
	}
	return payoutHash(scope + "\x00" + strconv.FormatInt(actor, 10) + "\x00" + k), nil
}
func payoutHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func validPayoutAmount(s string) bool {
	return payoutAmountPattern.MatchString(s) && strings.Trim(s, "0.") != ""
}

// Decode before storage and re-encode pixels only. Reject oversized rasters before allocating them.
func sanitizePayoutCode(reader io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(reader, MaxPayoutCodeBytes+1))
	if err != nil || len(b) > MaxPayoutCodeBytes {
		return nil, ErrPayoutCode
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || (kind != "png" && kind != "jpeg") || cfg.Width < 64 || cfg.Height < 64 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 6_000_000 {
		return nil, ErrPayoutCode
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, ErrPayoutCode
	}
	var out bytes.Buffer
	if kind == "png" {
		err = png.Encode(&out, img)
	} else {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 92})
	}
	if err != nil || out.Len() > MaxPayoutCodeBytes {
		return nil, ErrPayoutCode
	}
	return out.Bytes(), nil
}

func payoutCodePrefix(userID int64, operation string) string {
	return fmt.Sprintf("affiliate-payout:%d:%s:", userID, operation)
}

func (s *AffiliateService) SubmitPayout(ctx context.Context, userID int64, amount, method, key string, reader io.Reader) (int64, error) {
	if userID <= 0 || !validPayoutAmount(amount) || (method != "alipay" && method != "wechat") || reader == nil {
		return 0, ErrPayoutInvalid
	}
	if s.payoutCipher == nil || !s.IsEnabled(ctx) {
		return 0, ErrPayoutUnavailable
	}
	operation, err := payoutOperation("affiliate.payout", userID, key)
	if err != nil {
		return 0, err
	}
	code, err := sanitizePayoutCode(reader)
	if err != nil {
		return 0, err
	}
	secret, err := s.payoutCipher.Encrypt(payoutCodePrefix(userID, operation) + string(code))
	if err != nil {
		return 0, ErrPayoutUnavailable
	}
	return s.repo.SubmitPayout(ctx, AffiliatePayoutRequest{UserID: userID, Amount: amount, Method: method, EncryptedCode: secret, OperationID: operation, RequestHash: payoutHash(method + "\x00" + string(code))})
}
func (s *AffiliateService) UserPayouts(ctx context.Context, userID int64, page, size int) ([]AffiliatePayout, int64, error) {
	if userID <= 0 {
		return nil, 0, ErrPayoutInvalid
	}
	return s.listPayouts(ctx, userID, "", page, size)
}
func (s *AffiliateService) AdminPayoutCounts(ctx context.Context, actor int64) (AffiliatePayoutCounts, error) {
	if actor <= 0 {
		return AffiliatePayoutCounts{}, ErrPayoutInvalid
	}
	return s.repo.PayoutCounts(ctx, actor)
}

func (s *AffiliateService) AdminPayouts(ctx context.Context, status string, page, size int) ([]AffiliatePayout, int64, error) {
	switch status {
	case "", "pending", "approved", "paid", "rejected":
	default:
		return nil, 0, ErrPayoutInvalid
	}
	return s.listPayouts(ctx, 0, status, page, size)
}
func (s *AffiliateService) listPayouts(ctx context.Context, userID int64, status string, page, size int) ([]AffiliatePayout, int64, error) {
	if page < 1 || page > 1_000_000 || size < 1 || size > 100 {
		return nil, 0, ErrPayoutInvalid
	}
	return s.repo.ListPayouts(ctx, userID, status, size, (page-1)*size)
}

func (s *AffiliateService) AdminPayoutCode(ctx context.Context, id, actor int64) ([]byte, error) {
	if id <= 0 || actor <= 0 {
		return nil, ErrPayoutInvalid
	}
	if s.payoutCipher == nil {
		return nil, ErrPayoutUnavailable
	}
	uid, operation, cipher, err := s.repo.PayoutCode(ctx, id, actor)
	if err != nil {
		return nil, err
	}
	prefix := payoutCodePrefix(uid, operation)
	raw, err := s.payoutCipher.Decrypt(cipher)
	if err != nil || !strings.HasPrefix(raw, prefix) {
		return nil, ErrPayoutUnavailable
	}
	return []byte(raw[len(prefix):]), nil
}

func (s *AffiliateService) AdminReviewPayout(ctx context.Context, id, actor int64, decision, note string) error {
	note = strings.TrimSpace(note)
	if id <= 0 || actor <= 0 {
		return ErrPayoutInvalid
	}
	switch decision {
	case "approve":
		if note != "" {
			return ErrPayoutInvalid
		}
	case "reject":
		if note == "" || utf8.RuneCountInString(note) > 300 {
			return ErrPayoutInvalid
		}
	case "paid":
		if note == "" || utf8.RuneCountInString(note) > 100 {
			return ErrPayoutInvalid
		}
	default:
		return ErrPayoutInvalid
	}
	return s.repo.ReviewPayout(ctx, id, actor, decision, note)
}
func (s *AffiliateService) AdminAdjustQuota(ctx context.Context, userID, actor int64, delta, reason, key string) (int64, error) {
	reason = strings.TrimSpace(reason)
	if userID <= 0 || actor <= 0 || reason == "" || utf8.RuneCountInString(reason) > 300 || !validPayoutAmount(strings.TrimPrefix(delta, "-")) {
		return 0, ErrPayoutInvalid
	}
	op, err := payoutOperation("affiliate.adjust", actor, key)
	if err != nil {
		return 0, err
	}
	return s.repo.AdjustAffiliateQuota(ctx, AffiliateAdjustment{UserID: userID, OperatorID: actor, Delta: delta, Reason: reason, OperationID: op})
}
