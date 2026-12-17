package repository

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"go.uber.org/zap"
)

const (
	openAIRequestCompressionMinBytes   = 256 << 10
	openAIRequestCompressionMaxBytes   = 128 << 20
	verifiedRequestCompressionMinBytes = 64 << 10
)

// Compression is optional: under CPU/memory pressure send the original request
// instead of adding a compression queue or allocating unbounded buffers.
var openAIRequestCompressionSlots = make(chan struct{}, 2)

// Both transports share one extra-large encoder slot. Keep the result in
// individually budgeted chunks so growing a slice never doubles peak memory.
var largeRequestCompressionSlot = make(chan struct{}, 1)

type compressionBuffer struct {
	ctx                   context.Context
	chunks                [][]byte
	limit, used, reserved int
}

const compressionChunkSize = 256 << 10

func (b *compressionBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.used {
		return 0, io.ErrShortBuffer
	}
	n := 0
	for len(p) > 0 {
		i := b.used / compressionChunkSize
		if i == len(b.chunks) {
			size := min(compressionChunkSize, b.limit-b.used)
			if err := httputil.ReserveRequestBodyMemory(b.ctx, int64(size)); err != nil {
				return n, err
			}
			b.chunks = append(b.chunks, make([]byte, size))
			b.reserved += size
		}
		written := copy(b.chunks[i][b.used%compressionChunkSize:], p)
		b.used += written
		n += written
		p = p[written:]
	}
	return n, nil
}

func (b *compressionBuffer) reader() (io.ReadCloser, error) {
	parts := make([]io.Reader, 0, len(b.chunks))
	remaining := b.used
	for _, chunk := range b.chunks {
		size := min(len(chunk), remaining)
		parts = append(parts, bytes.NewReader(chunk[:size]))
		remaining -= size
		if remaining == 0 {
			break
		}
	}
	return io.NopCloser(io.MultiReader(parts...)), nil
}

func (s *httpUpstreamService) compressOpenAIRequest(req *http.Request, profile service.HTTPUpstreamProfile, accountID int64) *http.Request {
	if s.cfg == nil || !s.cfg.Gateway.OpenAIRequestGzipEnabled || profile != service.HTTPUpstreamProfileOpenAI || req == nil || req.URL == nil {
		return req
	}
	// Third-party uploads require explicit, exact-host opt-in after a completed
	// live probe. Never infer gzip support from OpenAI compatibility, and never
	// retry an encoded POST as plaintext after an ambiguous upstream response.
	oauth := req.URL.Host == "chatgpt.com" && req.URL.Path == "/backend-api/codex/responses" && req.Header.Get("Chatgpt-Account-Id") != ""
	verified := false
	if req.URL.Path == "/v1/responses" && (req.URL.Port() == "" || req.URL.Port() == "443") && req.URL.User == nil {
		for _, host := range s.cfg.Gateway.OpenAIRequestGzipHosts {
			if strings.EqualFold(req.URL.Hostname(), strings.TrimSpace(host)) {
				verified = true
				break
			}
		}
	}
	minimumBytes := int64(openAIRequestCompressionMinBytes)
	if verified {
		minimumBytes = verifiedRequestCompressionMinBytes
	}
	if req.Method != http.MethodPost || req.URL.Scheme != "https" || (!oauth && !verified) || req.URL.RawQuery != "" ||
		!strings.HasPrefix(req.Header.Get("Authorization"), "Bearer ") ||
		req.Header.Get("Content-Encoding") != "" || req.Body == nil || req.GetBody == nil ||
		req.ContentLength < minimumBytes || req.ContentLength > openAIRequestCompressionMaxBytes || req.Context().Err() != nil {
		return req
	}
	for h := range req.Header {
		switch strings.ToLower(h) {
		case "content-md5", "digest", "content-digest", "signature", "signature-input", "x-amz-content-sha256", "content-encoding":
			return req
		}
	}
	select {
	case openAIRequestCompressionSlots <- struct{}{}:
		defer func() { <-openAIRequestCompressionSlots }()
	default:
		return req
	}
	started := time.Now()
	out := gzipReplayableRequest(req)
	if out == req {
		return req
	}
	logger.FromContext(req.Context()).Info("upstream request compressed",
		zap.String("component", "upstream.request_compression"),
		zap.Int64("account_id", accountID),
		zap.Int64("original_bytes", req.ContentLength), zap.Int64("wire_bytes", out.ContentLength),
		zap.Int64("compression_ms", time.Since(started).Milliseconds()),
	)
	return out
}

// Keep the original body untouched until compression has fully succeeded.
// The returned replayable body shares the lifetime of the request reservation.
func gzipReplayableRequest(req *http.Request) *http.Request {
	if req.Context().Err() != nil {
		return req
	}
	if req.ContentLength > 64<<20 {
		select {
		case largeRequestCompressionSlot <- struct{}{}:
			defer func() { <-largeRequestCompressionSlot }()
		default:
			return req
		}
	}
	buf := &compressionBuffer{ctx: req.Context(), limit: int(req.ContentLength * 9 / 10)}
	// BestSpeed may store opaque base64 data verbatim. Only retry the
	// encoding locally when savings are insufficient, reusing the same chunks.
	err := compressReplayableRequest(req, buf, gzip.BestSpeed)
	if errors.Is(err, io.ErrShortBuffer) && req.Context().Err() == nil {
		buf.used = 0
		err = compressReplayableRequest(req, buf, gzip.HuffmanOnly)
	}
	if err != nil || req.Context().Err() != nil {
		httputil.ReleaseRequestBodyMemory(req.Context(), int64(buf.reserved))
		return req
	}
	out := req.Clone(req.Context())
	// Forwarders can preserve the original header casing.
	for name := range out.Header {
		if strings.EqualFold(name, "Content-Length") || strings.EqualFold(name, "Content-Encoding") {
			delete(out.Header, name)
		}
	}
	out.Header.Set("Content-Encoding", "gzip")
	out.ContentLength = int64(buf.used)
	out.GetBody = buf.reader
	out.Body, _ = out.GetBody()
	_ = req.Body.Close()
	return out
}

type compressionSource struct {
	ctx context.Context
	io.Reader
}

func (r compressionSource) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

func compressReplayableRequest(req *http.Request, output io.Writer, level int) error {
	source, err := req.GetBody()
	if err != nil {
		return err
	}
	if source == nil {
		return io.ErrUnexpectedEOF
	}
	defer source.Close()
	writer, err := gzip.NewWriterLevel(output, level)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(writer, compressionSource{req.Context(), io.LimitReader(source, req.ContentLength+1)})
	closeErr := writer.Close()
	if copyErr != nil {
		return copyErr
	}
	if n != req.ContentLength {
		return io.ErrUnexpectedEOF
	}
	return closeErr
}
