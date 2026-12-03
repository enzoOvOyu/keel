package planning

import (
	"crypto/sha256"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

// An optional wiring layout must deliver its own compute ports, uplinks and
// requested surviving bandwidth. Keep the original project's diagnostics visible.
func completeAccessOption(s c.KickoffPlanningSolution) bool {
	for _, req := range value(s.EffectiveNetworkRequirements) {
		if req.AccessWiring == nil {
			continue
		}
		reviews := value(s.ComputeAccessReview)
		i := slices.IndexFunc(reviews, func(r c.KickoffComputeAccessReview) bool { return r.NetworkGroup == req.NetworkGroup })
		if i < 0 || reviews[i].PlannedNodes == 0 || value(reviews[i].FullyConnectedNodes) != reviews[i].PlannedNodes {
			return false
		}
		for _, failure := range value(reviews[i].LeafFailures) {
			for _, b := range failure.Losses {
				if b.RemainingGbps < value(req.MinimumSurvivingGbps) {
					return false
				}
			}
		}
		for _, issue := range s.Issues {
			if issue.Code == "UPLINK_CAPACITY_GAP" && (issue.Subject == req.NetworkGroup || groupHasLeaf(reviews[i], issue.Subject)) {
				return false
			}
		}
	}
	return true
}

func groupHasLeaf(review c.KickoffComputeAccessReview, key string) bool {
	return slices.ContainsFunc(value(review.LeafFailures), func(f c.KickoffLeafFailure) bool {
		return slices.Contains(f.LeafKeys, key)
	})
}

// Ignore solution labels when comparing the installed bill of materials, rack
// placement, port pairs, optical assemblies and planned SU/rail membership.
func wiringDigest(records []c.KickoffPlanningRecord) string {
	indices := make([]int, 0, len(records))
	for i, r := range records {
		switch r.Kind {
		case "connection", "device", "bom", "demand", "placement", "resource", "spare_sku":
			indices = append(indices, i)
		}
	}
	slices.SortFunc(indices, func(a, b int) int { return strings.Compare(records[a].RecordKey, records[b].RecordKey) })
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, i := range indices {
		r := &records[i]
		var engineering map[string]string
		if r.Kind == "connection" && r.Item != nil && r.Item.Attributes.Engineering != nil {
			engineering = maps.Clone(*r.Item.Attributes.Engineering)
			delete(engineering, "network.compute_access_group")
		}
		_ = enc.Encode([]any{r.RecordKey, r.Kind, r.Status, r.GroupKey, r.DeviceRole, r.ModelRevisionId,
			r.RackKey, r.UStart, r.UHeight, r.MountingFace, r.EndpointA, r.EndpointB, r.Plane, r.Technology,
			r.Quantity, r.LengthM, r.TargetSpeedBps, engineering})
	}
	return string(h.Sum(nil))
}

func (result *Result) KeepDistinctWiring() {
	if len(result.Solutions) <= 1 {
		return
	}
	seen := map[string]bool{}
	result.Solutions = slices.DeleteFunc(result.Solutions, func(s c.KickoffPlanningSolution) bool {
		key := s.SolutionKey
		if completeAccessOption(s) {
			signature := wiringDigest(result.Records[key])
			if !seen[signature] {
				seen[signature] = true
				return false
			}
		}
		delete(result.Records, key)
		delete(result.SpineRequired, key)
		return true
	})
}
