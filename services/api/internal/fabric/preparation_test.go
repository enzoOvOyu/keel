package fabric

import (
	"encoding/json"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/fabric/skill"
	f "keel/services/api/internal/fabricclient"
	"strings"
	"testing"
)

func TestPreparationStagesAndInheritance(t *testing.T) {
	role := "leaf"
	engineering := map[string]string{"management_ip": "192.0.2.3", "ssh_username": "operator", "network_plane": "confirmed-compute"}
	asset := cm.CmdbAsset{CiId: uuid.New(), AssetType: "switch", DeviceRole: &role, SourceDetails: &cm.CmdbReviewedImportDetails{Engineering: &engineering}}
	v := inheritedPreparation(asset)
	if v.ManagementHost == nil || *v.ManagementHost != "192.0.2.3" || v.InheritedPlane == nil || *v.InheritedPlane != "confirmed-compute" {
		t.Fatal("confirmed inputs not inherited")
	}
	v.Issues = preparationIssues(asset, v, f.FabricWorkspace{})
	for _, issue := range v.Issues {
		if issue.Stage == "discovery" {
			t.Fatal("model/ports/IP gaps incorrectly block initial discovery")
		}
	}
	empty := inheritedPreparation(cm.CmdbAsset{CiId: asset.CiId, DisplayName: "oob-leaf-guess", ModelName: textPointer("SN5610")})
	if empty.InheritedRole != nil || empty.InheritedPlane != nil || empty.ManagementHost != nil {
		t.Fatal("invented planning from name/model")
	}
}
func TestPreparationGroupedScopeAndOutput(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	issue := f.FabricPreparationIssue{Field: "management_host", Stage: "discovery", Message: "missing"}
	groups := groupPreparation([]f.FabricDevicePreparation{{AssetId: a, Issues: []f.FabricPreparationIssue{issue}}, {AssetId: b, Issues: []f.FabricPreparationIssue{issue}}})
	if len(groups) != 1 || groups[0].Count != 2 || len(groups[0].AssetIds) != 2 {
		t.Fatal("lost exact members while grouping")
	}
	valid := []f.FabricPreparationAdvice{{GroupRef: groups[0].GroupRef, Finding: "缺少连接地址", Recommendation: "补充管理地址", KnowledgeChunkIds: []uuid.UUID{}}}
	if e := validatePreparationAdvice("核查完成", valid, []string{groups[0].GroupRef}, nil); e != nil {
		t.Fatal(e)
	}
	valid[0].KnowledgeChunkIds = []uuid.UUID{uuid.New()}
	if validatePreparationAdvice("", valid, []string{groups[0].GroupRef}, nil) == nil {
		t.Fatal("accepted fabricated knowledge citation")
	}
	valid[0].KnowledgeChunkIds = nil
	valid[0].Recommendation = strings.Repeat("长", 241)
	if validatePreparationAdvice("", valid, []string{groups[0].GroupRef}, nil) == nil {
		t.Fatal("unbounded narrative accepted")
	}
	var schema map[string]any
	if e := json.Unmarshal(skill.PreparationSchema([]string{"project_context"}, nil), &schema); e != nil {
		t.Fatal(e)
	}
	if schema["properties"].(map[string]any)["advice"].(map[string]any)["maxItems"] != float64(8) {
		t.Fatal("advice output budget missing")
	}
}
