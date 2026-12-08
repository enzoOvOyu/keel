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

func TestImplementationDataVolumeAssemblyKeepsStableMembers(t *testing.T) {
	count := 2
	v := h.ProvisionImplementationVolume{Mode: "create", MountPoint: "/data", Filesystem: "xfs",
		Selector: &h.ProvisionVolumeSelector{Media: "nvme"},
		Layout:   &h.ProvisionVolumeLayout{Kind: "raid1", Name: "work", MemberCount: &count}}
	if err := checkVolume(v); err != nil {
		t.Fatal(err)
	}
	discovered := []h.ProvisionDiscoveredVolume{
		{Source: "/dev/disk/by-id/nvme-z", Media: "nvme", CapacityBytes: 6 << 30},
		{Source: "/dev/disk/by-id/nvme-a", Media: "nvme", CapacityBytes: 6 << 30},
	}
	frozen, issue := resolveDataVolume(v, &discovered)
	if issue != "" || frozen.Selector != nil || strings.Join(values(frozen.Layout.Members), ",") != "/dev/disk/by-id/nvme-a,/dev/disk/by-id/nvme-z" {
		t.Fatalf("unexpected device allocation: %+v %s", frozen.Layout, issue)
	}
	mounted := "/"
	discovered[1].MountPoint = &mounted
	if _, issue := resolveDataVolume(v, &discovered); issue == "" {
		t.Fatal("allocated a mounted member")
	}
	bad := 3
	v.Layout.MemberCount = &bad
	if err := checkVolume(v); err == nil {
		t.Fatal("RAID 1 requires two members")
	}
}
