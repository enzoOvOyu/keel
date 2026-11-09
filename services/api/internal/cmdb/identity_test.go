package cmdb

import (
	"errors"
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"testing"
)

func ptr[T any](v T) *T { return &v }
func TestScopedIdentityNormalization(t *testing.T) {
	host := uuid.New()
	epoch := "boot-A"
	engine := "engine-1"
	base := contract.CmdbIdentityKey{Provider: "dcgm", EntityFamily: "gpu", ScopeCiId: &host, Generation: &epoch, ProviderInstance: &engine}
	for _, tc := range []struct{ kind, in, want string }{{"gpu_uuid", " gpu-AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE ", "GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}, {"pci_bdf", "65:0.0", "0000:65:00.0"}, {"mac_address", "AA-BB-CC-DD-EE-FF", "aa:bb:cc:dd:ee:ff"}, {"ib_guid", "0x0002C9030004ABCD", "0002c9030004abcd"}, {"dcgm_entity_id", "000", "0"}} {
		key := base
		key.IdentifierType = contract.CmdbIdentifierType(tc.kind)
		key.IdentifierValue = tc.in
		got, e := NormalizeIdentity(key)
		if e != nil || got.IdentifierValue != tc.want {
			t.Fatalf("%s: %v %v", tc.kind, got, e)
		}
	}
	for _, kind := range []string{"dcgm_entity_id", "pci_bdf", "mig_uuid", "mig_gi_id", "mig_ci_id"} {
		key := base
		key.IdentifierType = contract.CmdbIdentifierType(kind)
		key.IdentifierValue = "0"
		key.ScopeCiId = nil
		if _, e := NormalizeIdentity(key); !errors.Is(e, ErrIdentityScope) {
			t.Fatalf("%s accepted missing host/parent", kind)
		}
	}
	key := base
	key.IdentifierType = "mig_ci_id"
	key.EntityFamily = "compute_instance"
	key.IdentifierValue = "0"
	if _, e := NormalizeIdentity(key); !errors.Is(e, ErrIdentityScope) {
		t.Fatal("MIG CI accepted without GI")
	}
	key.ParentExternalRefId = ptr(uuid.New())
	if _, e := NormalizeIdentity(key); e != nil {
		t.Fatal(e)
	}
	key = base
	key.IdentifierType = "pci_bdf"
	key.IdentifierValue = "0000:65:ff.0"
	if _, e := NormalizeIdentity(key); !errors.Is(e, ErrIdentityValue) {
		t.Fatal("invalid PCI device accepted")
	}
}
