package plugins

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	spdrpHardwareID   uint32 = 1
	difRemove         uint32 = 5
	difPropertyChange uint32 = 0x12
	difRegisterDev    uint32 = 0x19
	dicsEnable        uint32 = 1
	dicsDisable       uint32 = 2
	dicsFlagGlobal    uint32 = 1
	suoiForceDelete   uint32 = 1

	driverClassGUIDStr = "57465043-616c-6c6f-7574-5f636c617373"
)

var (
	// Class GUID from signed split-tunnel INF: {57465043-616c-6c6f-7574-5f636c617373} ("WFPcallout_class")
	ghostLaneDeviceClassGUID = windows.GUID{
		Data1: 0x57465043,
		Data2: 0x616c,
		Data3: 0x6c6f,
		Data4: [8]byte{0x75, 0x74, 0x5f, 0x63, 0x6c, 0x61, 0x73, 0x73},
	}

	modSetupAPI                           = windows.NewLazySystemDLL("setupapi.dll")
	procSetupDiGetClassDevsW              = modSetupAPI.NewProc("SetupDiGetClassDevsW")
	procSetupDiCreateDeviceInfoList       = modSetupAPI.NewProc("SetupDiCreateDeviceInfoList")
	procSetupDiCreateDeviceInfoW          = modSetupAPI.NewProc("SetupDiCreateDeviceInfoW")
	procSetupDiEnumDeviceInfo             = modSetupAPI.NewProc("SetupDiEnumDeviceInfo")
	procSetupDiGetDeviceRegistryPropertyW = modSetupAPI.NewProc("SetupDiGetDeviceRegistryPropertyW")
	procSetupDiSetDeviceRegistryPropertyW = modSetupAPI.NewProc("SetupDiSetDeviceRegistryPropertyW")
	procSetupDiSetClassInstallParamsW     = modSetupAPI.NewProc("SetupDiSetClassInstallParamsW")
	procSetupDiCallClassInstaller         = modSetupAPI.NewProc("SetupDiCallClassInstaller")
	procSetupDiDestroyDeviceInfoList      = modSetupAPI.NewProc("SetupDiDestroyDeviceInfoList")
	procSetupUninstallOEMInfW             = modSetupAPI.NewProc("SetupUninstallOEMInfW")

	modNewDev                          = windows.NewLazySystemDLL("newdev.dll")
	procUpdateDriverForPlugAndPlayDevs = modNewDev.NewProc("UpdateDriverForPlugAndPlayDevicesW")
)

type spDevinfoData struct {
	cbSize    uint32
	classGuid windows.GUID
	devInst   uint32
	reserved  uintptr
}

func newSPDevinfoData() spDevinfoData {
	return spDevinfoData{cbSize: uint32(unsafe.Sizeof(spDevinfoData{}))}
}

type spClassInstallHeader struct {
	cbSize          uint32
	installFunction uint32
}

type spPropChangeParams struct {
	classInstallHeader spClassInstallHeader
	stateChange        uint32
	scope              uint32
	hwProfile          uint32
}

