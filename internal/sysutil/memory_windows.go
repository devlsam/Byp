package sysutil

import (
	"fmt"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const processSetQuota = 0x0100

var (
	modkernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procSetProcessWorkingSetSize = modkernel32.NewProc("SetProcessWorkingSetSize")
	trimInFlight                 atomic.Bool
)

// WalkProcesses iterates over all running Windows processes via CreateToolhelp32Snapshot.
// Returning false from fn stops the enumeration early.
func WalkProcesses(fn func(windows.ProcessEntry32) bool) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return fmt.Errorf("failed to create process snapshot: %w", err)
	}
	defer windows.CloseHandle(snapshot)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := windows.Process32First(snapshot, &entry); err != nil {
		return fmt.Errorf("failed to enumerate first process: %w", err)
	}

	for {
		if !fn(entry) {
			break
		}
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			break
		}
	}
	return nil
}

// TrimGoMemory releases unmapped Go heap pages back to the OS and trims only the Go process
// without disturbing WebView2 GPU/renderer caches while the UI window remains open.
func TrimGoMemory() {
	debug.FreeOSMemory()
	trimHandle(windows.CurrentProcess())
}

// TrimProcessMemory instructs the Windows kernel to immediately flush unused physical
// RAM pages out of physical memory for both the main process and all descendant WebView2 processes.
func TrimProcessMemory() {
	if !trimInFlight.CompareAndSwap(false, true) {
		return
	}
	defer trimInFlight.Store(false)

	// 1. Release Go heap and trim current process working set.
	TrimGoMemory()

	// 2. Build parent -> children graph so both direct browser children and grandchild
	// renderer/GPU/utility msedgewebview2.exe processes are discovered safely.
	type procNode struct {
		pid uint32
		exe string
	}
	childrenByParent := make(map[uint32][]procNode)
	_ = WalkProcesses(func(entry windows.ProcessEntry32) bool {
		childrenByParent[entry.ParentProcessID] = append(childrenByParent[entry.ParentProcessID], procNode{
			pid: entry.ProcessID,
			exe: windows.UTF16ToString(entry.ExeFile[:]),
		})
		return true
	})

	currentPID := windows.GetCurrentProcessId()
	queue := []uint32{currentPID}
	visited := map[uint32]bool{currentPID: true}

	for len(queue) > 0 {
		parentPID := queue[0]
		queue = queue[1:]

		for _, child := range childrenByParent[parentPID] {
			if child.pid == 0 || visited[child.pid] {
				continue
			}
			visited[child.pid] = true
			queue = append(queue, child.pid)

			if strings.EqualFold(child.exe, "msedgewebview2.exe") {
				hChild, err := windows.OpenProcess(processSetQuota|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, child.pid)
				if err == nil {
					trimHandle(hChild)
					_ = windows.CloseHandle(hChild)
				}
			}
		}
	}
}

func trimHandle(h windows.Handle) {
	// (SIZE_T)-1 temporarily trims the working set of the process to zero,
	// swapping out non-active pages to minimize RAM usage to the absolute lowest footprint.
	_, _, _ = procSetProcessWorkingSetSize.Call(uintptr(h), ^uintptr(0), ^uintptr(0))
}
