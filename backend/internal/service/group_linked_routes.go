package service

import (
	"context"
	"slices"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type KeyLinkPreference struct {
	Image bool `json:"disable_image"`
	Luna  bool `json:"disable_luna"`
}

type GroupLink struct {
	GroupID   int64             `json:"group_id"`
	ImageID   int64             `json:"image_group_id"`
	LunaID    int64             `json:"luna_group_id"`
	Catalog   []string          `json:"catalog_models"`
	LunaReady bool              `json:"luna_ready"`
	Disabled  KeyLinkPreference `json:"-"`
}

type LinkedGroupSettings struct {
	Links       []GroupLink                 `json:"links"`
	Preferences map[int64]KeyLinkPreference `json:"preferences"`
}

type groupLinkRepository interface {
	GroupLinks(context.Context, []int64, int64) ([]GroupLink, error)
	SetGroupLink(context.Context, GroupLink) error
	KeyLinkPreferences(context.Context, int64) (map[int64]KeyLinkPreference, error)
	SetKeyLinkPreference(context.Context, int64, int64, KeyLinkPreference) error
}

var ErrInvalidGroupLink = infraerrors.BadRequest("INVALID_GROUP_LINK", "Choose distinct public OpenAI balance groups. Chained links and conflicting target roles are not supported.")

func groupLinks(ctx context.Context, repo GroupRepository, ids []int64, key int64) ([]GroupLink, error) {
	if r, ok := repo.(groupLinkRepository); ok {
		return r.GroupLinks(ctx, ids, key)
	}
	return nil, nil
}

func (s *APIKeyService) AdminGroupLinks(ctx context.Context) ([]GroupLink, error) {
	return groupLinks(ctx, s.groupRepo, nil, 0)
}

func (s *APIKeyService) SaveGroupLink(ctx context.Context, l GroupLink) error {
	repo, ok := s.groupRepo.(groupLinkRepository)
	if !ok || l.GroupID <= 0 || l.ImageID < 0 || l.LunaID < 0 || l.ImageID == l.GroupID || l.LunaID == l.GroupID || l.ImageID > 0 && l.ImageID == l.LunaID || len(l.Catalog) > 128 {
		return ErrInvalidGroupLink
	}
	for _, model := range l.Catalog {
		if len(model) > 200 {
			return ErrInvalidGroupLink
		}
	}
	normalized, err := normalizeGroupModelAllowlist(GroupModelAllowlist{Models: l.Catalog})
	if err != nil {
		return err
	}
	l.Catalog = normalized.Models
	return repo.SetGroupLink(ctx, l)
}

func eligibleLinkedGroup(g *Group) bool {
	return g != nil && g.IsActive() && g.Platform == PlatformOpenAI && !g.IsExclusive && !g.IsSubscriptionType()
}

func (s *APIKeyService) UserGroupLinks(ctx context.Context, user int64) (*LinkedGroupSettings, error) {
	result := &LinkedGroupSettings{Links: []GroupLink{}, Preferences: map[int64]KeyLinkPreference{}}
	repo, ok := s.groupRepo.(groupLinkRepository)
	if !ok {
		return result, nil
	}
	links, err := repo.GroupLinks(ctx, nil, 0)
	if err != nil || len(links) == 0 {
		return result, err
	}
	groups, err := s.GetAvailableGroups(ctx, user)
	if err != nil {
		return nil, err
	}
	allowed := map[int64]*Group{}
	for i := range groups {
		if eligibleLinkedGroup(&groups[i]) {
			allowed[groups[i].ID] = &groups[i]
		}
	}
	for _, l := range links {
		if allowed[l.GroupID] == nil {
			continue
		}
		if g := allowed[l.ImageID]; g == nil || !g.AllowImageGeneration {
			l.ImageID = 0
		}
		if allowed[l.LunaID] == nil {
			l.LunaID = 0
			l.LunaReady = false
		}
		if l.ImageID != 0 || l.LunaID != 0 {
			result.Links = append(result.Links, l)
		}
	}
	result.Preferences, err = repo.KeyLinkPreferences(ctx, user)
	return result, err
}

func (s *APIKeyService) SaveKeyLinkPreference(ctx context.Context, user, key int64, p KeyLinkPreference) error {
	repo, ok := s.groupRepo.(groupLinkRepository)
	if !ok {
		return ErrInvalidGroupLink
	}
	return repo.SetKeyLinkPreference(ctx, user, key, p)
}

func isLunaRouteModel(model string) bool {
	for _, m := range groupModelAllowlistCandidates(model) {
		if strings.HasPrefix(m, "gpt-") && (strings.HasSuffix(m, "-luna") || strings.Contains(m, "-luna-")) {
			return true
		}
	}
	return false
}

func (s *LinkedGroupSettings) includes(key *APIKey, id int64, model string) bool {
	ids := key.OrderedGroupIDs()
	pref := s.Preferences[key.ID]
	for _, l := range s.Links {
		if !slices.Contains(ids, l.GroupID) {
			continue
		}
		if l.LunaReady && isLunaRouteModel(model) {
			if l.GroupID == id {
				return false
			}
			if l.LunaID == id && !pref.Luna {
				return true
			}
		}
	}
	return slices.Contains(ids, id)
}

// Link rules are loaded once per request, not persisted in credential caches.
// Keep explicit order and restrict derived groups to the matching operation.
type GroupRoutePlan struct {
	Groups        []*Group
	Links         []GroupLink
	explicit      []int64
	keyID, userID int64
}

func (s *APIKeyService) KeyGroupLinks(ctx context.Context, key *APIKey) ([]GroupLink, error) {
	ids := key.OrderedGroupIDs()
	if len(ids) == 0 || len(ids) == 1 && key.Group != nil && key.Group.Platform != PlatformOpenAI {
		return nil, nil
	}
	return groupLinks(ctx, s.groupRepo, ids, key.ID)
}

func (s *APIKeyService) GroupRoutePlan(ctx context.Context, key *APIKey, links []GroupLink) (*GroupRoutePlan, error) {
	if key == nil || key.User == nil || len(key.OrderedGroupIDs()) > MaxAPIKeyGroupRoutes {
		return nil, ErrGroupNotAllowed
	}
	ids := key.OrderedGroupIDs()
	p := &GroupRoutePlan{Links: links, explicit: ids, keyID: key.ID, userID: key.UserID}
	add := func(id int64) {
		if id > 0 && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, id := range p.explicit {
		for _, l := range links {
			if l.GroupID != id {
				continue
			}
			if !l.Disabled.Image {
				add(l.ImageID)
			}
			if !l.Disabled.Luna && l.LunaReady {
				add(l.LunaID)
			}
		}
	}
	groups, err := s.authorizedRouteGroups(ctx, key, ids)
	if err != nil {
		return nil, err
	}
	if len(links) == 0 {
		p.Groups = groups
		return p, nil
	}
	eligible := map[int64]bool{}
	for _, g := range groups {
		eligible[g.ID] = eligibleLinkedGroup(g)
	}
	for _, g := range groups {
		if slices.Contains(p.explicit, g.ID) {
			p.Groups = append(p.Groups, g)
			continue
		}
		if !eligible[g.ID] {
			continue
		}
		for _, l := range links {
			if !slices.Contains(p.explicit, l.GroupID) || !eligible[l.GroupID] {
				continue
			}
			if l.ImageID == g.ID && !l.Disabled.Image && g.AllowImageGeneration || l.LunaID == g.ID && l.LunaReady && !l.Disabled.Luna {
				p.Groups = append(p.Groups, g)
				break
			}
		}
	}
	return p, nil
}

func (s *APIKeyService) OrderedRouteGroups(ctx context.Context, key *APIKey) ([]*Group, error) {
	links, err := s.KeyGroupLinks(ctx, key)
	if err != nil {
		return nil, err
	}
	p, err := s.GroupRoutePlan(ctx, key, links)
	if err != nil {
		return nil, err
	}
	return p.Groups, nil
}

func (p *GroupRoutePlan) For(model string, image, discovery bool) []*Group {
	if discovery || len(p.Links) == 0 {
		return p.Groups
	}
	luna := !image && isLunaRouteModel(model)
	out := make([]*Group, 0, len(p.Groups))
	for _, g := range p.Groups {
		skip := false
		for _, l := range p.Links {
			switch g.ID {
			case l.GroupID:
				// Keep legacy Luna service while the dedicated pool is being provisioned.
				skip = image && l.ImageID != 0 || luna && l.LunaID != 0 && l.LunaReady
			case l.ImageID:
				skip = !image
			case l.LunaID:
				skip = !luna
			}
			if skip {
				break
			}
		}
		if !skip {
			out = append(out, g)
		}
	}
	return out
}

type linkedRouteContextKey struct{}

func (p *GroupRoutePlan) Context(ctx context.Context) context.Context {
	if len(p.Links) == 0 {
		return ctx
	}
	return context.WithValue(ctx, linkedRouteContextKey{}, p)
}

func groupRouteSelected(ctx context.Context, key *APIKey, id int64) bool {
	if slices.Contains(key.OrderedGroupIDs(), id) {
		return true
	}
	plan, _ := ctx.Value(linkedRouteContextKey{}).(*GroupRoutePlan)
	return plan != nil && plan.keyID == key.ID && plan.userID == key.UserID && slices.Equal(plan.explicit, key.OrderedGroupIDs()) && slices.ContainsFunc(plan.Groups, func(g *Group) bool { return g.ID == id })
}

func LinkedCatalogVisible(ctx context.Context, id int64, model string) bool {
	p, _ := ctx.Value(linkedRouteContextKey{}).(*GroupRoutePlan)
	return p == nil || linkedModelVisible(p.Links, id, model)
}

// Discovery only. An older explicitly requested model is still governed by
// the group's real allowlist and its configured account capabilities.
func linkedModelVisible(links []GroupLink, id int64, model string) bool {
	for _, l := range links {
		switch id {
		case l.ImageID:
			return isOpenAIImageGenerationModel(model)
		case l.LunaID:
			return l.LunaReady && isLunaRouteModel(model)
		case l.GroupID:
			if l.LunaID != 0 && isLunaRouteModel(model) {
				return !l.LunaReady
			}
			if l.ImageID != 0 && isOpenAIImageGenerationModel(model) {
				return false
			}
			return len(l.Catalog) == 0 || (GroupModelAllowlist{Enabled: true, Models: l.Catalog}).Allows(model)
		}
	}
	return true
}

// A websocket is pinned to the account picked for its first frame. Later
// turns must reconnect if the effective pool or the key's grants change.
func (s *APIKeyService) ResolveLinkedWebSocket(ctx context.Context, key *APIKey, model string, payload []byte) (*APIKey, error) {
	if s == nil || key == nil || key.Group == nil || !eligibleLinkedGroup(key.Group) {
		return key, nil
	}
	links, err := s.KeyGroupLinks(ctx, key)
	if err != nil || len(links) == 0 {
		return key, err
	}
	plan, err := s.GroupRoutePlan(ctx, key, links)
	if err != nil {
		return nil, err
	}
	image := IsExplicitImageGenerationIntent("/v1/responses", model, payload)
	for _, g := range plan.For(model, image, false) {
		if g.ID == key.Group.ID {
			return key, nil
		}
		if !eligibleLinkedGroup(g) || image && !g.AllowImageGeneration || !g.ModelAllowlist.Allows(model) {
			continue
		}
		// Only attached pools may replace the connection's primary group.
		if !slices.ContainsFunc(links, func(l GroupLink) bool {
			return l.GroupID == key.Group.ID && (image && l.ImageID == g.ID || !image && isLunaRouteModel(model) && l.LunaID == g.ID)
		}) {
			continue
		}
		ctx = WithAPIKeyGroupRoute(plan.Context(ctx), key.ID, g, g, model)
		return s.ResolveAPIKeyGroupRoute(ctx, key)
	}
	return nil, ErrGroupNotAllowed
}