func decodeUTF16LE(raw []byte) string {
	if len(raw) < 2 {
		return ""
	}
	u16 := make([]uint16, len(raw)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

func decodeUTF16MultiSZ(raw []byte) []string {
	decoded := decodeUTF16LE(raw)
	if decoded == "" {
		return nil
	}
	parts := strings.Split(decoded, "\x00")
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func encodeUTF16MultiSZ(values ...string) []byte {
	var combined strings.Builder
	for _, v := range values {
		if v != "" {
			combined.WriteString(v)
			combined.WriteByte(0)
		}
	}
	combined.WriteByte(0)
	u16 := utf16.Encode([]rune(combined.String()))
	buf := make([]byte, len(u16)*2)
	for i, w := range u16 {
		binary.LittleEndian.PutUint16(buf[i*2:i*2+2], w)
	}
	return buf
}

func readDeviceHardwareIDs(list uintptr, info *spDevinfoData) ([]string, bool, error) {
	var propType, needed uint32
	r1, _, propErr := procSetupDiGetDeviceRegistryPropertyW.Call(
		list,
		uintptr(unsafe.Pointer(info)),
		uintptr(spdrpHardwareID),
		uintptr(unsafe.Pointer(&propType)),
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
	)
	if r1 == 0 {
		if errors.Is(propErr, windows.ERROR_INVALID_DATA) {
			return nil, false, nil
		}
		if !errors.Is(propErr, windows.ERROR_INSUFFICIENT_BUFFER) {
			return nil, false, fmt.Errorf("SetupDiGetDeviceRegistryPropertyW(size) failed: %w", propErr)
		}
	}
	if needed == 0 {
		return nil, false, nil
	}

	buf := make([]byte, needed)
	r2, _, propErr2 := procSetupDiGetDeviceRegistryPropertyW.Call(
		list,
		uintptr(unsafe.Pointer(info)),
		uintptr(spdrpHardwareID),
		uintptr(unsafe.Pointer(&propType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed),
		uintptr(unsafe.Pointer(&needed)),
	)
	if r2 == 0 {
		return nil, false, fmt.Errorf("SetupDiGetDeviceRegistryPropertyW(read) failed: %w", propErr2)
	}
	return decodeUTF16MultiSZ(buf), true, nil
}

func setupDiEnumerateMatchingRootDevices(fn func(list uintptr, info *spDevinfoData) error) (int, error) {
	guid := ghostLaneDeviceClassGUID
	rootPtr, err := windows.UTF16PtrFromString("ROOT")
	if err != nil {
		return 0, err
	}
	list, _, callErr := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&guid)),
		uintptr(unsafe.Pointer(rootPtr)),
		0,
		0,
	)
	if list == uintptr(windows.InvalidHandle) {
		return 0, fmt.Errorf("SetupDiGetClassDevsW failed: %w", callErr)
	}
	defer procSetupDiDestroyDeviceInfoList.Call(list)

	count := 0
	for index := uint32(0); ; index++ {
		info := newSPDevinfoData()
		r1, _, enumErr := procSetupDiEnumDeviceInfo.Call(list, uintptr(index), uintptr(unsafe.Pointer(&info)))
		if r1 == 0 {
			if errors.Is(enumErr, windows.ERROR_NO_MORE_ITEMS) {
				return count, nil
			}
			return count, fmt.Errorf("SetupDiEnumDeviceInfo failed: %w", enumErr)
		}

		ids, ok, readErr := readDeviceHardwareIDs(list, &info)
		if readErr != nil {
			return count, readErr
		}
		if !ok {
			continue
		}

		matched := false
		for _, id := range ids {
			if strings.EqualFold(id, driverHardwareID) {
				matched = true
				break
			}
		}
		if matched {
			count++
			if fn != nil {
				if cbErr := fn(list, &info); cbErr != nil {
					return count, cbErr
				}
			}
		}
	}
}

func bindGhostLaneDriverINF(infPath string) (bool, error) {
	hwPtr, err := windows.UTF16PtrFromString(driverHardwareID)
	if err != nil {
		return false, err
	}
	infPtr, err := windows.UTF16PtrFromString(infPath)
	if err != nil {
		return false, err
	}
	var rebootRequired int32
	r1, _, callErr := procUpdateDriverForPlugAndPlayDevs.Call(
		0,
		uintptr(unsafe.Pointer(hwPtr)),
		uintptr(unsafe.Pointer(infPtr)),
		0,
		uintptr(unsafe.Pointer(&rebootRequired)),
	)
	if r1 == 0 {
		return false, fmt.Errorf("UpdateDriverForPlugAndPlayDevicesW failed: %w", callErr)
	}
	return rebootRequired != 0, nil
}

func setGhostLaneRootDevicesState(stateChange uint32) (int, error) {
	return setupDiEnumerateMatchingRootDevices(func(list uintptr, info *spDevinfoData) error {
		params := spPropChangeParams{
			classInstallHeader: spClassInstallHeader{
				cbSize:          uint32(unsafe.Sizeof(spClassInstallHeader{})),
				installFunction: difPropertyChange,
			},
			stateChange: stateChange,
			scope:       dicsFlagGlobal,
		}
		r1, _, setErr := procSetupDiSetClassInstallParamsW.Call(
			list,
			uintptr(unsafe.Pointer(info)),
			uintptr(unsafe.Pointer(&params)),
			uintptr(unsafe.Sizeof(params)),
		)
		if r1 == 0 {
			return fmt.Errorf("SetupDiSetClassInstallParamsW failed: %w", setErr)
		}
		r2, _, callErr := procSetupDiCallClassInstaller.Call(
			uintptr(difPropertyChange),
			list,
			uintptr(unsafe.Pointer(info)),
		)
		if r2 == 0 {
			return fmt.Errorf("SetupDiCallClassInstaller(PROPERTYCHANGE) failed: %w", callErr)
		}
		return nil
	})
}

func removeGhostLaneRootDevices() (int, error) {
	return setupDiEnumerateMatchingRootDevices(func(list uintptr, info *spDevinfoData) error {
		r1, _, callErr := procSetupDiCallClassInstaller.Call(
			uintptr(difRemove),
			list,
			uintptr(unsafe.Pointer(info)),
		)
		if r1 == 0 {
			return fmt.Errorf("SetupDiCallClassInstaller(REMOVE) failed: %w", callErr)
		}
		return nil
	})
}

func installRootPnPDeviceAndBind(infPath string) (bool, error) {
	count, err := setupDiEnumerateMatchingRootDevices(nil)
	if err != nil {
		return false, err
	}
	if count > 1 {
		return false, fmt.Errorf("multiple matching Ghost Lane root devices (%d) exist", count)
	}
	if count == 1 {
		return bindGhostLaneDriverINF(infPath)
	}

	guid := ghostLaneDeviceClassGUID
	list, _, callErr := procSetupDiCreateDeviceInfoList.Call(uintptr(unsafe.Pointer(&guid)), 0)
	if list == uintptr(windows.InvalidHandle) {
		return false, fmt.Errorf("SetupDiCreateDeviceInfoList failed: %w", callErr)
	}
	defer procSetupDiDestroyDeviceInfoList.Call(list)

	info := newSPDevinfoData()
	instPtr, err := windows.UTF16PtrFromString(driverInstanceID)
	if err != nil {
		return false, err
	}
	descPtr, err := windows.UTF16PtrFromString("Ghost Lane Split Tunnel Device")
	if err != nil {
		return false, err
	}
	r1, _, createErr := procSetupDiCreateDeviceInfoW.Call(
		list,
		uintptr(unsafe.Pointer(instPtr)),
		uintptr(unsafe.Pointer(&guid)),
		uintptr(unsafe.Pointer(descPtr)),
		0,
		0,
		uintptr(unsafe.Pointer(&info)),
	)
	if r1 == 0 {
		return false, fmt.Errorf("SetupDiCreateDeviceInfoW failed: %w", createErr)
	}

	hwBytes := encodeUTF16MultiSZ(driverHardwareID)
	r2, _, setErr := procSetupDiSetDeviceRegistryPropertyW.Call(
		list,
		uintptr(unsafe.Pointer(&info)),
		uintptr(spdrpHardwareID),
		uintptr(unsafe.Pointer(&hwBytes[0])),
		uintptr(len(hwBytes)),
	)
	if r2 == 0 {
		return false, fmt.Errorf("SetupDiSetDeviceRegistryPropertyW failed: %w", setErr)
	}

	r3, _, regErr := procSetupDiCallClassInstaller.Call(
		uintptr(difRegisterDev),
		list,
		uintptr(unsafe.Pointer(&info)),
	)
	if r3 == 0 {
		return false, fmt.Errorf("SetupDiCallClassInstaller(REGISTERDEVICE) failed: %w", regErr)
	}

	restart, bindErr := bindGhostLaneDriverINF(infPath)
	if bindErr != nil {
		_, _, _ = procSetupDiCallClassInstaller.Call(
			uintptr(difRemove),
			list,
			uintptr(unsafe.Pointer(&info)),
		)
		return false, bindErr
	}
	return restart, nil
}

func matchesGhostLaneInfText(lowerText string) bool {
	if !strings.Contains(lowerText, driverFileBase) {
		return false
	}
	return strings.Contains(lowerText, driverClassGUIDStr) ||
		strings.Contains(lowerText, strings.ToLower(driverHardwareID))
}

func textMatchesDriverINF(data []byte) bool {
	if matchesGhostLaneInfText(strings.ToLower(string(data))) {
		return true
	}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return matchesGhostLaneInfText(strings.ToLower(decodeUTF16LE(data[2:])))
	}
	// Detect BOM-less UTF-16LE INF files where NUL high bytes appear frequently.
	if len(data) >= 4 && data[1] == 0 && data[3] == 0 {
		return matchesGhostLaneInfText(strings.ToLower(decodeUTF16LE(data)))
	}
	return false
}

func uninstallMatchingOEMInfFiles() error {
	matches, err := filepath.Glob(filepath.Join(windowsSystemRoot(), "INF", "oem*.inf"))
	if err != nil {
		return err
	}
	var errs []error
	for _, infPath := range matches {
		data, rErr := readFileSmall(infPath)
		if rErr != nil || !textMatchesDriverINF(data) {
			continue
		}
		namePtr, pErr := windows.UTF16PtrFromString(filepath.Base(infPath))
		if pErr != nil {
			continue
		}
		r1, _, callErr := procSetupUninstallOEMInfW.Call(uintptr(unsafe.Pointer(namePtr)), uintptr(suoiForceDelete), 0)
		if r1 == 0 {
			errs = append(errs, fmt.Errorf("SetupUninstallOEMInfW(%s) failed: %w", filepath.Base(infPath), callErr))
		}
	}
	return errors.Join(errs...)
}

