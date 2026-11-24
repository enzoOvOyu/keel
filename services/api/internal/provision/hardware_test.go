package provision

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision/redfish"
)

func TestHardwareReadbackUsesExactComponentAndHealth(t *testing.T) {
	op := hardwareOperation{ProvisionHardwareOperation: h.ProvisionHardwareOperation{Kind: "firmware"}}
	target := hardwareTarget{Plan: plannedHardwareTarget{
		ComponentURI: "/redfish/v1/UpdateService/FirmwareInventory/a",
		Before:       map[string]any{"firmware_target_version": "2.0.0"},
	}}
	snapshot := hardwareSnapshot{Firmware: []redfish.Firmware{
		{URI: target.Plan.ComponentURI, SoftwareID: "same-type", Version: "1.0.0", Health: "OK"},
		{URI: "/redfish/v1/UpdateService/FirmwareInventory/b", SoftwareID: "same-type", Version: "2.0.0", Health: "OK"},
	}}
	for _, scenario := range []struct {
		version, health string
		passed          bool
	}{{"1.0.0", "OK", false}, {"2.0.0", "Critical", false}, {"2.0.0", "OK", true}} {
		snapshot.Firmware[0].Version, snapshot.Firmware[0].Health = scenario.version, scenario.health
		passed, _, evidence := readHardwareOutcome(op, target, snapshot)
		if passed != scenario.passed || evidence["version"] != scenario.version || evidence["health"] != scenario.health {
			t.Fatalf("wrong component version or health used in readback: %v, %v", passed, evidence)
		}
	}
}

func TestBIOSReadbackDoesNotTreatPendingAsApplied(t *testing.T) {
	attrs := map[string]any{"ProcVirtualization": "Enabled"}
	op := hardwareOperation{
		ProvisionHardwareOperation: h.ProvisionHardwareOperation{Kind: "bios"},
		Plan:                       hardwarePlan{ProvisionHardwarePlan: h.ProvisionHardwarePlan{BiosAttributes: &attrs}},
	}
	target := hardwareTarget{Plan: plannedHardwareTarget{NeedsReboot: true}}
	bios := &redfish.BIOS{
		Current: map[string]any{"ProcVirtualization": "Disabled"},
		Pending: map[string]any{"ProcVirtualization": "Enabled"},
	}
	snapshot := hardwareSnapshot{System: redfish.System{BIOS: bios}}
	if passed, reboot, _ := readHardwareOutcome(op, target, snapshot); passed || !reboot {
		t.Fatalf("staged BIOS must wait for reboot: passed=%v, reboot=%v", passed, reboot)
	}
	bios.Current["ProcVirtualization"] = "Enabled"
	bios.Pending = nil
	if passed, reboot, _ := readHardwareOutcome(op, target, snapshot); !passed || reboot {
		t.Fatalf("applied BIOS must be verified: passed=%v, reboot=%v", passed, reboot)
	}
}

func TestHardwarePlanPinsRepeatableDefaultsAndScope(t *testing.T) {
	a := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	b := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	v := "Pxe"
	first := hardwarePlan{ProvisionHardwarePlan: h.ProvisionHardwarePlan{Kind: "boot", BootTarget: &v, AssetIds: []uuid.UUID{a, b}}}
	second := hardwarePlan{ProvisionHardwarePlan: h.ProvisionHardwarePlan{Kind: "boot", BootTarget: &v, AssetIds: []uuid.UUID{b, a}}}
	if err := normalizeHardwarePlan(&first); err != nil {
		t.Fatal(err)
	}
	if err := normalizeHardwarePlan(&second); err != nil {
		t.Fatal(err)
	}
	if *first.BootEnabled != "Once" || *first.Canary != 1 || fingerprintJSON(first) != fingerprintJSON(second) {
		t.Fatalf("equivalent input did not pin the same plan: %#v, %#v", first, second)
	}
	second.AssetIds = []uuid.UUID{a, a}
	if normalizeHardwarePlan(&second) == nil {
		t.Fatal("duplicate asset identity must be rejected")
	}
}

func TestEndpointOnlyAcceptsUnambiguousHTTPSOrigin(t *testing.T) {
	got, err := hardwareEndpoint("https://BMC.Example:443/")
	if err != nil || got != "https://bmc.example" {
		t.Fatalf("origin = %q, %v", got, err)
	}
	for _, endpoint := range []string{
		"http://bmc.example", "https://user@bmc.example", "https://bmc.example/redfish/v1",
		"https://bmc.example?token=value", "https://bmc.example/#state",
	} {
		if _, err := hardwareEndpoint(endpoint); err == nil {
			t.Fatalf("unexpectedly accepted %s", endpoint)
		}
	}
}

func TestFirmwareDetachedSignatureUsesTrustedVendorAndDigest(t *testing.T) {
	now := time.Now()
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fixture root"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, &rootKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	rootCert, err := x509.ParseCertificate(rootDER)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(rootCert)
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "fixture vendor"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, rootCert, &leafKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	certificates := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER})
	digest := sha256.Sum256([]byte("isolated firmware package fixture"))
	signature, err := ecdsa.SignASN1(rand.Reader, leafKey, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := checkFirmwareSignature(digest[:], signature, certificates, pool)
	if err != nil || evidence.Method != "ecdsa_sha256" || len(evidence.SignerFingerprint) != 64 {
		t.Fatalf("trusted signature rejected: %#v, %v", evidence, err)
	}
	if _, err := checkFirmwareSignature(digest[:], signature, certificates, x509.NewCertPool()); err == nil {
		t.Fatal("an unconfigured vendor signing chain must be rejected")
	}
	digest[0] ^= 0xff
	if _, err := checkFirmwareSignature(digest[:], signature, certificates, pool); err == nil {
		t.Fatal("package digest tampering must be rejected")
	}
}
