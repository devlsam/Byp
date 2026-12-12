package plugins

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

func TestGhostLaneArchSpecHashes(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		spec, ok := ghostLaneArchSpecs[arch]
		if !ok {
			t.Fatalf("missing ghostLaneArchSpec for %s", arch)
		}
		for _, ext := range []string{"inf", "cat", "sys"} {
			h, err := decodeBase64Hash(spec.Hashes[ext])
			if err != nil || len(h) != 32 {
				t.Fatalf("invalid SHA-256 hash for %s/%s: err=%v len=%d", arch, ext, err, len(h))
			}
		}
	}
}

func TestSetupAPIPropChangeStructLayout(t *testing.T) {
	if runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64" {
		if got := unsafe.Sizeof(spDevinfoData{}); got != 32 {
			t.Fatalf("spDevinfoData size mismatch on 64-bit: got %d bytes, want 32", got)
		}
	}
	if got := unsafe.Sizeof(spClassInstallHeader{}); got != 8 {
		t.Fatalf("spClassInstallHeader size mismatch: got %d bytes, want 8", got)
	}
	if got := unsafe.Sizeof(spPropChangeParams{}); got != 20 {
		t.Fatalf("spPropChangeParams size mismatch: got %d bytes, want 20", got)
	}
}

func TestGhostLanePluginDirUsesGhostLaneFolder(t *testing.T) {
	dir, err := GhostLanePluginDir()
	if err != nil {
		t.Fatalf("GhostLanePluginDir failed: %v", err)
	}
	wantSuffix := filepath.Join("plugins", "ghost-lane", GhostLaneDriverVersion)
	if !strings.HasSuffix(strings.ToLower(dir), strings.ToLower(wantSuffix)) {
		t.Fatalf("expected plugin dir ending with %q, got %q", wantSuffix, dir)
	}
	if strings.Contains(strings.ToLower(dir), "mullvad") {
		t.Fatalf("plugin dir must not contain 'mullvad': %q", dir)
	}
}
