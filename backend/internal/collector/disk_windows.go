//go:build windows

package collector

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32                        = syscall.NewLazyDLL("kernel32.dll")
	findFirstVolumeProc             = kernel32.NewProc("FindFirstVolumeW")
	findNextVolumeProc              = kernel32.NewProc("FindNextVolumeW")
	findVolumeCloseProc             = kernel32.NewProc("FindVolumeClose")
	getVolumePathNamesForVolumeProc = kernel32.NewProc("GetVolumePathNamesForVolumeNameW")
	getDiskSpaceInformationWProc    = kernel32.NewProc("GetDiskSpaceInformationW")
	getVolumeInformationWProc       = kernel32.NewProc("GetVolumeInformationW")
	errNoMoreWindowsVolumes         = syscall.Errno(18) // ERROR_NO_MORE_FILES
)

const maxWindowsVolumePathChars = 261

type windowsVolumeAPI interface {
	FindFirstVolume() (uintptr, string, error)
	FindNextVolume(uintptr) (string, error)
	CloseVolumeFind(uintptr) error
	VolumePathNames(string) ([]string, error)
	DiskSpaceInformation(string) (*windowsDiskSpaceInfo, error)
	Filesystem(string) (string, error)
}

type nativeWindowsVolumeAPI struct{}

type windowsDiskSpaceInfo struct {
	ActualTotalAllocationUnits        uint64
	ActualAvailableAllocationUnits    uint64
	ActualPoolUnavailableUnits        uint64
	CallerTotalAllocationUnits        uint64
	CallerAvailableAllocationUnits    uint64
	CallerPoolUnavailableUnits        uint64
	UsedAllocationUnits               uint64
	TotalReservedAllocationUnits      uint64
	VolumeStorageReserveUnits         uint64
	AvailableCommittedAllocationUnits uint64
	PoolAvailableAllocationUnits      uint64
	SectorsPerAllocationUnit          uint32
	BytesPerSector                    uint32
}

type windowsDiskProvider struct {
	api windowsVolumeAPI
}

type discoveredWindowsVolume struct {
	identity      string
	volumePath    string
	mountPaths    []string
	mountPathsErr error
}

func newPlatformDiskProvider() diskProvider {
	return windowsDiskProvider{api: nativeWindowsVolumeAPI{}}
}

func (p windowsDiskProvider) nativeAPI() windowsVolumeAPI {
	if p.api != nil {
		return p.api
	}
	return nativeWindowsVolumeAPI{}
}

