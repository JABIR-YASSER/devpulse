//go:build windows

package collector

import (
	"context"
	"errors"
	"strings"
	"syscall"
	"testing"
)

type fakeWindowsVolumeAPI struct {
	volumes            []string
	firstErr           error
	nextErr            error
	closeErr           error
	pathNames          map[string][]string
	pathErrors         map[string]error
	usageValues        map[string]*diskUsageStat
	spaceInfoValues    map[string]*windowsDiskSpaceInfo
	spaceInfoErrors    map[string]error
	filesystemValues   map[string]string
	filesystemErrors   map[string]error
	firstCalls         int
	nextCalls          int
	closeCalls         int
	spaceInfoCalls     int
	onFindFirst        func()
	onSpaceInformation func()
}

func (f *fakeWindowsVolumeAPI) FindFirstVolume() (uintptr, string, error) {
	f.firstCalls++
	if f.firstErr != nil {
		return 0, "", f.firstErr
	}
	if len(f.volumes) == 0 {
		return 0, "", errNoMoreWindowsVolumes
	}
	if f.onFindFirst != nil {
		f.onFindFirst()
	}
	return 1, f.volumes[0], nil
}

func (f *fakeWindowsVolumeAPI) FindNextVolume(uintptr) (string, error) {
	f.nextCalls++
	if f.nextErr != nil {
		return "", f.nextErr
	}
	if f.nextCalls >= len(f.volumes) {
		return "", errNoMoreWindowsVolumes
	}
	return f.volumes[f.nextCalls], nil
}

func (f *fakeWindowsVolumeAPI) CloseVolumeFind(uintptr) error {
	f.closeCalls++
	return f.closeErr
}

func (f *fakeWindowsVolumeAPI) VolumePathNames(volume string) ([]string, error) {
	if err := f.pathErrors[volume]; err != nil {
		return nil, err
	}
	return f.pathNames[volume], nil
}

func (f *fakeWindowsVolumeAPI) DiskSpaceInformation(path string) (*windowsDiskSpaceInfo, error) {
	f.spaceInfoCalls++
	if f.onSpaceInformation != nil {
		f.onSpaceInformation()
	}
	if err := f.spaceInfoErrors[path]; err != nil {
		return nil, err
	}
	if info, ok := f.spaceInfoValues[path]; ok {
		return info, nil
	}
	usage := f.usageValues[path]
	if usage == nil {
		return nil, nil
	}
	return &windowsDiskSpaceInfo{
		ActualTotalAllocationUnits:     usage.Total,
		ActualAvailableAllocationUnits: usage.Free,
		SectorsPerAllocationUnit:       1,
		BytesPerSector:                 1,
	}, nil
}

func (f *fakeWindowsVolumeAPI) Filesystem(path string) (string, error) {
	if err := f.filesystemErrors[path]; err != nil {
		return "", err
	}
	return f.filesystemValues[path], nil
}

