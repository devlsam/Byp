package tun

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func boolU8(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

func clampRingMB(ringMB int) uint32 {
	if ringMB < 1 || ringMB > 16 {
		ringMB = 4
	}
	return uint32(ringMB) * 1024 * 1024
}

func clampMTU(mtu int) uint32 {
	if mtu < 576 || mtu > 9000 {
		mtu = 1500
	}
	return uint32(mtu)
}

type zeltunBridge struct {
	dll    *windows.LazyDLL
	callMu sync.Mutex

	procStart          *windows.LazyProc
	procStop           *windows.LazyProc
	procSetRules       *windows.LazyProc
	procSetOptions     *windows.LazyProc
	procConfigAdapter  *windows.LazyProc
	procSetDns         *windows.LazyProc
	procSetTunBehavior *windows.LazyProc
	procUpdatePhysIf   *windows.LazyProc
	procSetSocks       *windows.LazyProc
	procAddBypassIp    *windows.LazyProc
	procClearBypassIps *windows.LazyProc
	procGetStatsEx     *windows.LazyProc
	procCleanupStale   *windows.LazyProc
	procPollLog        *windows.LazyProc
	procGetLastError   *windows.LazyProc

	hasGhostLane         bool
	usesGhostLaneABI     bool
	hasSplitRulesEx      bool
	procGhostLaneAvail   *windows.LazyProc
	procStartGhostLane   *windows.LazyProc
	procRecoverGhostLane *windows.LazyProc
	procSetSplitRulesEx  *windows.LazyProc
}

var (
	zeltunMu       sync.Mutex
	zeltunInstance *zeltunBridge
)

func resolveProc(dll *windows.LazyDLL, primary, fallback string) (*windows.LazyProc, bool) {
	proc := dll.NewProc(primary)
	if proc.Find() == nil {
		return proc, true
	}
	if fallback != "" {
		fb := dll.NewProc(fallback)
		if fb.Find() == nil {
			return fb, false
		}
	}
	return proc, false
}

func getZeltunBridge() (*zeltunBridge, error) {
	zeltunMu.Lock()
	defer zeltunMu.Unlock()

	if zeltunInstance != nil {
		return zeltunInstance, nil
	}
	dllPath, err := EnsureZeltunDLL()
	if err != nil {
		return nil, err
	}
	absPath, err := filepath.Abs(dllPath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve absolute path for zeltun.dll: %w", err)
	}

	dll := windows.NewLazyDLL(absPath)
	if err := dll.Load(); err != nil {
		return nil, fmt.Errorf("failed to load zeltun.dll from %s: %w", absPath, err)
	}

	b := &zeltunBridge{
		dll:                dll,
		procStart:          dll.NewProc("zeltun_start"),
		procStop:           dll.NewProc("zeltun_stop"),
		procSetRules:       dll.NewProc("zeltun_set_rules"),
		procSetOptions:     dll.NewProc("zeltun_set_options"),
		procConfigAdapter:  dll.NewProc("zeltun_configure_adapter"),
		procSetDns:         dll.NewProc("zeltun_set_dns"),
		procSetTunBehavior: dll.NewProc("zeltun_set_tun_behavior"),
		procUpdatePhysIf:   dll.NewProc("zeltun_update_physical_if"),
		procSetSocks:       dll.NewProc("zeltun_set_socks"),
		procAddBypassIp:    dll.NewProc("zeltun_add_bypass_ip"),
		procClearBypassIps: dll.NewProc("zeltun_clear_bypass_ips"),
		procGetStatsEx:     dll.NewProc("zeltun_get_stats_ex"),
		procCleanupStale:   dll.NewProc("zeltun_cleanup_stale"),
		procPollLog:        dll.NewProc("zeltun_poll_log"),
		procGetLastError:   dll.NewProc("zeltun_get_last_error"),
	}

	mandatoryProcs := []struct {
		name string
		proc *windows.LazyProc
	}{
		{"zeltun_start", b.procStart},
		{"zeltun_stop", b.procStop},
		{"zeltun_set_rules", b.procSetRules},
		{"zeltun_set_options", b.procSetOptions},
		{"zeltun_configure_adapter", b.procConfigAdapter},
		{"zeltun_set_dns", b.procSetDns},
		{"zeltun_set_tun_behavior", b.procSetTunBehavior},
		{"zeltun_update_physical_if", b.procUpdatePhysIf},
		{"zeltun_set_socks", b.procSetSocks},
		{"zeltun_add_bypass_ip", b.procAddBypassIp},
		{"zeltun_clear_bypass_ips", b.procClearBypassIps},
		{"zeltun_get_stats_ex", b.procGetStatsEx},
		{"zeltun_cleanup_stale", b.procCleanupStale},
		{"zeltun_poll_log", b.procPollLog},
		{"zeltun_get_last_error", b.procGetLastError},
	}
	for _, entry := range mandatoryProcs {
		if ferr := entry.proc.Find(); ferr != nil {
			return nil, fmt.Errorf("zeltun.dll missing required export %s: %w", entry.name, ferr)
		}
	}

	procGhostLaneAvail, availIsNew := resolveProc(dll, "zeltun_ghost_lane_available", "zeltun_mullvad_available")
	procStartGhostLane, startIsNew := resolveProc(dll, "zeltun_start_ghost_lane", "zeltun_start_mullvad")
	procRecoverGhostLane, recIsNew := resolveProc(dll, "zeltun_recover_ghost_lane", "zeltun_recover_mullvad")

	b.procGhostLaneAvail = procGhostLaneAvail
	b.procStartGhostLane = procStartGhostLane
	b.procRecoverGhostLane = procRecoverGhostLane
	b.hasGhostLane = procGhostLaneAvail.Find() == nil && procStartGhostLane.Find() == nil && procRecoverGhostLane.Find() == nil
	b.usesGhostLaneABI = availIsNew && startIsNew && recIsNew

	b.procSetSplitRulesEx = dll.NewProc("zeltun_set_split_rules_ex")
	b.hasSplitRulesEx = b.procSetSplitRulesEx.Find() == nil

	zeltunInstance = b
	return b, nil
}

func (b *zeltunBridge) SupportsGhostLane() bool {
	return b.hasGhostLane
}

func (b *zeltunBridge) UsesGhostLaneABI() bool {
	return b.usesGhostLaneABI
}

func (b *zeltunBridge) SupportsSplitRulesEx() bool {
	return b.hasSplitRulesEx
}

func (b *zeltunBridge) lastErrorLocked() string {
	var buf [512]byte
	r, _, _ := b.procGetLastError.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	runtime.KeepAlive(&buf)
	n := int32(r)
	if n <= 0 {
		return ""
	}
	if int(n) > len(buf) {
		n = int32(len(buf))
	}
	return strings.TrimRight(string(buf[:n]), "\x00")
}

func (b *zeltunBridge) checkRet(r uintptr, action string) error {
	code := int32(r)
	if code == 0 {
		return nil
	}
	if msg := b.lastErrorLocked(); msg != "" {
		return fmt.Errorf("%s failed: %s", action, msg)
	}
	return fmt.Errorf("%s failed (code=%d)", action, code)
}

func (b *zeltunBridge) PollLog() (uint8, string, bool) {
	b.callMu.Lock()
	defer b.callMu.Unlock()

	var buf [1024]byte
	var lvl uint8
	r, _, _ := b.procPollLog.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&lvl)))
	runtime.KeepAlive(&buf)
	runtime.KeepAlive(&lvl)
	n := int32(r)
	if n <= 0 {
		return 0, "", false
	}
	if int(n) > len(buf) {
		n = int32(len(buf))
	}
	return lvl, strings.TrimRight(string(buf[:n]), "\x00"), true
}

