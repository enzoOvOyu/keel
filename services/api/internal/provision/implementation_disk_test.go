package provision

import (
	"strings"
	"testing"

	h "keel/services/api/internal/platform/httpapi"
)

func TestImplementationDataVolumeSelection(t *testing.T) {
	minBytes := int64(4 << 30)
	disk := h.ProvisionDiscoveredVolume{Source: "/dev/disk/by-id/wwn-123", Media: "ssd", CapacityBytes: 6 << 30}
	fs := "xfs"
	volume := h.ProvisionImplementationVolume{Mode: "create", MountPoint: "/data", Filesystem: "xfs", Selector: &h.ProvisionVolumeSelector{Media: "ssd", MinCapacityBytes: &minBytes}}
	if _, issue := resolveDataVolume(volume, nil); !strings.Contains(issue, "尚无") {
		t.Fatalf("missing discovery: %s", issue)
	}
	cases := []struct {
		name    string
		items   []h.ProvisionDiscoveredVolume
		want    string
		problem string
	}{
		{"empty", nil, "", "0 个"},
		{"too small", []h.ProvisionDiscoveredVolume{{Media: "ssd", CapacityBytes: 1 << 30}}, "", "0 个"},
		{"existing fs excluded for create", []h.ProvisionDiscoveredVolume{{Media: "ssd", CapacityBytes: 6 << 30, Filesystem: &fs}}, "", "0 个"},
		{"two eligible", []h.ProvisionDiscoveredVolume{disk, disk}, "", "2 个"},
		{"unknown identity", []h.ProvisionDiscoveredVolume{{Media: "ssd", CapacityBytes: 6 << 30}}, "", "稳定"},
		{"one match", []h.ProvisionDiscoveredVolume{disk, {Media: "hdd", CapacityBytes: 8 << 30}}, disk.Source, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, issue := resolveDataVolume(volume, &tc.items)
			if tc.problem != "" {
				if !strings.Contains(issue, tc.problem) || v.Source != "" {
					t.Fatalf("got %+v, %q", v, issue)
				}
				return
			}
			if issue != "" || v.Source != tc.want || v.Selector != nil || checkVolume(v) != nil {
				t.Fatalf("got %+v, %q", v, issue)
			}
		})
	}
	volume.Mode = "mount"
	disk.Filesystem = &fs
	disk.Source = "UUID=eeee-aa11"
	mount := "/elsewhere"
	disk.MountPoint = &mount
	items := []h.ProvisionDiscoveredVolume{disk}
	if _, issue := resolveDataVolume(volume, &items); !strings.Contains(issue, "0 个") {
		t.Fatal(issue)
	}
	items[0].MountPoint = nil
	if v, issue := resolveDataVolume(volume, &items); issue != "" || v.Source != disk.Source || checkVolume(v) != nil {
		t.Fatalf("existing fs UUID: %+v %s", v, issue)
	}
}
