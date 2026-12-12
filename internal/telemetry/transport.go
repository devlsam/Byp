package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func defaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 75 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   20 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   20 * time.Second,
			ResponseHeaderTimeout: 70 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			MaxIdleConns:          4,
			IdleConnTimeout:       90 * time.Second,
		},
	}
}

func (s *Service) computeBackoffLocked(retryAfterHeader string, now time.Time) time.Duration {
	shift := s.failures - 1
	if shift < 0 {
		shift = 0
	}
	if shift > 10 {
		shift = 10
	}
	exp := s.cfg.BaseBackoff * (1 << shift)
	if exp > s.cfg.MaxBackoff {
		exp = s.cfg.MaxBackoff
	}
	// Apply 0.75..1.25 jitter factor within configured bounds.
	jitterMult := 0.75 + rand.Float64()*0.5
	delay := time.Duration(float64(exp) * jitterMult)
	if delay < s.cfg.BaseBackoff {
		delay = s.cfg.BaseBackoff
	}
	if delay > s.cfg.MaxBackoff {
		delay = s.cfg.MaxBackoff
	}

	if ra := parseRetryAfter(retryAfterHeader, now); ra > delay {
		delay = ra
	}
	return delay
}

func parseRetryAfter(header string, now time.Time) time.Duration {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return 0
	}
	var parsed time.Duration
	if secs, err := strconv.Atoi(trimmed); err == nil {
		if secs <= 0 {
			return 0
		}
		parsed = time.Duration(secs) * time.Second
	} else if t, err := http.ParseTime(trimmed); err == nil {
		if d := t.Sub(now); d > 0 {
			parsed = d
		}
	}
	if parsed > maxRetryAfterCap {
		return maxRetryAfterCap
	}
	return parsed
}

func (s *Service) doJSON(ctx context.Context, method, path string, body any) (statusCode int, retryAfter string, err error) {
	s.mu.Lock()
	serverURL := s.cfg.ServerURL
	writeKey := s.cfg.WriteKey
	client := s.httpClient
	s.mu.Unlock()

	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, "", err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, serverURL+path, bodyReader)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Authorization", "Key "+writeKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, resp.Header.Get("Retry-After"), nil
}