func TestWindowsDiskProviderEnumeratesDriveAndDirectoryMountVolumes(t *testing.T) {
	api := &fakeWindowsVolumeAPI{
		volumes: []string{`\\?\Volume{A}\`, `\\?\Volume{B}\`},
		pathNames: map[string][]string{
			`\\?\Volume{A}\`: {`C:\`},
			`\\?\Volume{B}\`: {`C:\Mounted\Data\`},
		},
		filesystemValues: map[string]string{`C:\`: "NTFS", `C:\Mounted\Data\`: "ReFS"},
	}

	got, err := (windowsDiskProvider{api: api}).PartitionsWithContext(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("partitions = %+v, want two distinct volumes", got)
	}
	if got[0].Device != "C:" || got[0].Mountpoint != `C:\` {
		t.Fatalf("drive-letter volume = %+v", got[0])
	}
	if got[1].Mountpoint != `C:\Mounted\Data\` || got[1].UsagePath != `C:\Mounted\Data\` {
		t.Fatalf("directory-mounted volume = %+v", got[1])
	}
	if api.closeCalls != 1 {
		t.Fatalf("volume enumeration handle closed %d times, want once", api.closeCalls)
	}
}

func TestWindowsDiskProviderDeduplicatesMultipleMountPathsByVolumeIdentity(t *testing.T) {
	volume := `\\?\Volume{A}\`
	api := &fakeWindowsVolumeAPI{
		volumes: []string{volume, volume},
		pathNames: map[string][]string{
			volume: {`C:\Mounted\Data\`, `D:\`, `d:\`, `C:\Mounted\Data\`},
		},
		filesystemValues: map[string]string{`D:\`: "NTFS"},
	}

	got, err := (windowsDiskProvider{api: api}).PartitionsWithContext(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("reported %d entries for one volume with multiple paths: %+v", len(got), got)
	}
	if got[0].Device != "D:" || got[0].Mountpoint != `D:\` {
		t.Fatalf("preferred mount path = %+v, want D:\\", got[0])
	}
}

func TestWindowsDiskProviderHandlesVolumeWithoutMountPathsWithoutExposingGUID(t *testing.T) {
	volume := `\\?\Volume{PRIVATE-GUID}\`
	api := &fakeWindowsVolumeAPI{
		volumes:          []string{volume},
		pathNames:        map[string][]string{volume: nil},
		usageValues:      map[string]*diskUsageStat{volume: {Total: 100, Used: 25, Free: 75}},
		filesystemValues: map[string]string{volume: "NTFS"},
	}

	collector, err := newDisk(windowsDiskProvider{api: api})
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Partitions) != 1 || !got.Partitions[0].Capacity.Available {
		t.Fatalf("unmounted volume was not collected: %+v", got.Partitions)
	}
	partition := got.Partitions[0]
	if partition.Name != "Unmounted volume" || partition.MountPoint != "" {
		t.Fatalf("private volume path exposed in metrics: %+v", partition)
	}
	if api.spaceInfoCalls != 1 {
		t.Fatalf("capacity queried %d times, want once using GUID path", api.spaceInfoCalls)
	}
}

func TestWindowsDiskCollectorPreservesInaccessibleVolumeAsUnavailable(t *testing.T) {
	api := &fakeWindowsVolumeAPI{
		volumes: []string{`\\?\Volume{A}\`, `\\?\Volume{B}\`},
		pathNames: map[string][]string{
			`\\?\Volume{A}\`: {`C:\`},
			`\\?\Volume{B}\`: {`D:\`},
		},
		usageValues:      map[string]*diskUsageStat{`C:\`: {Total: 100, Used: 25, Free: 75}},
		spaceInfoErrors:  map[string]error{`D:\`: syscall.Errno(5)},
		filesystemValues: map[string]string{`C:\`: "NTFS", `D:\`: "NTFS"},
	}
	collector, err := newDisk(windowsDiskProvider{api: api})
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Partitions) != 2 || !got.Partitions[0].Capacity.Available || got.Partitions[1].Capacity.Available {
		t.Fatalf("inaccessible volume was not kept as unavailable: %+v", got.Partitions)
	}
	if len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0].Operation, "usage") {
		t.Fatalf("expected a recoverable usage warning, got %+v", got.Warnings)
	}
}

func TestWindowsVolumeEnumerationFailureIsReported(t *testing.T) {
	api := &fakeWindowsVolumeAPI{firstErr: syscall.Errno(5)}
	_, err := (windowsDiskProvider{api: api}).PartitionsWithContext(context.Background(), true)
	if err == nil || !strings.Contains(err.Error(), "FindFirstVolumeW") {
		t.Fatalf("FindFirstVolume failure = %v, want native enumeration error", err)
	}
	if api.closeCalls != 0 {
		t.Fatalf("closed invalid enumeration handle %d times", api.closeCalls)
	}
}

func TestWindowsFindNextFailurePreservesEnumeratedVolumes(t *testing.T) {
	api := &fakeWindowsVolumeAPI{
		volumes:          []string{`\\?\Volume{A}\`, `\\?\Volume{B}\`},
		nextErr:          syscall.Errno(5),
		pathNames:        map[string][]string{`\\?\Volume{A}\`: {`C:\`}},
		filesystemValues: map[string]string{`C:\`: "NTFS"},
	}
	partitions, err := (windowsDiskProvider{api: api}).PartitionsWithContext(context.Background(), true)
	if err == nil || !strings.Contains(err.Error(), "FindNextVolumeW") {
		t.Fatalf("FindNextVolume failure = %v, want enumeration warning", err)
	}
	if len(partitions) != 1 || partitions[0].Mountpoint != `C:\` {
		t.Fatalf("enumerated volume was not preserved after later failure: %+v", partitions)
	}
}

func TestWindowsDiskProviderPreservesCapacityWhenFilesystemQueryFails(t *testing.T) {
	volume := `\\?\Volume{A}\`
	api := &fakeWindowsVolumeAPI{
		volumes:          []string{volume},
		pathNames:        map[string][]string{volume: {`C:\`}},
		filesystemErrors: map[string]error{`C:\`: syscall.Errno(5)},
		usageValues:      map[string]*diskUsageStat{`C:\`: {Total: 100, Used: 25, Free: 75}},
	}
	collector, err := newDisk(windowsDiskProvider{api: api})
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Partitions) != 1 || !got.Partitions[0].Capacity.Available || got.Partitions[0].FileSystem != "" {
		t.Fatalf("filesystem failure should not discard capacity: %+v", got.Partitions)
	}
	if len(got.Warnings) != 1 || got.Warnings[0].Operation != "read filesystem information" {
		t.Fatalf("filesystem query failure was not surfaced as a warning: %+v", got.Warnings)
	}
}

func TestWindowsDiskProviderWarnsWhenFilesystemInformationIsEmpty(t *testing.T) {
	volume := `\\?\Volume{A}\`
	api := &fakeWindowsVolumeAPI{
		volumes:          []string{volume},
		pathNames:        map[string][]string{volume: {`C:\`}},
		filesystemValues: map[string]string{`C:\`: ""},
		usageValues:      map[string]*diskUsageStat{`C:\`: {Total: 100, Used: 25, Free: 75}},
	}
	collector, err := newDisk(windowsDiskProvider{api: api})
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Warnings) != 1 || got.Warnings[0].Operation != "read filesystem information" {
		t.Fatalf("empty filesystem information was not surfaced as a warning: %+v", got.Warnings)
	}
}

func TestWindowsDiskProviderFallsBackToGUIDWhenMountPathLookupFails(t *testing.T) {
	volume := `\\?\Volume{A}\`
	api := &fakeWindowsVolumeAPI{
		volumes:     []string{volume},
		pathErrors:  map[string]error{volume: syscall.Errno(5)},
		usageValues: map[string]*diskUsageStat{volume: {Total: 100, Used: 25, Free: 75}},
		filesystemValues: map[string]string{
			volume: "NTFS",
		},
	}
	collector, err := newDisk(windowsDiskProvider{api: api})
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Partitions) != 1 || !got.Partitions[0].Capacity.Available || got.Partitions[0].MountPoint != "" {
		t.Fatalf("mount path lookup failure did not fall back safely: %+v", got.Partitions)
	}
	if strings.Contains(got.Partitions[0].Name, "Volume{") || len(got.Warnings) != 1 {
		t.Fatalf("volume identity leaked or warning missing: partition=%+v warnings=%+v", got.Partitions[0], got.Warnings)
	}
}

func TestWindowsDiskProviderCancellationBeforeEnumeration(t *testing.T) {
	api := &fakeWindowsVolumeAPI{volumes: []string{`\\?\Volume{A}\`}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := (windowsDiskProvider{api: api}).PartitionsWithContext(ctx, true)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled enumeration error = %v, want context.Canceled", err)
	}
	if api.firstCalls != 0 {
		t.Fatalf("native enumeration called %d times after pre-cancellation", api.firstCalls)
	}
}

func TestWindowsDiskProviderObservesCancellationAfterSynchronousEnumerationCall(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	api := &fakeWindowsVolumeAPI{
		volumes:     []string{`\\?\Volume{A}\`},
		onFindFirst: cancel,
	}
	_, err := (windowsDiskProvider{api: api}).PartitionsWithContext(ctx, true)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("enumeration cancellation error = %v, want context.Canceled", err)
	}
	if api.firstCalls != 1 || api.closeCalls != 1 {
		t.Fatalf("FindFirst/close calls = %d/%d, want one call and a closed search handle", api.firstCalls, api.closeCalls)
	}
}

func TestWindowsDiskProviderObservesCancellationAfterSynchronousUsageCall(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	api := &fakeWindowsVolumeAPI{
		usageValues:        map[string]*diskUsageStat{`C:\`: {Total: 100, Used: 25, Free: 75}},
		onSpaceInformation: cancel,
	}
	_, err := (windowsDiskProvider{api: api}).UsageWithContext(ctx, `C:\`)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("usage cancellation error = %v, want context.Canceled", err)
	}
	if api.spaceInfoCalls != 1 {
		t.Fatalf("usage API call count = %d, want one synchronous call", api.spaceInfoCalls)
	}
}

func TestWindowsDiskProviderUsesActualValuesNotQuotaLimitedValues(t *testing.T) {
	api := &fakeWindowsVolumeAPI{
		spaceInfoValues: map[string]*windowsDiskSpaceInfo{
			"C:\\": {
				ActualTotalAllocationUnits:     1000,
				ActualAvailableAllocationUnits: 275,
				CallerTotalAllocationUnits:     600,
				CallerAvailableAllocationUnits: 25,
				SectorsPerAllocationUnit:       8,
				BytesPerSector:                 512,
			},
		},
	}
	got, err := (windowsDiskProvider{api: api}).UsageWithContext(context.Background(), "C:\\")
	if err != nil {
		t.Fatal(err)
	}
	const bytesPerUnit = uint64(8 * 512)
	if got.Total != 1000*bytesPerUnit || got.Free != 275*bytesPerUnit || got.Used != 725*bytesPerUnit {
		t.Fatalf("capacity = %+v, want actual total/free/used in bytes, ignoring caller quota fields", got)
	}
}

func TestWindowsDiskProviderReportsSpaceInformationAPIFailure(t *testing.T) {
	api := &fakeWindowsVolumeAPI{
		spaceInfoErrors: map[string]error{"C:\\": syscall.Errno(5)},
	}
	_, err := (windowsDiskProvider{api: api}).UsageWithContext(context.Background(), "C:\\")
	if err == nil || !strings.Contains(err.Error(), "GetDiskSpaceInformationW") {
		t.Fatalf("space information error = %v, want named native API error", err)
	}
}

func TestNormalizeWindowsDiskSpaceInfoRejectsInvalidCounters(t *testing.T) {
	tests := []struct {
		name string
		info *windowsDiskSpaceInfo
	}{
		{name: "nil information", info: nil},
		{name: "zero capacity", info: &windowsDiskSpaceInfo{SectorsPerAllocationUnit: 1, BytesPerSector: 1}},
		{name: "zero sectors per allocation unit", info: &windowsDiskSpaceInfo{ActualTotalAllocationUnits: 1, BytesPerSector: 1}},
		{name: "zero bytes per sector", info: &windowsDiskSpaceInfo{ActualTotalAllocationUnits: 1, SectorsPerAllocationUnit: 1}},
		{name: "free exceeds total", info: &windowsDiskSpaceInfo{ActualTotalAllocationUnits: 10, ActualAvailableAllocationUnits: 11, SectorsPerAllocationUnit: 1, BytesPerSector: 1}},
		{name: "byte conversion overflow", info: &windowsDiskSpaceInfo{ActualTotalAllocationUnits: ^uint64(0), SectorsPerAllocationUnit: 2, BytesPerSector: 2}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := normalizeWindowsDiskSpaceInfo(test.info); err == nil {
				t.Fatal("normalization succeeded, want unavailable/invalid capacity error")
			}
		})
	}
}
