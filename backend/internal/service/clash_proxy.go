package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/proxy"
	"github.com/Wei-Shaw/sub2api/internal/pkg/clash"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"golang.org/x/sync/errgroup"
)

var errClashManaged = infraerrors.Conflict("CLASH_MANAGED", "Clash 节点由网关管理，请保留其连接参数")

type ClashImportResult struct {
	Created int `json:"created"`
	Reused  int `json:"reused"`
}

func lockClash(ctx context.Context, tx *dbent.Tx) error {
	_, err := tx.Client().ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('sub2api_clash_proxies', 0))")
	return err
}

func clashMatch(p *dbent.Proxy, l clash.Listener) bool {
	return p.Port == l.Port && p.Protocol == "socks5h" && p.Username != nil && *p.Username == l.Users[0].Username && p.Password != nil && *p.Password == l.Users[0].Password
}

func (s *adminServiceImpl) ImportClash(ctx context.Context, nodes []clash.Node) (ClashImportResult, error) {
	var result ClashImportResult
	if len(nodes) < 1 || len(nodes) > clash.MaxBatch {
		return result, clash.ErrLimit
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	// Resolve outside the database transaction and never call an imported proxy
	// during the import. The operator can test connectivity separately.
	outbounds := make([]map[string]any, len(nodes))
	group, lookupCtx := errgroup.WithContext(ctx)
	group.SetLimit(8)
	for i, n := range nodes {
		group.Go(func() error {
			if err := lookupCtx.Err(); err != nil {
				return err
			}
			outbound, err := n.Outbound(lookupCtx)
			outbounds[i] = outbound
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return result, err
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockClash(ctx, tx); err != nil {
		return result, err
	}
	cfg, old, err := clash.Load()
	if err != nil {
		return result, err
	}
	existing, err := tx.Proxy.Query().Where(proxy.HostEqualFold(clash.Host), proxy.DeletedAtIsNil()).All(ctx)
	if err != nil {
		return result, err
	}
	registered := make(map[int]*dbent.Proxy)
	occupied := make(map[int]bool)
	for _, p := range existing {
		registered[p.Port] = p
		occupied[p.Port] = true
	}
	byKey := make(map[string]int)
	for index, l := range cfg.Listeners {
		byKey[l.Proxy] = index
		occupied[l.Port] = true
	}
	var checks []clash.Listener
	for i, n := range nodes {
		var l clash.Listener
		index, ok := byKey[n.Key]
		if ok {
			l = cfg.Listeners[index]
			// Load checks that each listener and outbound share the same
			// index and key. Refresh only the pinned IP on explicit reimport.
			changed := cfg.Proxies[index]["server"] != outbounds[i]["server"]
			if changed {
				cfg.Proxies[index]["server"] = outbounds[i]["server"]
			}
			if p := registered[l.Port]; p != nil {
				if !clashMatch(p, l) {
					return result, errClashManaged
				}
				result.Reused++
				if changed {
					checks = append(checks, l)
				}
				continue
			}
		} else {
			l, err = cfg.Add(n, outbounds[i], occupied)
			if err != nil {
				return result, err
			}
			byKey[n.Key] = len(cfg.Listeners) - 1
		}
		name := n.Name
		for len(name) > 90 {
			_, size := utf8.DecodeLastRuneInString(name)
			name = name[:len(name)-size]
		}
		_, err = tx.Proxy.Create().SetName("Clash · " + name).SetProtocol("socks5h").
			SetHost(clash.Host).SetPort(l.Port).SetUsername(l.Users[0].Username).SetPassword(l.Users[0].Password).
			SetStatus(StatusActive).SetFallbackMode(FallbackModeNone).Save(ctx)
		if err != nil {
			return result, err
		}
		checks = append(checks, l)
		result.Created++
	}
	if len(checks) == 0 {
		return result, tx.Commit()
	}
	return result, clash.Apply(ctx, old, cfg, checks, tx.Commit)
}

// Drop a managed listener along with its unbound proxy. Ordinary proxy deletion
// continues through the existing repository.
func (s *adminServiceImpl) deleteUnusedProxy(ctx context.Context, id int64) error {
	if s.entClient == nil {
		return s.proxyRepo.Delete(ctx, id)
	}
	p, err := s.proxyRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !strings.EqualFold(p.Host, clash.Host) {
		return s.proxyRepo.Delete(ctx, id)
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = lockClash(ctx, tx); err != nil {
		return err
	}
	row, err := tx.Proxy.Query().Where(proxy.IDEQ(id), proxy.DeletedAtIsNil()).ForUpdate().Only(ctx)
	if err != nil {
		return err
	}
	if !strings.EqualFold(row.Host, clash.Host) {
		return errClashManaged
	}
	bound, err := row.QueryAccounts().Exist(ctx)
	if err != nil {
		return err
	}
	if bound {
		return ErrProxyInUse
	}
	cfg, old, err := clash.Load()
	if err != nil {
		return infraerrors.ServiceUnavailable("CLASH_OFFLINE", "Clash 网关不可用")
	}
	originalSize := len(cfg.Listeners)
	for _, l := range cfg.Listeners {
		if clashMatch(row, l) {
			others, e := tx.Proxy.Query().Where(proxy.IDNEQ(id), proxy.HostEqualFold(clash.Host), proxy.PortEQ(l.Port), proxy.DeletedAtIsNil()).Count(ctx)
			if e != nil {
				return e
			}
			if others == 0 {
				cfg.Remove(l.Port)
			}
			break
		}
	}
	if err = tx.Proxy.DeleteOneID(id).Exec(ctx); err != nil {
		return err
	}
	if len(cfg.Listeners) == originalSize {
		return tx.Commit()
	}
	if err = clash.Apply(ctx, old, cfg, nil, tx.Commit); err != nil {
		if errors.Is(err, clash.ErrRestore) {
			return infraerrors.ServiceUnavailable("CLASH_RESTORE", "请检查 Clash 网关配置")
		}
		return infraerrors.ServiceUnavailable("CLASH_OFFLINE", "Clash 网关更新失败")
	}
	return nil
}
