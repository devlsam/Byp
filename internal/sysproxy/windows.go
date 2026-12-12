package sysproxy

import (
	"fmt"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	internetOptionSettingsChanged = 39
	internetOptionRefresh         = 37
	internetSettingsRegPath       = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
)

var (
	modWinInet                = windows.NewLazySystemDLL("wininet.dll")
	procInternetSetOption     = modWinInet.NewProc("InternetSetOptionW")
	modKernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procSetConsoleCtrlHandler = modKernel32.NewProc("SetConsoleCtrlHandler")

	proxyMu           sync.Mutex
	proxyEnabledByApp atomic.Bool
	cleanupRegistered sync.Once
)

// RegisterCleanupHandler registers a Windows console/shutdown handler that clears the system
// proxy on abrupt exit, only when this application enabled the proxy itself.
func RegisterCleanupHandler() {
	cleanupRegistered.Do(func() {
		if procSetConsoleCtrlHandler.Find() != nil {
			return
		}
		cb := windows.NewCallback(func(ctrlType uint32) uintptr {
			if !proxyEnabledByApp.Load() {
				return 0
			}
			if !proxyMu.TryLock() {
				return 0
			}
			defer proxyMu.Unlock()
			_ = clearProxyLocked()
			return 0
		})
		_, _, _ = procSetConsoleCtrlHandler.Call(cb, 1)
	})
}

// SetProxy enables the Windows system proxy pointing to 127.0.0.1:httpPort.
func SetProxy(httpPort int) error {
	if httpPort < 1 || httpPort > 65535 {
		return fmt.Errorf("invalid HTTP proxy port: %d", httpPort)
	}

	proxyMu.Lock()
	defer proxyMu.Unlock()

	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsRegPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("failed to open registry key: %w", err)
	}
	defer k.Close()

	proxyServer := fmt.Sprintf("127.0.0.1:%d", httpPort)
	proxyOverride := "localhost;127.*;10.*;172.16.*;192.168.*;<local>"

	// Write address and override before flipping ProxyEnable to avoid an empty/stale active proxy.
	if err := k.SetStringValue("ProxyServer", proxyServer); err != nil {
		return fmt.Errorf("failed to set ProxyServer: %w", err)
	}
	if err := k.SetStringValue("ProxyOverride", proxyOverride); err != nil {
		return fmt.Errorf("failed to set ProxyOverride: %w", err)
	}
	if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
		return fmt.Errorf("failed to set ProxyEnable: %w", err)
	}

	proxyEnabledByApp.Store(true)
	refreshWinInet()
	return nil
}

// ClearProxy disables the Windows system proxy.
func ClearProxy() error {
	proxyMu.Lock()
	defer proxyMu.Unlock()
	return clearProxyLocked()
}

func clearProxyLocked() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsRegPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("failed to open registry key: %w", err)
	}
	defer k.Close()

	if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
		return fmt.Errorf("failed to clear ProxyEnable: %w", err)
	}

	proxyEnabledByApp.Store(false)
	refreshWinInet()
	return nil
}

// refreshWinInet triggers InternetSetOptionW (39 & 37) so system settings apply immediately.
func refreshWinInet() {
	if procInternetSetOption.Find() == nil {
		_, _, _ = procInternetSetOption.Call(0, uintptr(internetOptionSettingsChanged), 0, 0)
		_, _, _ = procInternetSetOption.Call(0, uintptr(internetOptionRefresh), 0, 0)
	}
}