func (b *zeltunBridge) ConfigureAdapter(name, tunIP, tunGW string, mtu int) error {
	nP, err := windows.BytePtrFromString(name)
	if err != nil {
		return err
	}
	iP, err := windows.BytePtrFromString(tunIP)
	if err != nil {
		return err
	}
	gP, err := windows.BytePtrFromString(tunGW)
	if err != nil {
		return err
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procConfigAdapter.Call(
		uintptr(unsafe.Pointer(nP)),
		uintptr(unsafe.Pointer(iP)),
		uintptr(unsafe.Pointer(gP)),
		uintptr(clampMTU(mtu)),
	)
	runtime.KeepAlive(nP)
	runtime.KeepAlive(iP)
	runtime.KeepAlive(gP)
	return b.checkRet(r, "zeltun_configure_adapter")
}

func (b *zeltunBridge) SetDNS(primary, secondary string, enableNrpt bool) error {
	if strings.TrimSpace(primary) == "" {
		primary = "1.1.1.1"
	}
	pP, err := windows.BytePtrFromString(strings.TrimSpace(primary))
	if err != nil {
		return err
	}
	var sP *byte
	if sec := strings.TrimSpace(secondary); sec != "" {
		sP, err = windows.BytePtrFromString(sec)
		if err != nil {
			return err
		}
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	var r uintptr
	if sP != nil {
		r, _, _ = b.procSetDns.Call(uintptr(unsafe.Pointer(pP)), uintptr(unsafe.Pointer(sP)), boolU8(enableNrpt))
	} else {
		r, _, _ = b.procSetDns.Call(uintptr(unsafe.Pointer(pP)), 0, boolU8(enableNrpt))
	}
	runtime.KeepAlive(pP)
	runtime.KeepAlive(sP)
	return b.checkRet(r, "zeltun_set_dns")
}

func (b *zeltunBridge) SetOptions(opts ZeltunOptions) error {
	b.callMu.Lock()
	defer b.callMu.Unlock()

	opts = opts.Normalize()
	r1, _, _ := b.procSetOptions.Call(uintptr(opts.Bitmask()), uintptr(uint16(opts.TcpMss)))
	if err := b.checkRet(r1, "zeltun_set_options"); err != nil {
		return err
	}
	var ipv6Mode uintptr = 0 // 0 = blackhole ::/1
	if !opts.BlockIpv6 {
		ipv6Mode = 1
	}
	r2, _, _ := b.procSetTunBehavior.Call(ipv6Mode, boolU8(opts.StrictAntiLeak), uintptr(uint32(opts.UdpTimeoutSec)))
	return b.checkRet(r2, "zeltun_set_tun_behavior")
}

func (b *zeltunBridge) SetRules(mode string, apps []string, ghostLaneActive bool) error {
	modeByte := zeltunSplitModeByte(mode)
	formatted, skipped, err := formatZeltunApps(modeByte, apps, ghostLaneActive && modeByte == ZeltunModeExclude)
	if err != nil {
		return err
	}
	if len(skipped) > 0 {
		log.Printf("[Zeltun] Ignored %d invalid Ghost Lane Exclude rule(s): %s", len(skipped), strings.Join(skipped, ", "))
	}

	cP, err := windows.BytePtrFromString(formatted)
	if err != nil {
		return err
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procSetRules.Call(uintptr(modeByte), uintptr(unsafe.Pointer(cP)))
	runtime.KeepAlive(cP)
	return b.checkRet(r, "zeltun_set_rules")
}

// SetSplitRulesEx applies simultaneous Wintun userspace rules and Ghost Lane kernel exclusions.
func (b *zeltunBridge) SetSplitRulesEx(mode string, userspaceApps, ghostLaneApps []string, ghostLaneActive bool, strictGhostPaths bool) error {
	modeByte := zeltunSplitModeByte(mode)
	if !ghostLaneActive && len(deduplicateTrimmedApps(ghostLaneApps)) > 0 {
		return errors.New("Ghost Lane Direct rules require the Ghost Lane backend")
	}

	userspaceFmt, ghostFmt, skipped, err := formatHybridSplitRules(modeByte, userspaceApps, ghostLaneApps, strictGhostPaths)
	if err != nil {
		return err
	}
	if len(skipped) > 0 {
		log.Printf("[Zeltun] Ignored %d invalid Ghost Lane Direct rule(s): %s", len(skipped), strings.Join(skipped, ", "))
	}

	if !b.hasSplitRulesEx {
		if ghostLaneActive && ghostFmt != "" && userspaceFmt != "" {
			return errors.New("loaded zeltun.dll does not export zeltun_set_split_rules_ex; update zeltun.dll to use simultaneous Ghost Lane Direct and Direct Net rules")
		}
		if ghostLaneActive && ghostFmt != "" {
			return b.SetRules("blacklist", ghostLaneApps, true)
		}
		return b.SetRules(mode, userspaceApps, ghostLaneActive)
	}

	var (
		uPtr uintptr
		uBuf *byte
		gPtr uintptr
		gBuf *byte
	)
	if userspaceFmt != "" {
		uBuf, err = windows.BytePtrFromString(userspaceFmt)
		if err != nil {
			return err
		}
		uPtr = uintptr(unsafe.Pointer(uBuf))
	}
	if ghostFmt != "" {
		gBuf, err = windows.BytePtrFromString(ghostFmt)
		if err != nil {
			return err
		}
		gPtr = uintptr(unsafe.Pointer(gBuf))
	}

	for attempt := 0; attempt < 3; attempt++ {
		b.callMu.Lock()
		r, _, _ := b.procSetSplitRulesEx.Call(uintptr(modeByte), uPtr, gPtr)
		code := int32(r)
		if code == 0 {
			b.callMu.Unlock()
			runtime.KeepAlive(uBuf)
			runtime.KeepAlive(gBuf)
			return nil
		}
		if code == -5 && attempt < 2 {
			b.callMu.Unlock()
			time.Sleep(25 * time.Millisecond)
			continue
		}
		callErr := b.checkRet(r, "zeltun_set_split_rules_ex")
		b.callMu.Unlock()
		runtime.KeepAlive(uBuf)
		runtime.KeepAlive(gBuf)
		return callErr
	}

	return errors.New("zeltun_set_split_rules_ex failed after retries")
}

func (b *zeltunBridge) SetSocks(socksAddr string) error {
	sP, err := windows.BytePtrFromString(socksAddr)
	if err != nil {
		return err
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procSetSocks.Call(uintptr(unsafe.Pointer(sP)))
	runtime.KeepAlive(sP)
	return b.checkRet(r, "zeltun_set_socks")
}

func (b *zeltunBridge) UpdatePhysicalIf(ifIdx int, gw, lanIP string) error {
	if ifIdx < 0 {
		return fmt.Errorf("invalid physical interface index: %d", ifIdx)
	}
	gP, err := windows.BytePtrFromString(gw)
	if err != nil {
		return err
	}
	lP, err := windows.BytePtrFromString(lanIP)
	if err != nil {
		return err
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procUpdatePhysIf.Call(uintptr(uint32(ifIdx)), uintptr(unsafe.Pointer(gP)), uintptr(unsafe.Pointer(lP)))
	runtime.KeepAlive(gP)
	runtime.KeepAlive(lP)
	return b.checkRet(r, "zeltun_update_physical_if")
}

func (b *zeltunBridge) ClearBypassIPs() error {
	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procClearBypassIps.Call()
	return b.checkRet(r, "zeltun_clear_bypass_ips")
}

func (b *zeltunBridge) AddBypassIP(ip string) error {
	iP, err := windows.BytePtrFromString(ip)
	if err != nil {
		return err
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procAddBypassIp.Call(uintptr(unsafe.Pointer(iP)))
	runtime.KeepAlive(iP)
	return b.checkRet(r, "zeltun_add_bypass_ip")
}

func (b *zeltunBridge) Start(socksAddr string, physIfIndex uint32, ringMB int) error {
	sP, err := windows.BytePtrFromString(socksAddr)
	if err != nil {
		return err
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procStart.Call(uintptr(unsafe.Pointer(sP)), uintptr(physIfIndex), uintptr(clampRingMB(ringMB)))
	runtime.KeepAlive(sP)
	return b.checkRet(r, "zeltun_start")
}

func (b *zeltunBridge) GhostLaneAvailable() (int32, string, error) {
	b.callMu.Lock()
	defer b.callMu.Unlock()

	if !b.hasGhostLane {
		msg := "loaded zeltun.dll does not export Ghost Lane hooks"
		return -1, msg, errors.New(msg)
	}

	r, _, _ := b.procGhostLaneAvail.Call()
	code := int32(r)
	switch code {
	case 1:
		return 1, "Ghost Lane split-tunnel driver is available", nil
	case 0:
		return 0, "Ghost Lane split-tunnel driver device not found", nil
	case -1:
		msg := b.lastErrorLocked()
		if msg == "" {
			msg = "zeltun_ghost_lane_available probe failed"
		}
		return -1, msg, fmt.Errorf("zeltun_ghost_lane_available failed: %s", msg)
	default:
		msg := fmt.Sprintf("zeltun_ghost_lane_available returned unexpected code %d", code)
		return code, msg, errors.New(msg)
	}
}

func (b *zeltunBridge) StartGhostLane(socksAddr string, physIfIndex uint32, ringMB int, mode string, apps []string, flags uint32) error {
	if !b.hasGhostLane {
		return errors.New("loaded zeltun.dll does not export Ghost Lane hooks")
	}

	modeByte := zeltunSplitModeByte(mode)
	formatted, skipped, err := formatZeltunApps(modeByte, apps, modeByte == ZeltunModeExclude)
	if err != nil {
		return err
	}
	if len(skipped) > 0 {
		log.Printf("[Zeltun] Ignored %d invalid Ghost Lane Exclude rule(s): %s", len(skipped), strings.Join(skipped, ", "))
	}

	sP, err := windows.BytePtrFromString(socksAddr)
	if err != nil {
		return err
	}
	aP, err := windows.BytePtrFromString(formatted)
	if err != nil {
		return err
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procStartGhostLane.Call(
		uintptr(unsafe.Pointer(sP)),
		uintptr(physIfIndex),
		uintptr(clampRingMB(ringMB)),
		uintptr(modeByte),
		uintptr(unsafe.Pointer(aP)),
		uintptr(flags),
	)
	runtime.KeepAlive(sP)
	runtime.KeepAlive(aP)
	return b.checkRet(r, "zeltun_start_ghost_lane")
}

// StartGhostLaneArmed starts Ghost Lane with mode=0 and apps=NULL so rules staged via SetSplitRulesEx apply cleanly.
func (b *zeltunBridge) StartGhostLaneArmed(socksAddr string, physIfIndex uint32, ringMB int, flags uint32) error {
	if !b.hasGhostLane {
		return errors.New("loaded zeltun.dll does not export Ghost Lane hooks")
	}

	sP, err := windows.BytePtrFromString(socksAddr)
	if err != nil {
		return err
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procStartGhostLane.Call(
		uintptr(unsafe.Pointer(sP)),
		uintptr(physIfIndex),
		uintptr(clampRingMB(ringMB)),
		0,
		0,
		uintptr(flags),
	)
	runtime.KeepAlive(sP)
	return b.checkRet(r, "zeltun_start_ghost_lane")
}

func (b *zeltunBridge) RecoverGhostLane() error {
	b.callMu.Lock()
	defer b.callMu.Unlock()

	if !b.hasGhostLane {
		return errors.New("loaded zeltun.dll does not export Ghost Lane hooks")
	}
	r, _, _ := b.procRecoverGhostLane.Call()
	return b.checkRet(r, "zeltun_recover_ghost_lane")
}

func (b *zeltunBridge) Stop() error {
	b.callMu.Lock()
	defer b.callMu.Unlock()

	r, _, _ := b.procStop.Call()
	return b.checkRet(r, "zeltun_stop")
}

func (b *zeltunBridge) GetStatsEx() (ZeltunStats, error) {
	b.callMu.Lock()
	defer b.callMu.Unlock()

	st := ZeltunStats{
		StructSize: uint32(unsafe.Sizeof(ZeltunStats{})),
	}
	r, _, _ := b.procGetStatsEx.Call(uintptr(unsafe.Pointer(&st)))
	runtime.KeepAlive(&st)
	if err := b.checkRet(r, "zeltun_get_stats_ex"); err != nil {
		return ZeltunStats{}, err
	}
	return st, nil
}

func (b *zeltunBridge) CleanupStale(adapterName, tunGW string) {
	nP, err := windows.BytePtrFromString(adapterName)
	if err != nil {
		return
	}
	gP, err := windows.BytePtrFromString(tunGW)
	if err != nil {
		return
	}

	b.callMu.Lock()
	defer b.callMu.Unlock()

	_, _, _ = b.procCleanupStale.Call(uintptr(unsafe.Pointer(nP)), uintptr(unsafe.Pointer(gP)))
	runtime.KeepAlive(nP)
	runtime.KeepAlive(gP)
}

