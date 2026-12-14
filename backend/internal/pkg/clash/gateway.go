package clash

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const Host = "sub2api-mihomo"

var ErrGateway = errors.New("clash gateway unavailable")
var ErrApply = errors.New("clash configuration was not accepted")
var ErrRestore = errors.New("clash rollback needs attention")

type User struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
type Listener struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Listen string `json:"listen"`
	Port   int    `json:"port"`
	Proxy  string `json:"proxy"`
	Users  []User `json:"users"`
}
type Config struct {
	Mode       string           `json:"mode"`
	Log        string           `json:"log-level"`
	Controller string           `json:"external-controller-unix"`
	Rules      []string         `json:"rules"`
	Proxies    []map[string]any `json:"proxies"`
	Listeners  []Listener       `json:"listeners"`
}

func StateDir() string {
	base := os.Getenv("DATA_DIR")
	if base == "" {
		base = "./data"
	}
	return filepath.Join(base, "mihomo")
}

func Load() (Config, []byte, error) {
	var c Config
	raw, err := os.ReadFile(filepath.Join(StateDir(), "config.json"))
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Controller != "/state/run/control.sock" || len(c.Listeners) != len(c.Proxies) || c.Mode != "rule" || len(c.Rules) != 1 || c.Rules[0] != "MATCH,REJECT" {
		return c, nil, ErrGateway
	}
	for i, l := range c.Listeners {
		if l.Proxy != c.Proxies[i]["name"] || len(l.Users) != 1 || l.Users[0].Password == "" || l.Type != "socks" {
			return c, nil, ErrGateway
		}
	}
	return c, raw, nil
}

func (c *Config) Add(n Node, outbound map[string]any, occupied map[int]bool) (Listener, error) {
	if len(c.Listeners) >= 1000 {
		return Listener{}, ErrLimit
	}
	port := 10001
	for occupied[port] {
		port++
	}
	if port >= 12000 {
		return Listener{}, ErrLimit
	}
	occupied[port] = true
	l := Listener{Name: fmt.Sprintf("in-%d", port), Type: "socks", Listen: "0.0.0.0", Port: port, Proxy: n.Key, Users: []User{{Username: fmt.Sprintf("route%d", port), Password: rand.Text()}}}
	c.Proxies = append(c.Proxies, outbound)
	c.Listeners = append(c.Listeners, l)
	return l, nil
}

func (c *Config) Remove(port int) {
	for i, l := range c.Listeners {
		if l.Port == port {
			c.Listeners = append(c.Listeners[:i], c.Listeners[i+1:]...)
			c.Proxies = append(c.Proxies[:i], c.Proxies[i+1:]...)
			return
		}
	}
}

func control(ctx context.Context, payload []byte) error {
	socket := filepath.Join(StateDir(), "run/control.sock")
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	method, path := http.MethodGet, "/version"
	var body io.Reader
	if payload != nil {
		method, path = http.MethodPut, "/configs?force=true"
		encoded, _ := json.Marshal(map[string]string{"payload": string(payload)})
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost"+path, body)
	if err != nil {
		return ErrGateway
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return ErrGateway
	}
	defer res.Body.Close()
	if payload != nil && res.StatusCode != http.StatusNoContent {
		return ErrApply
	}
	if payload == nil && res.StatusCode != http.StatusOK {
		return ErrGateway
	}
	return nil
}

func Ready(ctx context.Context) bool { return control(ctx, nil) == nil }

// Check a listener without sending any target or creating outbound traffic.
func (l Listener) Check(ctx context.Context) error {
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(Host, strconv.Itoa(l.Port)))
	if err != nil {
		return ErrGateway
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	var reply [2]byte
	if _, err = conn.Write([]byte{5, 1, 2}); err != nil {
		return ErrGateway
	}
	if _, err = io.ReadFull(conn, reply[:]); err != nil || reply != [2]byte{5, 2} {
		return ErrGateway
	}
	u := l.Users[0]
	auth := append([]byte{1, byte(len(u.Username))}, u.Username...)
	auth = append(auth, byte(len(u.Password)))
	auth = append(auth, u.Password...)
	if _, err = conn.Write(auth); err != nil {
		return ErrGateway
	}
	if _, err = io.ReadFull(conn, reply[:]); err != nil || reply != [2]byte{1, 0} {
		return ErrGateway
	}
	return nil
}

func save(raw []byte) error {
	dir := StateDir()
	f, e := os.CreateTemp(dir, ".config-*")
	if e != nil {
		return ErrGateway
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(raw); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil || closeErr != nil || os.Rename(f.Name(), filepath.Join(dir, "config.json")) != nil {
		return ErrGateway
	}
	return nil
}

// The caller holds the site's transaction lock. Keep the old config available
// until the controller, listeners, durable file and DB have all succeeded.
func Apply(ctx context.Context, prev []byte, c Config, verify []Listener, commit func() error) (err error) {
	raw, e := json.Marshal(c)
	if e != nil {
		return ErrApply
	}
	if e = control(ctx, raw); e != nil {
		// A parse rejection leaves the old runtime intact. An interrupted reply
		// might have arrived after the controller already applied the change.
		if errors.Is(e, ErrGateway) {
			_ = control(context.Background(), prev)
		}
		return e
	}
	saved := false
	defer func() {
		if err != nil {
			if saved && save(prev) != nil {
				err = ErrRestore
			}
			if control(context.Background(), prev) != nil {
				err = ErrRestore
			}
		}
	}()
	for _, l := range verify {
		if e = l.Check(ctx); e != nil {
			return e
		}
	}
	if e = save(raw); e != nil {
		return e
	}
	saved = true
	return commit()
}
