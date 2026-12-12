package plugins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxDriverDownloadBytes = 16 << 20 // 16 MiB safety cap per driver file

func buildHTTPClients(proxyURL string) ([]*http.Client, func()) {
	var clients []*http.Client
	var transports []*http.Transport

	addTransport := func(tr *http.Transport) {
		transports = append(transports, tr)
		clients = append(clients, &http.Client{
			Timeout:   25 * time.Second,
			Transport: tr,
		})
	}

	if trimmedProxy := strings.TrimSpace(proxyURL); trimmedProxy != "" {
		parsed, err := url.Parse(trimmedProxy)
		if err != nil {
			log.Printf("[Plugins] Invalid download proxy URL %q: %v", trimmedProxy, err)
		} else {
			addTransport(&http.Transport{Proxy: http.ProxyURL(parsed)})
		}
	}
	addTransport(&http.Transport{Proxy: http.ProxyFromEnvironment})

	cleanup := func() {
		for _, tr := range transports {
			tr.CloseIdleConnections()
		}
	}
	return clients, cleanup
}

func downloadBytesWithFallback(ctx context.Context, clients []*http.Client, rawURL string) ([]byte, error) {
	var lastErr error
	for _, c := range clients {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "BYP-Client/1.0")
		resp, err := c.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxDriverDownloadBytes+1))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if len(body) > maxDriverDownloadBytes {
			lastErr = fmt.Errorf("response from %s exceeded %d byte safety limit", rawURL, maxDriverDownloadBytes)
			continue
		}
		return body, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no HTTP client available")
	}
	return nil, lastErr
}

// DownloadGhostLaneDriverFiles downloads and SHA-256 verifies the pinned Ghost Lane driver package.
func DownloadGhostLaneDriverFiles(ctx context.Context, proxyURL string, onProgress func(PluginProgressEvent)) (string, error) {
	spec, err := currentGhostLaneArchSpec()
	if err != nil {
		return "", err
	}
	dir, err := GhostLanePluginDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}

	baseURL := fmt.Sprintf("https://raw.githubusercontent.com/mullvad/mullvadvpn-app-binaries/%s/%s/split-tunnel", driverBinaryCommit, spec.Triplet)
	clients, closeClients := buildHTTPClients(proxyURL)
	defer closeClients()

	type stagedFile struct {
		tmpPath    string
		targetPath string
	}
	var staged []stagedFile
	cleanupStaged := func() {
		for _, s := range staged {
			_ = os.Remove(s.tmpPath)
		}
	}

	for idx, ext := range driverFileExts {
		filename := driverFileBase + "." + ext
		target := filepath.Join(dir, filename)
		pctBase := idx * 30

		exists, match, err := fileMatchesSHA256(target, spec.Hashes[ext])
		if err == nil && exists && match {
			emitProgress(onProgress, "verifying", fmt.Sprintf("Verified cached package file (%s)", ext), pctBase+30)
			continue
		}

		emitProgress(onProgress, "downloading", fmt.Sprintf("Downloading Ghost Lane package (%s)...", ext), pctBase+10)
		data, err := downloadBytesWithFallback(ctx, clients, baseURL+"/"+filename)
		if err != nil {
			cleanupStaged()
			emitProgress(onProgress, "error", fmt.Sprintf("Failed to download Ghost Lane package (%s): %v", ext, err), pctBase)
			return "", fmt.Errorf("failed to download %s: %w", filename, err)
		}

		emitProgress(onProgress, "verifying", fmt.Sprintf("Verifying SHA-256 (%s)...", ext), pctBase+25)
		expected, err := decodeBase64Hash(spec.Hashes[ext])
		if err != nil {
			cleanupStaged()
			return "", err
		}
		sum := sha256.Sum256(data)
		if !bytes.Equal(sum[:], expected) {
			cleanupStaged()
			return "", fmt.Errorf("SHA-256 checksum mismatch for %s", filename)
		}

		tmpFile, err := os.CreateTemp(dir, filename+".*.tmp")
		if err != nil {
			cleanupStaged()
			return "", err
		}
		tmpPath := tmpFile.Name()
		if _, err := tmpFile.Write(data); err != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			cleanupStaged()
			return "", err
		}
		if err := tmpFile.Close(); err != nil {
			_ = os.Remove(tmpPath)
			cleanupStaged()
			return "", err
		}
		staged = append(staged, stagedFile{tmpPath: tmpPath, targetPath: target})
	}

	// Atomically promote all verified temp files only after every file passed checksum verification.
	for _, s := range staged {
		if err := os.Rename(s.tmpPath, s.targetPath); err != nil {
			if rmErr := os.Remove(s.targetPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				cleanupStaged()
				return "", err
			}
			if err2 := os.Rename(s.tmpPath, s.targetPath); err2 != nil {
				cleanupStaged()
				return "", err2
			}
		}
	}

	emitProgress(onProgress, "done", "Ghost Lane driver package downloaded and verified (SHA-256)", 100)
	return dir, nil
}

