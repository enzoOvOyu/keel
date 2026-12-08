package kickoff

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/kickoff/planning"
	c "keel/services/api/internal/kickoffclient"
)

var planningDeviceTypeCodes = map[string]string{
	"server": "srv", "management_server": "srv", "switch": "sw", "router": "rtr",
	"storage": "sto", "storage_appliance": "sto", "storage_controller": "ctl",
	"rack_scale_system": "rks", "compute_tray": "ctr", "switch_tray": "str", "power_shelf": "psh",
	"pdu": "pdu", "ups": "ups", "patch_panel": "pan", "cdu": "cdu",
	"gpu": "acc", "accelerator": "acc", "nic": "nic", "hca": "hca", "dpu": "dpu",
}

var planningDeviceRoleCodes = map[string]string{
	"gpu_compute": "gpu", "gpu_server": "gpu", "cpu_compute": "cpu", "cpu_server": "cpu",
	"management_server": "mgt", "management_switch": "mgt", "inband": "mgt", "management": "mgt",
	"fabric_manager": "fm", "storage_server": "sto", "storage_appliance": "sto",
	"storage": "sto", "storage_switch": "sfe", "storage_backend_switch": "sbe",
	"oob_switch": "oob", "oob": "oob", "oob_aggregation": "oag",
	"border": "bdr", "border_leaf": "bdr", "border_router": "bdr",
	"cpu_leaf": "clf", "cpu_spine": "csp", "compute_leaf": "glf", "compute_spine": "gsp",
	"leaf": "glf", "spine": "gsp", "super_spine": "gss", "nvswitch": "nvl", "nvlink": "nvl",
	"gpu": "gpu", "compute": "cmp", "storage_backend": "sbe",
}

func planningDeviceCodes(kind, role, purpose string) (string, string) {
	role = strings.ReplaceAll(role, "-", "_")
	typ := planningDeviceTypeCodes[kind]
	code := planningDeviceRoleCodes[role]
	if kind == "switch" {
		switch role {
		case "leaf", "spine":
			switch purpose {
			case "cpu_compute":
				if role == "leaf" {
					code = "clf"
				} else {
					code = "csp"
				}
			case "management":
				code = "mgt"
			case "oob":
				code = "oob"
			case "storage":
				code = "sfe"
			case "storage_backend":
				code = "sbe"
			}
		case "", "unassigned":
			switch purpose {
			case "management", "oob":
				code = planningDeviceRoleCodes[purpose]
			case "storage":
				code = "sfe"
			case "storage_backend":
				code = "sbe"
			}
		}
	}
	if code == "" {
		switch kind {
		case "rack_scale_system", "compute_tray", "gpu":
			code = "gpu"
		case "switch_tray":
			code = "nvl"
		case "power_shelf", "pdu", "ups":
			code = "pwr"
		case "patch_panel":
			code = "ptc"
		case "cdu":
			code = "clg"
		case "storage", "storage_appliance", "storage_controller":
			code = "sto"
		case "management_server":
			code = "mgt"
		}
	}
	if typ == "" {
		typ = "unk"
	}
	if code == "" {
		code = "unk"
	}
	return typ, code
}

func planningNameCode(value, prefix string) string {
	if strings.TrimSpace(value) == "" {
		return "unk"
	}
	code := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, value)
	if len(code) > 0 && len(code) <= 8 {
		return code
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(value))))
	if len(code) > 8 {
		prefix = code[:2]
	}
	return fmt.Sprintf("%s%x", prefix, sum[:3])
}

func generatedPlanningDeviceKey(itemKey string) string {
	prefix, key, _ := strings.Cut(itemKey, ":")
	if prefix == "device" || prefix == "pdu" {
		return key
	}
	return ""
}

func planningDevicePosition(r c.KickoffPlanningRecord, u float32) string {
	switch {
	case deref(r.AssetType) == "rack_scale_system" && deref(r.RackKey) != "":
		return "all"
	case u > 0:
		suffix := ""
		if u != float32(int(u)) {
			suffix = "h"
		}
		return fmt.Sprintf("u%02d%s", int(u), suffix)
	case deref(r.MountingFace) == "vertical":
		return "na"
	}
	// 只有明确登记为槽位的路径才能表示 sNN。托盘模板的条目序号并不等于物理槽位。
	path := deref(r.AssemblyTemplatePath)
	_, slot, ok := strings.Cut(strings.ToLower(path), "/slot-")
	if !ok {
		slot, ok = strings.CutPrefix(strings.ToLower(path), "slot-")
	}
	if ok {
		if n, err := strconv.Atoi(slot); err == nil && n > 0 {
			return fmt.Sprintf("s%02d", n)
		}
	}
	return "unk"
}

