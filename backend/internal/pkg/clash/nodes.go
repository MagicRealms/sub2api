// Package clash imports individual outbound nodes. Matching DNS policies
// are used only to resolve selected endpoints during import.
package clash

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"
)

const MaxBytes = 2 << 20
const MaxBatch = 100

var (
	ErrSource = errors.New("invalid clash subscription")
	ErrNode   = errors.New("invalid clash node")
	ErrLookup = errors.New("node DNS lookup failed")
	ErrPolicy = errors.New("node DNS policy failed")
	ErrLimit  = errors.New("too many nodes")
)

type Node struct {
	Name    string
	Type    string
	Key     string
	Options map[string]any
	policy  string
}

var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("168.63.129.16/32"),
}

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || (ip.Is6() && ip.As16()[0]&0xe0 != 0x20) {
		return false
	}
	for _, prefix := range special {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func resolve(ctx context.Context, host string) (string, error) {
	return resolveWith(ctx, host, net.DefaultResolver)
}

func resolveWith(ctx context.Context, host string, resolver *net.Resolver) (string, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !public(ip) {
			return "", ErrNode
		}
		return ip.Unmap().String(), nil
	}
	if !strings.Contains(host, ".") || len(host) > 253 || strings.ContainsAny(host, ":/\\%@ \t\r\n") {
		return "", ErrNode
	}
	ips, err := resolver.LookupNetIP(ctx, "ip", strings.TrimSuffix(host, ".")+".")
	if err != nil || len(ips) == 0 {
		return "", ErrLookup
	}
	chosen := ips[0].Unmap()
	for _, ip := range ips {
		if !public(ip) {
			return "", ErrNode
		}
		if chosen.Is6() && ip.Unmap().Is4() {
			chosen = ip.Unmap()
		}
	}
	return chosen.String(), nil
}

// Resolve and dial the same address. The HTTP client retains the original TLS
// host. Never propagate request errors, response bodies or subscription URLs.
func Fetch(ctx context.Context, raw string) ([]byte, error) {
	if len(raw) > 8192 {
		return nil, ErrSource
	}
	validate := func(u *url.URL) bool {
		return u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil || !validate(req.URL) {
		return nil, ErrSource
	}
	req.Header.Set("User-Agent", "clash.meta/1.19.35")
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || !validate(r.URL) {
			return ErrSource
		}
		return nil
	}, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(addr)
		if e != nil {
			return nil, ErrSource
		}
		ip, e := resolve(ctx, host)
		if e != nil {
			return nil, ErrSource
		}
		return (&net.Dialer{Timeout: 6 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip, port))
	}}}
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrSource
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ErrSource
	}
	buf, err := io.ReadAll(io.LimitReader(res.Body, MaxBytes+1))
	if err != nil || len(buf) > MaxBytes {
		return nil, ErrSource
	}
	return buf, nil
}

// Limit the shape of transport options. No file paths, environment overrides,
// dialer chains or plugin executables are copied from a profile.
var scalarFields = strings.Fields(
	"cipher password username uuid alterId udp udp-over-tcp udp-over-tcp-version tls servername sni alpn client-fingerprint fingerprint flow network packet-encoding xudp " +
		"obfs obfs-param protocol protocol-param plugin ports hop-interval auth-str auth up down recv-window recv-window-conn disable-mtu-discovery " +
		"obfs-password congestion-controller disable-sni reduce-rtt udp-relay-mode request-timeout token fast-open heartbeat-interval tcp-fast-open tfo ip-version")
var transports = map[string][]string{
	"ws-opts":      {"path", "max-early-data", "early-data-header-name", "v2ray-http-upgrade", "v2ray-http-upgrade-fast-open", "headers"},
	"grpc-opts":    {"grpc-service-name", "grpc-user-agent"},
	"reality-opts": {"public-key", "short-id", "support-x25519mlkem768"},
	"h2-opts":      {"host", "path"},
	"http-opts":    {"method", "path", "headers"},
	"plugin-opts":  {"mode", "host", "tls", "path", "mux", "headers", "v2ray-http-upgrade", "v2ray-http-upgrade-fast-open", "password", "version-hint", "browser", "obfs", "obfs-host"},
	"smux":         {"enabled", "protocol", "max-connections", "min-streams", "max-streams", "padding"},
}

