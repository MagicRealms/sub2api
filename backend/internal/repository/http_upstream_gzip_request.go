package repository

import (
	"log/slog"
	"mime"
	"net/http"
	"strings"
)

const (
	upstreamGzipMinBodyBytes = 16 << 10
	upstreamGzipMaxBodyBytes = openAIRequestCompressionMaxBytes
	upstreamGzipConcurrency  = 4
)

// upstreamGzipSlots bounds temporary copies and encoder work. If all slots are
// busy the request is forwarded uncompressed instead of adding latency.
var upstreamGzipSlots = make(chan struct{}, upstreamGzipConcurrency)

// upstreamRequestGzipTransport compresses eligible JSON request bodies right
// before they are written to the wire. Compressing at the transport boundary
// keeps redirects and provider fallbacks on the original replayable body.
type upstreamRequestGzipTransport struct {
	base     http.RoundTripper
	upstream *httpUpstreamService
}

func (t *upstreamRequestGzipTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.base.RoundTrip(t.upstream.gzipUpstreamRequestBody(req))
}

// httpClientWithGzip wraps client with a gzip request-body transport when the
// host allowlist is configured. The transport and its connection pool are
// shared with the original client.
func (s *httpUpstreamService) httpClientWithGzip(client *http.Client) *http.Client {
	if client == nil || s.cfg == nil || len(s.cfg.Gateway.UpstreamGzipRequestHosts) == 0 {
		return client
	}
	if _, ok := client.Transport.(*upstreamRequestGzipTransport); ok {
		return client
	}
	clone := *client
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	clone.Transport = &upstreamRequestGzipTransport{base: base, upstream: s}
	return &clone
}

// gzipUpstreamRequestBody returns req unchanged unless it is a replayable JSON
// body addressed to an allowlisted host and gzip saves at least 10% of the
// bytes. The original body is never consumed on a skip.
func (s *httpUpstreamService) gzipUpstreamRequestBody(req *http.Request) *http.Request {
	if req == nil || req.URL == nil || req.Body == nil || req.GetBody == nil {
		return req
	}
	if req.ContentLength < upstreamGzipMinBodyBytes || req.ContentLength > upstreamGzipMaxBodyBytes {
		return req
	}
	if !upstreamGzipHostAllowed(req.URL.Hostname(), s.cfg.Gateway.UpstreamGzipRequestHosts) {
		return req
	}
	if !compressibleUpstreamJSON(req.Header) {
		return req
	}

	select {
	case upstreamGzipSlots <- struct{}{}:
	default:
		return req
	}
	defer func() { <-upstreamGzipSlots }()

	out := gzipReplayableRequest(req)
	if out == req {
		return req
	}
	slog.Info("upstream_request_gzip_compressed",
		"host", req.URL.Host,
		"raw_bytes", req.ContentLength,
		"wire_bytes", out.ContentLength,
	)
	return out
}

// upstreamGzipHostAllowed matches exact hostnames and "*.example.com" wildcards.
func upstreamGzipHostAllowed(host string, patterns []string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, pattern := range patterns {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if pattern == "" {
			continue
		}
		if strings.HasPrefix(pattern, "*.") {
			if strings.HasSuffix(host, pattern[1:]) {
				return true
			}
			continue
		}
		if host == pattern {
			return true
		}
	}
	return false
}

// compressibleUpstreamJSON rejects bodies whose bytes are already encoded,
// signed, or not JSON.
func compressibleUpstreamJSON(headers http.Header) bool {
	var isJSON bool
	for name, values := range headers {
		switch strings.ToLower(name) {
		case "content-type":
			if len(values) != 1 || isJSON {
				return false
			}
			mediaType, _, err := mime.ParseMediaType(values[0])
			isJSON = err == nil && (mediaType == "application/json" || strings.HasSuffix(mediaType, "+json"))
			if !isJSON {
				return false
			}
		case "content-encoding":
			for _, value := range values {
				if value != "" && !strings.EqualFold(strings.TrimSpace(value), "identity") {
					return false
				}
			}
		case "content-md5", "digest", "content-digest", "signature", "signature-input", "x-amz-content-sha256":
			return false // preserve the bytes used for an integrity check or signature
		case "authorization":
			for _, value := range values {
				if strings.HasPrefix(value, "AWS4-") {
					return false
				}
			}
		}
	}
	return isJSON
}
