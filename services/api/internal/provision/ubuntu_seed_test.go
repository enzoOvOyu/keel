package provision

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/kdomanski/iso9660"
	"gopkg.in/yaml.v3"
	h "keel/services/api/internal/platform/httpapi"
)

func TestUbuntuBootMediaAndManagementSeed(t *testing.T) {
	image, err := iso9660.NewWriter()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = image.Cleanup() })
	for _, name := range []string{"vmlinuz", "initrd"} {
		if err = image.AddFile(strings.NewReader("fixture "+name), "casper/"+name); err != nil {
			t.Fatal(err)
		}
	}
	file, err := os.Create(filepath.Join(t.TempDir(), "server.iso"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err = image.WriteTo(file, "KEEL_TEST"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vmlinuz", "initrd"} {
		stream, e := ubuntuKernelFile(file, name)
		if e != nil {
			t.Fatal(e)
		}
		raw, e := io.ReadAll(stream)
		if e != nil || string(raw) != "fixture "+name {
			t.Fatalf("incorrect ISO member %s", name)
		}
	}
	ticket := uuid.New()
	mac := "02:12:34:56:78:90"
	bootstrap := &ubuntuBootstrap{Access: h.ProvisionPXEAccess{Username: "installer"}, PublicKey: "public-fixture",
		Bond: "bond0", BondMode: "active-backup", VLAN: 110, MACs: []string{mac, "02:12:34:56:78:91"},
		Addresses: []h.ProvisionImplementationAddress{{Cidr: "192.0.2.12/24", Gateway: nonempty("192.0.2.1")}}}
	row := targetRecord{BootID: &ticket, Target: h.ProvisionInstallTarget{AssetId: uuid.New(), BootMac: &mac}, Config: InstallConfig{Bootstrap: bootstrap, Profile: Profile{TargetDisk: "/dev/test"}}}
	cfg := bootstrap.netplan(mac)
	vlan := cfg["vlans"].(map[string]any)["bond0.110"].(map[string]any)
	if vlan["link"] != "bond0" || vlan["addresses"].([]string)[0] != "192.0.2.12/24" || vlan["dhcp4"] != nil {
		t.Fatalf("invalid management L3: %v", vlan)
	}
	seed, err := ubuntuSeed(row, "https://test.invalid/ticket")
	var recipe struct {
		Autoinstall struct {
			Early [][]string `yaml:"early-commands"`
			Late  [][]string `yaml:"late-commands"`
			SSH   struct {
				Keys []string `yaml:"authorized-keys"`
			} `yaml:"ssh"`
		} `yaml:"autoinstall"`
	}
	if err != nil || yaml.Unmarshal(seed, &recipe) != nil || len(recipe.Autoinstall.Early) != 3 || len(recipe.Autoinstall.Late) != 1 || len(recipe.Autoinstall.SSH.Keys) != 1 || recipe.Autoinstall.SSH.Keys[0] != bootstrap.PublicKey {
		t.Fatal("installed access or first-boot hooks missing")
	}
}