func (p windowsDiskProvider) PartitionsWithContext(ctx context.Context, _ bool) (partitions []diskPartitionStat, returnErr error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	api := p.nativeAPI()
	handle, volumePath, err := api.FindFirstVolume()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, windowsCallError("FindFirstVolumeW", err)
	}
	defer func() {
		if err := api.CloseVolumeFind(handle); err != nil {
			returnErr = errors.Join(returnErr, windowsCallError("FindVolumeClose", err))
		}
	}()

	byIdentity := make(map[string]*discoveredWindowsVolume)
	var enumerationErr error
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		identity := strings.ToUpper(strings.TrimSpace(volumePath))
		if identity == "" {
			enumerationErr = errors.Join(enumerationErr, errors.New("volume identity is unavailable"))
		} else {
			volume := byIdentity[identity]
			if volume == nil {
				volume = &discoveredWindowsVolume{identity: identity, volumePath: volumePath}
				byIdentity[identity] = volume
			}
			paths, pathErr := api.VolumePathNames(volumePath)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if pathErr != nil {
				volume.mountPathsErr = errors.Join(volume.mountPathsErr, windowsCallError("GetVolumePathNamesForVolumeNameW", pathErr))
			} else {
				volume.mountPaths = append(volume.mountPaths, paths...)
			}
		}

		next, nextErr := api.FindNextVolume(handle)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(nextErr, errNoMoreWindowsVolumes) {
			break
		}
		if nextErr != nil {
			enumerationErr = errors.Join(enumerationErr, windowsCallError("FindNextVolumeW", nextErr))
			break
		}
		volumePath = next
	}

	identities := make([]string, 0, len(byIdentity))
	for identity := range byIdentity {
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	partitions = make([]diskPartitionStat, 0, len(identities))
	for _, identity := range identities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		volume := byIdentity[identity]
		mountpoint := preferredWindowsMountPath(volume.mountPaths)
		usagePath := mountpoint
		device := mountpoint
		if usagePath == "" {
			// The GUID path is used only for native queries; it is not returned in
			// the metrics model when the volume has no mount path.
			usagePath = volume.volumePath
			device = "Unmounted volume"
		} else if isWindowsDriveRoot(mountpoint) {
			device = mountpoint[:2]
		} else {
			device = strings.TrimRight(mountpoint, `\`)
		}

		filesystem, filesystemErr := api.Filesystem(usagePath)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if filesystemErr != nil {
			filesystemErr = windowsCallError("GetVolumeInformationW", filesystemErr)
		} else if strings.TrimSpace(filesystem) == "" {
			filesystemErr = errors.New("filesystem information is unavailable")
		}
		partitions = append(partitions, diskPartitionStat{
			Device: device, Mountpoint: mountpoint, Fstype: filesystem, UsagePath: usagePath,
			MountPathsError: volume.mountPathsErr, FilesystemError: filesystemErr,
		})
	}
	return partitions, enumerationErr
}

func (p windowsDiskProvider) UsageWithContext(ctx context.Context, path string) (*diskUsageStat, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := p.nativeAPI().DiskSpaceInformation(path)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, windowsCallError("GetDiskSpaceInformationW", err)
	}
	return normalizeWindowsDiskSpaceInfo(info)
}

func (windowsDiskProvider) IOCountersWithContext(ctx context.Context, _ ...string) (map[string]diskIOCounter, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// This read-only provider intentionally does not enable Windows disk
	// performance counters, which would require the registry side effect.
	return nil, nil
}

func preferredWindowsMountPath(paths []string) string {
	unique := make(map[string]string, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		key := strings.ToUpper(path)
		if _, exists := unique[key]; !exists {
			unique[key] = path
		}
	}
	ordered := make([]string, 0, len(unique))
	for _, path := range unique {
		ordered = append(ordered, path)
	}
	sort.Slice(ordered, func(i, j int) bool {
		iDrive, jDrive := isWindowsDriveRoot(ordered[i]), isWindowsDriveRoot(ordered[j])
		if iDrive != jDrive {
			return iDrive
		}
		return strings.ToUpper(ordered[i]) < strings.ToUpper(ordered[j])
	})
	if len(ordered) == 0 {
		return ""
	}
	return ordered[0]
}

func isWindowsDriveRoot(path string) bool {
	if len(path) != 3 || path[1] != ':' || path[2] != '\\' {
		return false
	}
	return (path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')
}

func (nativeWindowsVolumeAPI) FindFirstVolume() (uintptr, string, error) {
	buffer := make([]uint16, maxWindowsVolumePathChars)
	handle, _, callErr := findFirstVolumeProc.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if handle == ^uintptr(0) {
		return 0, "", callErr
	}
	return handle, syscall.UTF16ToString(buffer), nil
}

func (nativeWindowsVolumeAPI) FindNextVolume(handle uintptr) (string, error) {
	buffer := make([]uint16, maxWindowsVolumePathChars)
	result, _, callErr := findNextVolumeProc.Call(handle, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if result == 0 {
		return "", callErr
	}
	return syscall.UTF16ToString(buffer), nil
}

func (nativeWindowsVolumeAPI) CloseVolumeFind(handle uintptr) error {
	result, _, callErr := findVolumeCloseProc.Call(handle)
	if result == 0 {
		return callErr
	}
	return nil
}

func (nativeWindowsVolumeAPI) VolumePathNames(volumePath string) ([]string, error) {
	volumeRoot, err := syscall.UTF16PtrFromString(volumePath)
	if err != nil {
		return nil, err
	}
	var required uint32
	result, _, callErr := getVolumePathNamesForVolumeProc.Call(
		uintptr(unsafe.Pointer(volumeRoot)), 0, 0, uintptr(unsafe.Pointer(&required)),
	)
	if result != 0 {
		return nil, nil
	}
	if errno, ok := callErr.(syscall.Errno); !ok || errno != syscall.Errno(234) {
		return nil, callErr
	}
	if required == 0 {
		return nil, nil
	}

	for attempt := 0; attempt < 3; attempt++ {
		buffer := make([]uint16, required)
		var returned uint32
		result, _, callErr = getVolumePathNamesForVolumeProc.Call(
			uintptr(unsafe.Pointer(volumeRoot)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)),
			uintptr(unsafe.Pointer(&returned)),
		)
		if result != 0 {
			limit := returned
			if limit == 0 || limit > uint32(len(buffer)) {
				limit = uint32(len(buffer))
			}
			return parseWindowsMultiString(buffer[:limit]), nil
		}
		if errno, ok := callErr.(syscall.Errno); !ok || errno != syscall.Errno(234) || returned <= uint32(len(buffer)) {
			return nil, callErr
		}
		required = returned
	}
	return nil, errors.New("volume mount paths changed during enumeration")
}

func parseWindowsMultiString(value []uint16) []string {
	paths := make([]string, 0, 2)
	for start := 0; start < len(value); {
		end := start
		for end < len(value) && value[end] != 0 {
			end++
		}
		if end == start {
			break
		}
		paths = append(paths, syscall.UTF16ToString(value[start:end]))
		start = end + 1
	}
	return paths
}

func (nativeWindowsVolumeAPI) DiskSpaceInformation(path string) (*windowsDiskSpaceInfo, error) {
	if err := getDiskSpaceInformationWProc.Find(); err != nil {
		return nil, fmt.Errorf("GetDiskSpaceInformationW is unavailable: %w", err)
	}
	root, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	info := new(windowsDiskSpaceInfo)
	result, _, _ := getDiskSpaceInformationWProc.Call(
		uintptr(unsafe.Pointer(root)),
		uintptr(unsafe.Pointer(info)),
	)
	if hresult := uint32(result); hresult != 0 {
		return nil, fmt.Errorf("GetDiskSpaceInformationW failed with HRESULT 0x%08X", hresult)
	}
	return info, nil
}

func (nativeWindowsVolumeAPI) Filesystem(path string) (string, error) {
	volumeRoot, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	filesystem := make([]uint16, 261)
	result, _, callErr := getVolumeInformationWProc.Call(
		uintptr(unsafe.Pointer(volumeRoot)),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&filesystem[0])), uintptr(len(filesystem)),
	)
	if result == 0 {
		return "", callErr
	}
	return syscall.UTF16ToString(filesystem), nil
}

func normalizeWindowsDiskSpaceInfo(info *windowsDiskSpaceInfo) (*diskUsageStat, error) {
	if info == nil {
		return nil, errors.New("volume space information is unavailable")
	}
	if info.ActualTotalAllocationUnits == 0 {
		return nil, errors.New("volume total capacity is zero")
	}
	if info.ActualAvailableAllocationUnits > info.ActualTotalAllocationUnits {
		return nil, fmt.Errorf(
			"volume available allocation units %d exceed actual total units %d",
			info.ActualAvailableAllocationUnits, info.ActualTotalAllocationUnits,
		)
	}
	if info.SectorsPerAllocationUnit == 0 || info.BytesPerSector == 0 {
		return nil, errors.New("volume allocation unit size is unavailable")
	}

	bytesPerUnit := uint64(info.SectorsPerAllocationUnit) * uint64(info.BytesPerSector)
	total, err := allocationUnitsToBytes(info.ActualTotalAllocationUnits, bytesPerUnit)
	if err != nil {
		return nil, fmt.Errorf("volume total capacity is invalid: %w", err)
	}
	free, err := allocationUnitsToBytes(info.ActualAvailableAllocationUnits, bytesPerUnit)
	if err != nil {
		return nil, fmt.Errorf("volume available capacity is invalid: %w", err)
	}
	if free > total {
		return nil, fmt.Errorf("volume free capacity %d exceeds actual total capacity %d", free, total)
	}
	return &diskUsageStat{Total: total, Used: total - free, Free: free}, nil
}

func allocationUnitsToBytes(units, bytesPerUnit uint64) (uint64, error) {
	if bytesPerUnit == 0 {
		return 0, errors.New("allocation unit size is zero")
	}
	if units > ^uint64(0)/bytesPerUnit {
		return 0, errors.New("allocation unit byte count overflows")
	}
	return units * bytesPerUnit, nil
}

func windowsCallError(operation string, callErr error) error {
	if errno, ok := callErr.(syscall.Errno); !ok || errno == 0 {
		return fmt.Errorf("%s failed", operation)
	}
	return fmt.Errorf("%s: %w", operation, callErr)
}