// 同一项目的多个候选方案与后续重算共用编号。按部署区分设备键，数字仍在项目内唯一。
func assignPlanningDeviceNames(ctx context.Context, tx pgx.Tx, tenant, project uuid.UUID, deployment *uuid.UUID, result planning.Result, groups func(string) []c.KickoffInteractiveDeviceGroup) error {
	var projectCode string
	if err := tx.QueryRow(ctx, `SELECT code FROM project.project WHERE tenant_id=$1 AND project_id=$2 FOR UPDATE`, tenant, project).Scan(&projectCode); err != nil {
		return err
	}
	projectCode = planningNameCode(projectCode, "pr")
	prefix := ""
	if deployment != nil {
		prefix = deployment.String() + "/"
	}
	keys := map[string]bool{}
	for _, records := range result.Records {
		for _, r := range records {
			if r.Kind == "device" && r.Item != nil && generatedPlanningDeviceKey(r.Item.ItemKey) != "" {
				keys[prefix+r.Item.ItemKey] = true
			}
		}
	}
	rows, err := tx.Query(ctx, `WITH requested AS (SELECT unnest($2::text[]) AS device_key),
	missing AS (
	 SELECT r.device_key FROM requested r
	 LEFT JOIN kickoff.planning_device_number n ON n.project_id=$1 AND n.device_key=r.device_key
	 WHERE n.device_key IS NULL
	), added AS (
	 INSERT INTO kickoff.planning_device_number(project_id,device_key,device_number)
	 SELECT $1,device_key,(SELECT coalesce(max(device_number),0) FROM kickoff.planning_device_number WHERE project_id=$1)
	  + row_number() OVER (ORDER BY device_key COLLATE "C") FROM missing
	 RETURNING device_key,device_number
	)
	SELECT n.device_key,n.device_number FROM requested r JOIN kickoff.planning_device_number n USING(device_key) WHERE n.project_id=$1
	UNION ALL SELECT device_key,device_number FROM added`, project, slices.Sorted(maps.Keys(keys)))
	if err != nil {
		return err
	}
	numbers := make(map[string]int64, len(keys))
	for rows.Next() {
		var key string
		var number int64
		if err := rows.Scan(&key, &number); err != nil {
			rows.Close()
			return err
		}
		numbers[key] = number
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, solution := range result.Solutions {
		records := result.Records[solution.SolutionKey]
		applyPlanningDeviceNames(projectCode, records, numbers, prefix, groups(solution.SolutionKey))
	}
	return nil
}

func applyPlanningDeviceNames(projectCode string, records []c.KickoffPlanningRecord, numbers map[string]int64, prefix string, groups []c.KickoffInteractiveDeviceGroup) {
	racks := map[string]c.KickoffInteractiveRackResource{}
	placement := map[string]float32{}
	purposes := map[string]string{}
	for _, group := range groups {
		purposes[group.GroupKey] = group.Purpose
	}
	for _, r := range records {
		if r.Kind == "resource" && r.Resource != nil {
			racks[deref(r.RackKey)] = *r.Resource
		}
		if r.Kind == "placement" {
			placement[r.Label] = deref(r.UStart)
		}
	}
	names := map[string]string{}
	for _, r := range records {
		if r.Kind != "device" || r.Item == nil {
			continue
		}
		n := numbers[prefix+r.Item.ItemKey]
		if n == 0 {
			continue
		}
		rack := racks[deref(r.RackKey)]
		label := deref(rack.DisplayName)
		if label == "" {
			label = rack.ResourceKey
		}
		room := deref(rack.Room)
		if room != "" {
			if relative, ok := strings.CutPrefix(strings.ToLower(label), strings.ToLower(room)+"-"); ok && relative != "" {
				label = relative
			}
		}
		typ, role := planningDeviceCodes(deref(r.AssetType), deref(r.DeviceRole), purposes[deref(r.GroupKey)])
		names[r.Label] = fmt.Sprintf("%s-%s-%s-%s-%s-%s-%05d", projectCode,
			planningNameCode(room, "rm"), planningNameCode(label, "rk"),
			planningDevicePosition(r, placement[r.Label]), typ, role, n)
	}
	relabelPlanningDevices(records, names)
}

func restorePlanningDeviceKeys(records []c.KickoffPlanningRecord) {
	names := map[string]string{}
	for _, r := range records {
		if r.Kind == "device" && r.Item != nil {
			if original := generatedPlanningDeviceKey(r.Item.ItemKey); original != "" && original != r.Label {
				names[r.Label] = original
			}
		}
	}
	relabelPlanningDevices(records, names)
}

// 改展示名及其引用，RecordKey、ItemKey 和工程事实保留原值供关联、重算与分批续写。
func relabelPlanningDevices(records []c.KickoffPlanningRecord, names map[string]string) {
	rename := func(field *string) *string {
		if replacement := names[deref(field)]; replacement != "" {
			return &replacement
		}
		return field
	}
	for i := range records {
		r := &records[i]
		if ref := r.ReferenceCircuit; ref != nil {
			left := deref(rename(&ref.DeviceA)) + strings.TrimPrefix(deref(r.EndpointA), ref.DeviceA)
			right := deref(rename(&ref.DeviceB)) + strings.TrimPrefix(deref(r.EndpointB), ref.DeviceB)
			ref.DeviceA, ref.DeviceB = deref(rename(&ref.DeviceA)), deref(rename(&ref.DeviceB))
			r.EndpointA, r.EndpointB, r.Label = &left, &right, left+" ↔ "+right
		}
		if r.Item == nil {
			continue
		}
		item := *r.Item
		a := &item.Attributes
		oldName := deref(a.DisplayName)
		a.DisplayName, a.ParentAssetName = rename(a.DisplayName), rename(a.ParentAssetName)
		r.ParentLabel = rename(r.ParentLabel)
		switch r.Kind {
		case "device", "placement", "assembly":
			if name := names[r.Label]; name != "" {
				r.Label = name
			}
		case "port", "interface":
			if name := names[oldName]; name != "" {
				r.Label = name + strings.TrimPrefix(r.Label, oldName)
			}
		case "connection":
			if names[deref(a.EndpointADevice)] == "" && names[deref(a.EndpointBDevice)] == "" {
				continue
			}
			a.EndpointADevice, a.EndpointBDevice = rename(a.EndpointADevice), rename(a.EndpointBDevice)
			left, right := deref(a.EndpointADevice)+"/"+deref(a.EndpointAPort), deref(a.EndpointBDevice)+"/"+deref(a.EndpointBPort)
			r.EndpointA, r.EndpointB, r.Label = &left, &right, left+" ↔ "+right
			if a.EndpointA != nil {
				a.EndpointA = &left
			}
			if a.EndpointB != nil {
				a.EndpointB = &right
			}
		}
		r.Item = &item
	}
}
