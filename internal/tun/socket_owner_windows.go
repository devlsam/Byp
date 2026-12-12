package tun

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modiphlpapi             = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = modiphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtendedUdpTable = modiphlpapi.NewProc("GetExtendedUdpTable")

	modkernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	procQueryFullProcessImageNameW = modkernel32.NewProc("QueryFullProcessImageNameW")
)

const (
	tcpTableOwnerPidAll = 5
	udpTableOwnerPid    = 1
	afInet              = 2  // AF_INET
	afInet6             = 23 // AF_INET6

	tcpStateClosed    = 1
	tcpStateTimeWait  = 11
	tcpStateDeleteTCB = 12

	maxPooledTableBytes = 1 << 20 // 1 MiB
	maxProcCacheEntries = 2048
)

type cachedProcess struct {
	path      string
	name      string
	expiresAt int64
}

type cachedPortEntry struct {
	exeName   string
	exePath   string
	pid       uint32
	expiresAt int64
}

var (
	procCache sync.Map // map[uint32]cachedProcess

	portCacheMu       sync.RWMutex
	portCache         = make(map[uint32]cachedPortEntry, 2048)
	tcpPortTable      = make(map[uint16]uint32, 2048)
	udpPortTable      = make(map[uint16]uint32, 1024)
	lastTCPTableFetch int64
	lastUDPTableFetch int64
	tableRefreshMu    sync.Mutex

	tableBufPool = sync.Pool{
		New: func() any {
			b := make([]byte, 131072) // 128 KiB initial capacity to avoid a 2nd syscall
			return &b
		},
	}

	pathBufPool = sync.Pool{
		New: func() any {
			b := make([]uint16, windows.MAX_PATH*2)
			return &b
		},
	}
)

func putTableBuf(bufPtr *[]byte) {
	if bufPtr != nil && cap(*bufPtr) <= maxPooledTableBytes {
		tableBufPool.Put(bufPtr)
	}
}

func getProcessImage(pid uint32) (string, string) {
	if pid == 0 || pid == 4 {
		return "System", "System"
	}

	nowNano := time.Now().UnixNano()
	if val, ok := procCache.Load(pid); ok {
		cp := val.(cachedProcess)
		if nowNano < cp.expiresAt {
			return cp.path, cp.name
		}
		procCache.Delete(pid)
	}

	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		storeProcCache(pid, cachedProcess{expiresAt: nowNano + int64(30*time.Second)})
		return "", ""
	}
	defer windows.CloseHandle(handle)

	bufPtr := pathBufPool.Get().(*[]uint16)
	defer pathBufPool.Put(bufPtr)
	buf := *bufPtr

	size := uint32(len(buf))
	r1, _, _ := procQueryFullProcessImageNameW.Call(
		uintptr(handle),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r1 == 0 {
		storeProcCache(pid, cachedProcess{expiresAt: nowNano + int64(30*time.Second)})
		return "", ""
	}

	fullPath := windows.UTF16ToString(buf[:size])
	baseName := filepath.Base(fullPath)
	storeProcCache(pid, cachedProcess{
		path:      fullPath,
		name:      baseName,
		expiresAt: nowNano + int64(60*time.Second),
	})
	return fullPath, baseName
}

func storeProcCache(pid uint32, entry cachedProcess) {
	nowNano := time.Now().UnixNano()
	count := 0
	procCache.Range(func(k, v any) bool {
		count++
		if cp, ok := v.(cachedProcess); ok && nowNano >= cp.expiresAt {
			procCache.Delete(k)
			count--
		}
		return count < maxProcCacheEntries
	})
	if count >= maxProcCacheEntries {
		procCache.Clear()
	}
	procCache.Store(pid, entry)
}

// querySocketTable fetches the Windows TCP or UDP table with bOrder = 0 (no kernel sorting overhead).
func querySocketTable(proc *windows.LazyProc, family uintptr, tableClass uintptr) (*[]byte, uint32) {
	bufPtr := tableBufPool.Get().(*[]byte)
	var r1 uintptr
	var size uint32

	for attempt := 0; attempt < 3; attempt++ {
		size = uint32(cap(*bufPtr))
		buf := (*bufPtr)[:size]
		r1, _, _ = proc.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&size)),
			0, // bOrder = false
			family,
			tableClass,
			0,
		)
		if r1 != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || size == 0 {
			break
		}
		nextCap := int(size) + 16384
		*bufPtr = make([]byte, nextCap)
	}

	if r1 != 0 || size < 4 {
		putTableBuf(bufPtr)
		return nil, 0
	}
	return bufPtr, size
}

// ClearPortCache flushes cached process and port tables.
func ClearPortCache() {
	procCache.Clear()
	portCacheMu.Lock()
	portCache = make(map[uint32]cachedPortEntry, 2048)
	tcpPortTable = make(map[uint16]uint32, 2048)
	udpPortTable = make(map[uint16]uint32, 1024)
	lastTCPTableFetch = 0
	lastUDPTableFetch = 0
	portCacheMu.Unlock()
}

type socketRowSpec struct {
	family    uintptr
	rowSize   int
	stateOff  int // < 0 means no state filter
	portOff   int
	pidOff    int
	overwrite bool
}

