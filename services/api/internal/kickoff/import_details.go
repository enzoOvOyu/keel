package kickoff

import (
	"fmt"
	"keel/services/api/internal/kickoff/ports"
)

func reviewedImportDetails(v reviewCandidate) ports.ReviewedImportDetails {
	a := attributes(v)
	out := ports.ReviewedImportDetails{EntityType: textField(v.Content, "entity_type"), ModelName: textField(a, "model_name"), Manufacturer: textField(a, "manufacturer"), DeviceRole: textField(a, "device_role"), RackName: textField(a, "rack_name"), MountingFace: textField(a, "mounting_face"), Engineering: map[string]string{}, Units: map[string]string{}}
	out.UStart, _ = a["u_start"].(float64)
	out.UHeight, _ = a["u_height"].(float64)
	for key, dest := range map[string]map[string]string{"engineering": out.Engineering, "engineering_units": out.Units} {
		if values, ok := a[key].(map[string]any); ok {
			for k, v := range values {
				switch v.(type) {
				case string, float64, bool:
					dest[k] = fmt.Sprint(v)
				}
			}
		}
	}
	if out.DeviceRole == "" {
		out.DeviceRole = out.Engineering["device.role"]
	}
	if out.DeviceRole == "" {
		if proposal, ok := a["engineering_roles"].(map[string]any); ok {
			if roles, ok := proposal["roles"].([]any); ok && len(roles) == 1 {
				out.DeviceRole, _ = roles[0].(string)
			}
		}
	}
	return out
}
