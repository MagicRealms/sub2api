package clash

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProfileProjectsIndividualProxies(t *testing.T) {
	src := `external-controller: '0.0.0.0:9090'
rules: [MATCH,DIRECT]
proxies:
 - {name: Tokyo, type: trojan, server: 1.1.1.1, port: '443', password: test, sni: example.test, network: ws, ws-opts: {path: /socket, headers: {Host: cdn.example.test}}, interface-name: sk0, certificate: /etc/example, skip-cert-verify: true}
 - {name: Dup, type: trojan, server: 1.1.1.1, port: 443, password: test, sni: example.test, network: ws, ws-opts: {path: /socket, headers: {Host: cdn.example.test}}}
 - {name: Local, type: socks5, server: 127.0.0.1, port: 80}
 - {name: Ignored, type: direct, server: 1.1.1.1, port: 80}
 - {name: JP, type: hy2, server: 8.8.8.8, port: 8443, password: test}`
	nodes, skipped, e := Parse([]byte(src))
	require.NoError(t, e)
	require.Len(t, nodes, 2)
	require.Equal(t, 3, skipped)
	n, e := nodes[0].Outbound(context.Background())
	require.NoError(t, e)
	require.Contains(t, n, "ws-opts")
	require.Equal(t, "hysteria2", nodes[1].Type)
	for _, key := range []string{"interface-name", "certificate", "skip-cert-verify", "external-controller", "rules"} {
		require.NotContains(t, n, key)
	}
	cfg := Config{}
	l, err := cfg.Add(nodes[0], n, map[int]bool{10001: true})
	require.NoError(t, err)
	require.Equal(t, 10002, l.Port)
	require.Equal(t, l.Proxy, n["name"])
	require.NotEmpty(t, l.Users[0].Password)
	cfg.Remove(l.Port)
	require.Empty(t, cfg.Proxies)
	require.Empty(t, cfg.Listeners)
}

func TestRejectNonPublicOrInvalidInput(t *testing.T) {
	for _, ip := range []string{"10.2.2.2", "::1", "::ffff:127.0.0.1", "fe80::1", "100.64.0.1", "169.254.169.254", "192.168.0.1", "0.0.0.0", "fd12::1", "168.63.129.16"} {
		_, err := resolve(context.Background(), ip)
		require.ErrorIs(t, err, ErrNode)
	}
	for _, s := range []string{"http://example.test/file", "https://127.0.0.1/?secret", "file:///tmp/profile", "https://a:b@host.invalid/"} {
		_, err := Fetch(context.Background(), s)
		require.ErrorIs(t, err, ErrSource)
		require.NotContains(t, err.Error(), s)
	}
	for _, s := range []string{"bad:", "proxies: []", strings.Repeat("x", MaxBytes+1), "proxies: [{name: JP, type: ss, server: 1.1.1.1, port: 0}]", "proxies: [{name: JP, type: vmess, server: 1.1.1.1, port: 1234, dialer-proxy: other}]"} {
		_, _, e := Parse([]byte(s))
		require.ErrorIs(t, e, ErrSource)
	}
}

func TestRestoreAfterCommitFailure(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DATA_DIR", root)
	require.NoError(t, os.MkdirAll(filepath.Join(StateDir(), "run"), 0700))
	listener, e := net.Listen("unix", filepath.Join(StateDir(), "run/control.sock"))
	require.NoError(t, e)
	payloads := make(chan string, 2)
	s := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg map[string]string
		_ = json.NewDecoder(r.Body).Decode(&msg)
		payloads <- msg["payload"]
		w.WriteHeader(http.StatusNoContent)
	})}
	go func() { _ = s.Serve(listener) }()
	defer s.Close()
	prev := []byte(`{"previous":true}`)
	sentinel := errors.New("aborted")
	e = Apply(context.Background(), prev, Config{Mode: "rule"}, nil, func() error { return sentinel })
	require.ErrorIs(t, e, sentinel)
	b, e := os.ReadFile(filepath.Join(StateDir(), "config.json"))
	require.NoError(t, e)
	require.Equal(t, prev, b)
	require.Contains(t, <-payloads, "rule")
	require.Equal(t, string(prev), <-payloads)
}
