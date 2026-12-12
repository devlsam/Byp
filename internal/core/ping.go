package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	xrayNet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/session"
	"github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/infra/conf"
)

const pingBatchSize = 5

// PingTarget describes a stored profile and any chained outbounds to probe through an isolated Xray instance.
type PingTarget struct {
	ID             string
	OutboundJSON   string
	ChainOutbounds []map[string]any
}

func clampDelayMs(d int64) int64 {
	if d < 1 {
		return 1
	}
	return d
}

func hostFromProbeURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

func newKeepAliveProxyClient(proxyAddr string, timeout time.Duration) (*http.Client, *http.Transport, error) {
	tr := &http.Transport{
		DisableKeepAlives:   false,
		MaxIdleConns:        2,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     10 * time.Second,
	}
	if proxyAddr != "" {
		proxyURL, err := url.Parse(proxyAddr)
		if err != nil {
			return nil, nil, err
		}
		tr.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, tr, nil
}

// measureWarmHTTPDelay performs an initial HEAD request to establish/warm the TCP+TLS tunnel,
// then times a second HEAD request over the reused keep-alive connection to capture true 1-RTT latency.
func measureWarmHTTPDelay(ctx context.Context, client *http.Client, targetURL string) (int64, error) {
	req1, err := http.NewRequestWithContext(ctx, http.MethodHead, targetURL, nil)
	if err != nil {
		return -1, err
	}
	t1 := time.Now()
	resp1, err := client.Do(req1)
	firstDelay := time.Since(t1).Milliseconds()
	if err != nil {
		return -1, err
	}
	_, _ = io.Copy(io.Discard, resp1.Body)
	_ = resp1.Body.Close()
	if resp1.StatusCode < 200 || resp1.StatusCode >= 400 {
		return -1, fmt.Errorf("unexpected HTTP status %d from %s", resp1.StatusCode, targetURL)
	}

	var reused bool
	traceCtx := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			reused = info.Reused
		},
	})
	req2, err := http.NewRequestWithContext(traceCtx, http.MethodHead, targetURL, nil)
	if err != nil {
		return clampDelayMs(firstDelay), nil
	}
	t2 := time.Now()
	resp2, err := client.Do(req2)
	warmDelay := time.Since(t2).Milliseconds()
	if err != nil {
		return clampDelayMs(firstDelay), nil
	}
	_, _ = io.Copy(io.Discard, resp2.Body)
	_ = resp2.Body.Close()
	if resp2.StatusCode < 200 || resp2.StatusCode >= 400 {
		return clampDelayMs(firstDelay), nil
	}

	if reused {
		return clampDelayMs(warmDelay), nil
	}
	return clampDelayMs(min(firstDelay, warmDelay)), nil
}

// MeasureLiveConnectionDelay tests warm 1-RTT HTTP latency to primaryURL with an optional fallbackURL.
func MeasureLiveConnectionDelay(primaryURL, fallbackURL, proxyAddr string, timeout time.Duration) (int64, string, error) {
	if timeout <= 0 {
		timeout = 6 * time.Second
	}

	probeOne := func(targetURL string) (int64, error) {
		client, tr, err := newKeepAliveProxyClient(proxyAddr, timeout)
		if err != nil {
			return -1, err
		}
		defer tr.CloseIdleConnections()

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return measureWarmHTTPDelay(ctx, client, targetURL)
	}

	delay, err := probeOne(primaryURL)
	if err == nil && delay > 0 {
		return delay, hostFromProbeURL(primaryURL), nil
	}

	if fallbackURL != "" {
		fbDelay, fbErr := probeOne(fallbackURL)
		if fbErr == nil && fbDelay > 0 {
			return fbDelay, hostFromProbeURL(fallbackURL), nil
		}
		if err == nil {
			err = fbErr
		}
	}

	return -1, "", err
}

// MeasureActiveDelay tests real 1-RTT HTTP latency via the active local SOCKS5 proxy port.
func (m *XrayManager) MeasureActiveDelay(targetURL string, socksPort int) (int64, error) {
	if !m.IsRunning() {
		return -1, fmt.Errorf("xray is not running")
	}
	proxyAddr := fmt.Sprintf("socks5://127.0.0.1:%d", socksPort)
	timeout := 8 * time.Second
	client, tr, err := newKeepAliveProxyClient(proxyAddr, timeout)
	if err != nil {
		return -1, err
	}
	defer tr.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return measureWarmHTTPDelay(ctx, client, targetURL)
}

