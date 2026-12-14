package clash

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"
)

func TestProfileDNSSelection(t *testing.T) {
	const nodes = `proxies:
 - {name: First, type: ss, server: n1.jp.example.org, port: 443}
 - {name: Jp, type: ss, server: n2.jp.example.org, port: 443}
 - {name: Base, type: ss, server: example.org, port: 443}
 - {name: Other, type: ss, server: notexample.org, port: 443}
 - {name: Numeric, type: ss, server: 1.1.1.1, port: 443}
 - {name: NoTCP, type: ss, server: dns.example.org, port: 443}
`
	const policy = `  nameserver-policy:
    +.Example.Org: tcp://resolver.example.org:8080
    +.jp.example.org: [tcp://1.1.1.1]
    N1.jp.EXAMPLE.org.: tcp://8.8.8.8
    dns.example.org: https://resolver.example.org/dns-query
    1.1.1.1: tcp://8.8.8.8
`
	on, _, err := Parse([]byte("dns:\n  enable: true\n" + policy + nodes))
	require.NoError(t, err)
	off, _, err := Parse([]byte("dns:\n  enable: false\n" + policy + nodes))
	require.NoError(t, err)
	require.Len(t, on, 6)
	require.Len(t, off, len(on))
	for i, want := range []string{"tcp://8.8.8.8", "tcp://1.1.1.1", "tcp://resolver.example.org:8080", "", "", ""} {
		require.Equal(t, want, on[i].policy)
		require.Empty(t, off[i].policy)
		require.Equal(t, off[i].Key, on[i].Key)
		require.Equal(t, off[i].Options, on[i].Options)
	}
	raw, err := json.Marshal(on)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "tcp://")
}

func TestPolicyEndpoints(t *testing.T) {
	for input, want := range map[string]string{
		"tcp://1.1.1.1":                "1.1.1.1:53",
		"tcp://8.8.8.8:8080":           "8.8.8.8:8080",
		"tcp://[2606:4700:4700::1111]": "[2606:4700:4700::1111]:53",
	} {
		addr, err := policyEndpoint(context.Background(), input)
		require.NoError(t, err)
		require.Equal(t, want, addr)
	}
	for _, input := range []string{"tcp://127.0.0.1", "tcp://[::ffff:10.0.0.1]:53", "tcp://169.254.169.254",
		"tcp://[fc00::1]", "tcp://192.168.0.1:8080", "tcp://host", "tcp://1.1.1.1:0", "tcp://8.8.8.8:65536",
		"tcp://1.1.1.1:", "tcp://user@1.1.1.1", "tcp://8.8.8.8/path", "tcp://1.1.1.1?secret", "tcp://1.1.1.1#tag"} {
		n := Node{Options: map[string]any{"server": "node.example.org"}, policy: input}
		_, err := n.Outbound(context.Background())
		require.ErrorIs(t, err, ErrPolicy)
		require.NotContains(t, err.Error(), input)
	}
}

func TestPolicyDNSDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	client, err := dialPolicyDNS(ctx, listener.Addr().String())
	require.NoError(t, err)
	defer client.Close()
	server, err := listener.Accept()
	require.NoError(t, err)
	defer server.Close()

	// Simulate the resolver applying a system deadline that already expired.
	require.NoError(t, client.SetDeadline(time.Now().Add(-time.Second)))
	end, _ := ctx.Deadline()
	require.Equal(t, end, client.(*policyDNSConn).deadline)
	_, err = server.Write([]byte{1})
	require.NoError(t, err)
	var b [1]byte
	_, err = io.ReadFull(client, b[:])
	require.NoError(t, err)
	require.Equal(t, byte(1), b[0])

	cancel()
	_, err = client.Read(b[:])
	require.ErrorIs(t, err, net.ErrClosed)
	_, err = dialPolicyDNS(ctx, listener.Addr().String())
	require.ErrorIs(t, err, context.Canceled)
}

// Reply over a local stream so the resolver tests don't rely on public DNS.
func testDNS(answers ...[4]byte) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			_ = server.SetDeadline(time.Now().Add(2 * time.Second))
			var size uint16
			if binary.Read(server, binary.BigEndian, &size) != nil {
				return
			}
			raw := make([]byte, size)
			if _, err := io.ReadFull(server, raw); err != nil {
				return
			}
			var q dnsmessage.Message
			if q.Unpack(raw) != nil || len(q.Questions) != 1 {
				return
			}
			q.Response = true
			q.RecursionAvailable = true
			q.Additionals = nil
			if q.Questions[0].Type == dnsmessage.TypeA {
				for _, a := range answers {
					q.Answers = append(q.Answers, dnsmessage.Resource{
						Header: dnsmessage.ResourceHeader{Name: q.Questions[0].Name, Class: dnsmessage.ClassINET, Type: dnsmessage.TypeA, TTL: 10},
						Body:   &dnsmessage.AResource{A: a},
					})
				}
			}
			b, err := q.Pack()
			if err != nil {
				return
			}
			_, _ = server.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...))
		}()
		return client, nil
	}}
}

func TestResolvePolicyAnswers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	const name = "node.example.org"
	a := [4]byte{1, 1, 1, 1}
	ip, err := resolveWith(ctx, name, testDNS(a))
	require.NoError(t, err)
	require.Equal(t, "1.1.1.1", ip)
	_, err = resolveWith(ctx, name, testDNS())
	require.ErrorIs(t, err, ErrLookup)
	_, err = resolveWith(ctx, name, testDNS(a, [4]byte{127, 0, 0, 1}))
	require.ErrorIs(t, err, ErrNode)
}
