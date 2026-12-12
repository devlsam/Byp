package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestMeasureWarmHTTPDelayUsesKeepAliveSecondRTT(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			time.Sleep(120 * time.Millisecond)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client, tr, err := newKeepAliveProxyClient("", 5*time.Second)
	if err != nil {
		t.Fatalf("newKeepAliveProxyClient failed: %v", err)
	}
	defer tr.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	delay, err := measureWarmHTTPDelay(ctx, client, srv.URL)
	if err != nil {
		t.Fatalf("measureWarmHTTPDelay failed: %v", err)
	}
	if delay <= 0 || delay >= 80 {
		t.Fatalf("expected warm 2nd-RTT delay in (0, 80)ms, got %d ms", delay)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("expected 2 HEAD requests (warmup + 1-RTT sample), got %d", got)
	}
}

func TestMeasureWarmHTTPDelayRejectsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	client, tr, err := newKeepAliveProxyClient("", 3*time.Second)
	if err != nil {
		t.Fatalf("newKeepAliveProxyClient failed: %v", err)
	}
	defer tr.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	delay, err := measureWarmHTTPDelay(ctx, client, srv.URL)
	if err == nil || delay != -1 {
		t.Fatalf("expected error and delay=-1 for HTTP 502, got delay=%d err=%v", delay, err)
	}
}

func TestMeasureLiveConnectionDelayFallsBack(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer primary.Close()

	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer fallback.Close()

	delay, host, err := MeasureLiveConnectionDelay(primary.URL, fallback.URL, "", 3*time.Second)
	if err != nil {
		t.Fatalf("expected fallback probe to succeed, got err=%v", err)
	}
	if delay <= 0 {
		t.Fatalf("expected positive delay from fallback server, got %d", delay)
	}
	if host != hostFromProbeURL(fallback.URL) {
		t.Fatalf("expected fallback host %q, got %q", hostFromProbeURL(fallback.URL), host)
	}
}