// MeasureServerPing tests network latency to a target server.
// If the core engine is running, it tests end-to-end HTTP delay; otherwise it performs a TCP handshake probe.
func (m *XrayManager) MeasureServerPing(server string, port int, targetURL string, socksPort int) int64 {
	if m.IsRunning() {
		if delay, err := m.MeasureActiveDelay(targetURL, socksPort); err == nil && delay > 0 {
			return delay
		}
	}

	if server != "" && port > 0 {
		start := time.Now()
		target := net.JoinHostPort(strings.Trim(server, "[]"), strconv.Itoa(port))
		conn, err := net.DialTimeout("tcp", target, 4*time.Second)
		if err == nil {
			delay := time.Since(start).Milliseconds()
			_ = conn.Close()
			if delay < 1 {
				delay = 1
			}
			return delay
		}
	}

	return -1
}

// MeasureOutboundsBatch measures real HTTP latency across any Xray protocol (TCP, XHTTP, UDP/Hysteria2,
// WireGuard, MASQUE, Fragment, or chained outbounds) using ephemeral, portless in-memory Xray instances.
func (m *XrayManager) MeasureOutboundsBatch(
	targets []PingTarget,
	targetURL string,
	timeout time.Duration,
	onResult func(id string, ping int64),
) map[string]int64 {
	results := make(map[string]int64, len(targets))
	if len(targets) == 0 {
		return results
	}
	if timeout <= 0 {
		timeout = 6 * time.Second
	}

	var mu sync.Mutex
	var cbMu sync.Mutex
	record := func(id string, val int64) {
		if val < 0 {
			val = -1
		}
		mu.Lock()
		results[id] = val
		mu.Unlock()
		if onResult != nil {
			cbMu.Lock()
			onResult(id, val)
			cbMu.Unlock()
		}
	}

	chunkCh := make(chan []PingTarget)
	var workerWG sync.WaitGroup
	workerCount := 2
	for range workerCount {
		workerWG.Add(1)
		go func() {
			defer workerWG.Done()
			for batch := range chunkCh {
				runIsolatedPingBatch(batch, targetURL, timeout, record)
			}
		}()
	}

	for i := 0; i < len(targets); i += pingBatchSize {
		end := i + pingBatchSize
		if end > len(targets) {
			end = len(targets)
		}
		chunkCh <- targets[i:end]
	}
	close(chunkCh)

	workerWG.Wait()
	return results
}

type preparedProbeTarget struct {
	target      PingTarget
	outboundTag string
}

func runIsolatedPingBatch(
	batch []PingTarget,
	targetURL string,
	timeout time.Duration,
	record func(id string, ping int64),
) {
	var mergedOutbounds []conf.OutboundDetourConfig
	var probes []preparedProbeTarget
	batchDNSHosts := make(map[string]any)

	for idx, item := range batch {
		prepared, entryTag, err := preparePingTargetOutbounds(item, idx, batchDNSHosts)
		if err != nil || len(prepared) == 0 {
			record(item.ID, -1)
			continue
		}
		mergedOutbounds = append(mergedOutbounds, prepared...)
		probes = append(probes, preparedProbeTarget{
			target:      item,
			outboundTag: entryTag,
		})
	}

	if len(probes) == 0 || len(mergedOutbounds) == 0 {
		return
	}

	confObj := &conf.Config{
		LogConfig:       &conf.LogConfig{LogLevel: "none"},
		OutboundConfigs: mergedOutbounds,
	}
	if len(batchDNSHosts) > 0 {
		dnsRaw, err := json.Marshal(map[string]any{
			"hosts":   batchDNSHosts,
			"servers": []string{"1.1.1.1", "localhost"},
		})
		if err != nil {
			failOrFallbackBatch(probes, targetURL, timeout, record)
			return
		}
		var dnsConf conf.DNSConfig
		if err := json.Unmarshal(dnsRaw, &dnsConf); err != nil {
			failOrFallbackBatch(probes, targetURL, timeout, record)
			return
		}
		confObj.DNSConfig = &dnsConf
	}

	pbConfig, err := confObj.Build()
	if err != nil {
		failOrFallbackBatch(probes, targetURL, timeout, record)
		return
	}

	server, err := core.New(pbConfig)
	if err != nil {
		failOrFallbackBatch(probes, targetURL, timeout, record)
		return
	}
	if err := server.Start(); err != nil {
		_ = server.Close()
		failOrFallbackBatch(probes, targetURL, timeout, record)
		return
	}
	defer func() {
		_ = server.Close()
	}()

	var wg sync.WaitGroup
	for _, probe := range probes {
		wg.Add(1)
		go func(pt preparedProbeTarget) {
			defer wg.Done()
			delay := probeForcedOutbound(server, pt.outboundTag, targetURL, timeout)
			record(pt.target.ID, delay)
		}(probe)
	}
	wg.Wait()
}