func scanSocketTable(
	proc *windows.LazyProc,
	tableClass uintptr,
	specs []socketRowSpec,
	initCap int,
) (map[uint16]uint32, bool) {
	newTable := make(map[uint16]uint32, initCap)
	anySuccess := false

	for _, spec := range specs {
		bufPtr, size := querySocketTable(proc, spec.family, tableClass)
		if bufPtr == nil {
			continue
		}
		anySuccess = true
		buf := (*bufPtr)[:size]
		numEntries := binary.LittleEndian.Uint32(buf[0:4])
		offset := 4
		for i := uint32(0); i < numEntries && offset+spec.rowSize <= len(buf); i++ {
			row := buf[offset : offset+spec.rowSize]
			active := true
			if spec.stateOff >= 0 {
				state := binary.LittleEndian.Uint32(row[spec.stateOff : spec.stateOff+4])
				active = state != tcpStateClosed && state != tcpStateTimeWait && state != tcpStateDeleteTCB
			}
			if active {
				localPort := binary.BigEndian.Uint16(row[spec.portOff : spec.portOff+2])
				pid := binary.LittleEndian.Uint32(row[spec.pidOff : spec.pidOff+4])
				if localPort > 0 && pid > 0 {
					if spec.overwrite {
						newTable[localPort] = pid
					} else if _, exists := newTable[localPort]; !exists {
						newTable[localPort] = pid
					}
				}
			}
			offset += spec.rowSize
		}
		putTableBuf(bufPtr)
	}

	return newTable, anySuccess
}

func buildTCPTableSnapshot() (map[uint16]uint32, bool) {
	return scanSocketTable(procGetExtendedTcpTable, tcpTableOwnerPidAll, []socketRowSpec{
		{family: afInet, rowSize: 24, stateOff: 0, portOff: 8, pidOff: 20, overwrite: true},
		{family: afInet6, rowSize: 56, stateOff: 48, portOff: 20, pidOff: 52, overwrite: false},
	}, 2048)
}

func buildUDPTableSnapshot() (map[uint16]uint32, bool) {
	return scanSocketTable(procGetExtendedUdpTable, udpTableOwnerPid, []socketRowSpec{
		{family: afInet, rowSize: 12, stateOff: -1, portOff: 4, pidOff: 8, overwrite: true},
		{family: afInet6, rowSize: 28, stateOff: -1, portOff: 20, pidOff: 24, overwrite: false},
	}, 1024)
}

func lookupSocketPID(isUDP bool, port uint16) uint32 {
	portCacheMu.RLock()
	defer portCacheMu.RUnlock()
	if isUDP {
		return udpPortTable[port]
	}
	return tcpPortTable[port]
}

func lookupOrRefreshSocketPID(isUDP bool, port uint16, minInterval time.Duration) uint32 {
	if pid := lookupSocketPID(isUDP, port); pid != 0 {
		return pid
	}

	tableRefreshMu.Lock()
	defer tableRefreshMu.Unlock()

	if pid := lookupSocketPID(isUDP, port); pid != 0 {
		return pid
	}

	portCacheMu.RLock()
	lastFetch := lastTCPTableFetch
	if isUDP {
		lastFetch = lastUDPTableFetch
	}
	portCacheMu.RUnlock()

	now := time.Now().UnixNano()
	if now-lastFetch < int64(minInterval) {
		return lookupSocketPID(isUDP, port)
	}

	var (
		newTable map[uint16]uint32
		ok       bool
	)
	if isUDP {
		newTable, ok = buildUDPTableSnapshot()
	} else {
		newTable, ok = buildTCPTableSnapshot()
	}
	if !ok {
		return lookupSocketPID(isUDP, port)
	}

	fetchedAt := time.Now().UnixNano()
	portCacheMu.Lock()
	if isUDP {
		udpPortTable = newTable
		lastUDPTableFetch = fetchedAt
		pid := udpPortTable[port]
		portCacheMu.Unlock()
		return pid
	}
	tcpPortTable = newTable
	lastTCPTableFetch = fetchedAt
	pid := tcpPortTable[port]
	portCacheMu.Unlock()
	return pid
}

func ResolveProcessByPort(network string, srcPort uint16) (exeName string, exePath string, pid uint32) {
	if srcPort == 0 {
		return "", "", 0
	}

	isUDP := strings.Contains(strings.ToLower(network), "udp")
	var isUDPBit uint32
	if isUDP {
		isUDPBit = 1
	}
	cacheKey := (isUDPBit << 16) | uint32(srcPort)
	now := time.Now().UnixNano()

	portCacheMu.RLock()
	entry, found := portCache[cacheKey]
	if found && now < entry.expiresAt {
		portCacheMu.RUnlock()
		return entry.exeName, entry.exePath, entry.pid
	}
	portCacheMu.RUnlock()

	cachedPID := lookupOrRefreshSocketPID(isUDP, srcPort, 25*time.Millisecond)
	if cachedPID == 0 {
		time.Sleep(5 * time.Millisecond)
		cachedPID = lookupOrRefreshSocketPID(isUDP, srcPort, 10*time.Millisecond)
	}

	now = time.Now().UnixNano()
	if cachedPID == 0 {
		portCacheMu.Lock()
		portCache[cacheKey] = cachedPortEntry{
			expiresAt: now + int64(300*time.Millisecond),
		}
		portCacheMu.Unlock()
		return "", "", 0
	}

	exePath, exeName = getProcessImage(cachedPID)

	portCacheMu.Lock()
	if len(portCache) > 4096 {
		for k, v := range portCache {
			if now >= v.expiresAt {
				delete(portCache, k)
			}
		}
	}
	portCache[cacheKey] = cachedPortEntry{
		exeName:   exeName,
		exePath:   exePath,
		pid:       cachedPID,
		expiresAt: now + int64(3*time.Second),
	}
	portCacheMu.Unlock()

	return exeName, exePath, cachedPID
}
