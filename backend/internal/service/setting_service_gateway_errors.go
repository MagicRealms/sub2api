package service

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
)

const (
	gatewayErrorMessagePrefix   = "gateway_error_message:"
	gatewayErrorMessageCacheTTL = 30 * time.Second
)

type cachedGatewayErrorMessages struct {
	values    map[errorprivacy.ClientReason]string
	expiresAt time.Time
}

type GatewayErrorMessageSetting struct {
	errorprivacy.ClientMessageTemplate
	Message string `json:"message"`
}

func (s *SettingService) GetGatewayErrorMessages(ctx context.Context) ([]GatewayErrorMessageSetting, error) {
	templates := errorprivacy.ClientMessageTemplates()
	values, err := s.readGatewayErrorMessages(ctx, templates)
	if err != nil {
		return nil, err
	}
	items := make([]GatewayErrorMessageSetting, 0, len(templates))
	for _, template := range templates {
		items = append(items, GatewayErrorMessageSetting{template, values[template.Reason]})
	}
	return items, nil
}

func (s *SettingService) SetGatewayErrorMessage(ctx context.Context, reason errorprivacy.ClientReason, message string) (string, error) {
	message, err := errorprivacy.NormalizeClientMessage(reason, message)
	if err != nil {
		return "", err
	}
	// Each reason has its own setting so edits on different reasons can be
	// saved concurrently across dashboards and instances.
	if err := s.settingRepo.Set(ctx, gatewayErrorMessagePrefix+string(reason), message); err != nil {
		return "", err
	}
	// Wait for any in-flight refresh before invalidating its snapshot.
	s.gatewayErrorMessageMu.Lock()
	s.gatewayErrorMessageCache.Store(nil)
	s.gatewayErrorMessageMu.Unlock()
	return message, nil
}

func (s *SettingService) GatewayErrorMessage(ctx context.Context, reason errorprivacy.ClientReason) string {
	if s == nil || s.settingRepo == nil {
		return ""
	}
	cached := s.gatewayErrorMessageCache.Load()
	if cached != nil && time.Now().Before(cached.expiresAt) {
		return cached.values[reason]
	}
	s.gatewayErrorMessageMu.Lock()
	defer s.gatewayErrorMessageMu.Unlock()
	cached = s.gatewayErrorMessageCache.Load()
	if cached != nil && time.Now().Before(cached.expiresAt) {
		return cached.values[reason]
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 300*time.Millisecond)
	defer cancel()
	values, err := s.readGatewayErrorMessages(ctx, errorprivacy.ClientMessageTemplates())
	ttl := gatewayErrorMessageCacheTTL
	if err != nil {
		ttl = 3 * time.Second
		if cached != nil {
			values = cached.values
		}
	}
	s.gatewayErrorMessageCache.Store(&cachedGatewayErrorMessages{values, time.Now().Add(ttl)})
	return values[reason]
}

func (s *SettingService) readGatewayErrorMessages(ctx context.Context, templates []errorprivacy.ClientMessageTemplate) (map[errorprivacy.ClientReason]string, error) {
	keys := make([]string, 0, len(templates))
	for _, template := range templates {
		keys = append(keys, gatewayErrorMessagePrefix+string(template.Reason))
	}
	raw, err := s.settingRepo.GetMultiple(ctx, keys)
	if err != nil {
		return nil, err
	}
	values := make(map[errorprivacy.ClientReason]string, len(raw))
	for _, template := range templates {
		stored := raw[gatewayErrorMessagePrefix+string(template.Reason)]
		if stored == "" {
			continue
		}
		if text, err := errorprivacy.NormalizeClientMessage(template.Reason, stored); err == nil && text != "" {
			values[template.Reason] = text
		}
	}
	return values, nil
}