func failOrFallbackBatch(
	probes []preparedProbeTarget,
	targetURL string,
	timeout time.Duration,
	record func(id string, ping int64),
) {
	if len(probes) <= 1 {
		for _, p := range probes {
			record(p.target.ID, -1)
		}
		return
	}
	for _, p := range probes {
		runIsolatedPingBatch([]PingTarget{p.target}, targetURL, timeout, record)
	}
}

func probeForcedOutbound(
	server *core.Instance,
	outboundTag string,
	targetURL string,
	timeout time.Duration,
) int64 {
	transport := &http.Transport{
		DisableKeepAlives:   false,
		MaxIdleConns:        2,
		MaxIdleConnsPerHost: 2,
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			if network != "tcp" && network != "tcp4" && network != "tcp6" {
				return nil, fmt.Errorf("unsupported ping network %q", network)
			}
			dest, err := xrayNet.ParseDestination("tcp:" + address)
			if err != nil {
				return nil, err
			}
			ctx = session.SetForcedOutboundTagToContext(ctx, outboundTag)
			return core.Dial(ctx, server, dest)
		},
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	delay, err := measureWarmHTTPDelay(ctx, client, targetURL)
	if err != nil || delay < 0 {
		return -1
	}
	return delay
}

func preparePingTargetOutbounds(target PingTarget, batchIdx int, dnsHosts map[string]any) ([]conf.OutboundDetourConfig, string, error) {
	hopPrefix := fmt.Sprintf("__byp_hop_%d_", batchIdx)
	cloned, _, oldEntryTag, err := assembleChainedOutbounds(target.OutboundJSON, target.ChainOutbounds, hopPrefix)
	if err != nil {
		return nil, "", err
	}

	// Namespace every outbound tag for this batch item, remap internal dialerProxy references,
	// and apply Xray v26 compatibility normalization (allowInsecure removal & no-TLS host bridge).
	tagMap := make(map[string]string, len(cloned))
	for order, ob := range cloned {
		origTag, _ := ob["tag"].(string)
		newTag := fmt.Sprintf("__byp_ping_%d_%d", batchIdx, order)
		if order == 0 && oldEntryTag != "" {
			tagMap[oldEntryTag] = newTag
		}
		if origTag != "" {
			tagMap[origTag] = newTag
		}
		ob["tag"] = newTag

		alias := fmt.Sprintf("proxynode-%d-%d", batchIdx, order)
		var resolvedIP string
		if needsNoTLSBridge(ob) {
			targetHost, _ := ExtractOutboundEndpoint(ob)
			resolvedIP = resolveFirstIPv4(targetHost)
		}
		normalizeOutboundForXray(ob, alias, resolvedIP, dnsHosts)
	}

	detours := make([]conf.OutboundDetourConfig, 0, len(cloned))
	for _, ob := range cloned {
		if dp := extractDialerProxy(ob); dp != "" {
			if mapped, exists := tagMap[dp]; exists {
				setDialerProxy(ob, mapped)
			}
		}

		det, err := buildOutboundDetour(ob)
		if err != nil {
			return nil, "", err
		}
		detours = append(detours, det)
	}

	entryTag, _ := cloned[0]["tag"].(string)
	return detours, entryTag, nil
}

func resolveFirstIPv4(host string) string {
	trimmed := strings.Trim(strings.TrimSpace(host), "[]")
	if trimmed == "" {
		return ""
	}
	if ip := net.ParseIP(trimmed); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			return ip4.String()
		}
		return ip.String()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", trimmed)
	if err != nil {
		return ""
	}
	for _, ip := range ips {
		if ip4 := ip.To4(); ip4 != nil {
			return ip4.String()
		}
	}
	return ""
}