func simple(v any) bool {
	switch a := v.(type) {
	case string:
		return len(a) < 16384 && !strings.ContainsAny(a, "\r\n\x00")
	case int, bool, float64:
		return true
	case []any:
		if len(a) > 64 {
			return false
		}
		for _, item := range a {
			if str, ok := item.(string); !ok || !simple(str) {
				return false
			}
		}
		return true
	}
	return false
}

func parseNode(m map[string]any) (Node, error) {
	name, _ := m["name"].(string)
	name = strings.TrimSpace(name)
	typ, _ := m["type"].(string)
	typ = strings.ToLower(typ)
	if typ == "hy2" {
		typ = "hysteria2"
	}
	switch typ {
	case "ss", "ssr", "vmess", "vless", "trojan", "hysteria", "hysteria2", "tuic", "anytls", "http", "socks5":
	default:
		return Node{}, ErrNode
	}
	host, _ := m["server"].(string)
	host = strings.TrimSpace(host)
	port, e := strconv.Atoi(fmt.Sprint(m["port"]))
	if e != nil || port < 1 || port > 65535 || name == "" || strings.IndexFunc(name, unicode.IsControl) >= 0 || len(name) > 256 || host == "" || len(host) > 253 || m["dialer-proxy"] != nil {
		return Node{}, ErrNode
	}
	if ip, err := netip.ParseAddr(host); err == nil && !public(ip) {
		return Node{}, ErrNode
	}
	if plugin := m["plugin"]; plugin != nil && plugin != "obfs" && plugin != "v2ray-plugin" && plugin != "shadow-tls" {
		return Node{}, ErrNode
	}
	out := map[string]any{"type": typ, "server": host, "port": port}
	for _, k := range scalarFields {
		if v := m[k]; v != nil {
			if !simple(v) {
				return Node{}, ErrNode
			}
			out[k] = v
		}
	}
	for k, keys := range transports {
		if raw, ok := m[k].(map[string]any); ok {
			clean := map[string]any{}
			for _, key := range keys {
				val := raw[key]
				if val == nil {
					continue
				}
				if key == "headers" {
					headers, ok := val.(map[string]any)
					if !ok {
						return Node{}, ErrNode
					}
					for key, v := range headers {
						if !simple(key) || !simple(v) {
							return Node{}, ErrNode
						}
					}
				} else if !simple(val) {
					return Node{}, ErrNode
				}
				clean[key] = val
			}
			out[k] = clean
		}
	}
	raw, err := json.Marshal(out)
	if err != nil || len(raw) > 32768 {
		return Node{}, ErrNode
	}
	sum := sha256.Sum256(raw)
	return Node{Name: name, Type: typ, Key: "out-" + hex.EncodeToString(sum[:16]), Options: out}, nil
}

func Parse(raw []byte) ([]Node, int, error) {
	if len(raw) == 0 || len(raw) > MaxBytes {
		return nil, 0, ErrSource
	}
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
		DNS     profileDNS       `yaml:"dns"`
	}
	if yaml.Unmarshal(raw, &doc) != nil || len(doc.Proxies) == 0 || len(doc.Proxies) > 3000 {
		return nil, 0, ErrSource
	}
	policies := doc.DNS.policies()
	seen := make(map[string]bool)
	var out []Node
	for _, m := range doc.Proxies {
		n, e := parseNode(m)
		if e != nil || seen[n.Key] {
			continue
		}
		seen[n.Key] = true
		n.policy = policies.match(n.Options["server"].(string))
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, 0, ErrSource
	}
	return out, len(doc.Proxies) - len(out), nil
}

// Pin the checked endpoint. Preserve TLS identity for protocols that infer SNI.
func (n Node) Outbound(ctx context.Context) (map[string]any, error) {
	host := n.Options["server"].(string)
	ip, err := n.resolveServer(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(n.Options)+2)
	for k, v := range n.Options {
		out[k] = v
	}
	out["name"] = n.Key
	out["server"] = ip
	if host != ip && out["servername"] == nil && out["sni"] == nil {
		switch n.Type {
		case "vless", "vmess":
			out["servername"] = host
		case "http", "socks5", "trojan", "hysteria", "hysteria2", "tuic", "anytls":
			out["sni"] = host
		}
	}
	return out, nil
}
