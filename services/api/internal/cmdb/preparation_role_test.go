package cmdb

import (
	"keel/services/api/internal/platform/database"
	"testing"
)

func TestPreparationRoleReusesReviewedEvidence(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"reviewed_import":{"entity_type":"device","engineering":{"device.role":"oob-leaf"}}}`, "oob-leaf"},
		{`{"device_role":"spine","reviewed_import":{"entity_type":"device","engineering":{"device.role":"oob-leaf"}}}`, "spine"},
	} {
		got := assetValue(database.CmdbCi{}, database.CmdbAsset{Attributes: []byte(tc.body)})
		if got.DeviceRole == nil || *got.DeviceRole != tc.want {
			t.Fatalf("role lost or confirmed role overwritten: %+v", got.DeviceRole)
		}
	}
}
