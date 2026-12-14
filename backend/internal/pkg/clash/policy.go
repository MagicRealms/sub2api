package clash

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type profileDNS struct {
	Enabled bool           `yaml:"enable"`
	Policy  map[string]any `yaml:"nameserver-policy"`
}

type dnsPolicies map[string]string

// Index only explicit domain rules. General DNS settings and other transports
// stay outside the importer's scope. A more specific rule masks broader ones.
func (d profileDNS) policies() dnsPolicies {
	if !d.Enabled {
		return nil
	}
	out := make(dnsPolicies)
	for key, value := range d.Policy {
		key = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(key), "."))
		if list, ok := value.([]any); ok && len(list) == 1 {
			value = list[0]
		}
		server, _ := value.(string)
		server = strings.TrimSpace(server)
		if !strings.HasPrefix(strings.ToLower(server), "tcp://") {
			server = ""
		}
		out[key] = server
	}
	return out
}

func (p dnsPolicies) match(host string) string {
	if len(p) == 0 {
		return ""
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return ""
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if server, ok := p[host]; ok {
		return server
	}
	for strings.Contains(host, ".") {
		if server, ok := p["+."+host]; ok {
			return server
		}
		_, host, _ = strings.Cut(host, ".")
	}
	return ""
}

// Bootstrap using the system resolver, then dial only the checked IP. The
// subscription never controls DNS for profile downloads or unrelated hosts.
func policyEndpoint(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "tcp" || u.User != nil || u.Hostname() == "" ||
		u.Path != "" || strings.ContainsAny(raw, "?#%") || strings.HasSuffix(u.Host, ":") {
		return "", ErrPolicy
	}
	port := u.Port()
	if port == "" {
		port = "53"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return "", ErrPolicy
	}
	ip, err := resolve(ctx, u.Hostname())
	if err != nil {
		return "", ErrPolicy
	}
	return net.JoinHostPort(ip, port), nil
}

func (n Node) resolveServer(ctx context.Context, host string) (string, error) {
	if n.policy == "" {
		return resolve(ctx, host)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	addr, err := policyEndpoint(ctx, n.policy)
	if err != nil {
		return "", err
	}
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", addr)
		},
	}
	ip, err := resolveWith(ctx, host, resolver)
	if errors.Is(err, ErrLookup) {
		return "", ErrPolicy
	}
	return ip, err
}
