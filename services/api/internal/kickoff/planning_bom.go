package kickoff

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
)

type planningBOMRow struct {
	sheet, model, sku, kind, role string
	row, quantity                 int
}

func bomColumn(raw string) string {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, raw)
	switch key {
	case "model", "modelname", "modelnumber", "productmodel", "型号", "设备型号", "产品型号", "物料型号", "型号model":
		return "model"
	case "modelrevisionid", "sku", "pn", "partno", "partnumber", "物料编码", "料号", "partnumber料号", "料号partnumber":
		return "sku"
	case "qty", "quantity", "count", "数量", "需求数量", "采购数量", "数量qty", "qty数量":
		return "quantity"
	case "role", "purpose", "networkrole", "用途", "角色", "设备角色", "设备用途", "网络用途":
		return "role"
	case "type", "category", "devicetype", "itemtype", "设备类型", "物料类型", "类型", "类别":
		return "type"
	}
	return ""
}

func planningBOMRows(tables []resourceTable) []planningBOMRow {
	var out []planningBOMRow
	for _, table := range tables {
		header := func(row []string) map[string]int {
			cols := map[string]int{}
			for i, cell := range row {
				if key := bomColumn(cell); key != "" {
					if _, exists := cols[key]; !exists {
						cols[key] = i
					}
				}
			}
			_, hasModel := cols["model"]
			_, hasSKU := cols["sku"]
			if !hasModel && !hasSKU {
				return nil
			}
			if _, ok := cols["quantity"]; !ok {
				return nil
			}
			return cols
		}
		cols := header(table.Headers)
		for i, row := range table.Rows {
			if next := header(row); next != nil {
				cols = next
				continue
			}
			if cols == nil {
				continue
			}
			value := func(key string) string {
				if n, exists := cols[key]; exists && n < len(row) {
					return strings.TrimSpace(row[n])
				}
				return ""
			}
			model, sku, raw := value("model"), value("sku"), value("quantity")
			if model == "" {
				model = sku
			}
			switch strings.ToLower(model) {
			case "", "-", "—", "total", "subtotal", "合计", "总计", "小计":
				continue
			}
			number, _ := strconv.ParseFloat(strings.ReplaceAll(raw, ",", ""), 64)
			qty := 0
			if number >= 1 && number <= 100000 && number == float64(int(number)) {
				qty = int(number)
			}
			numberInSource := i + 2
			if i < len(table.RowNumbers) {
				numberInSource = table.RowNumbers[i]
			}
			out = append(out, planningBOMRow{table.Section, model, sku, value("type"), value("role"), numberInSource, qty})
		}
	}
	return out
}

func bomKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "cable", "线缆", "光纤", "网线", "aoc", "dac", "acc":
		return "cable"
	case "optic", "optics", "transceiver", "光模块", "模块":
		return "optic"
	case "server", "服务器", "gpu服务器", "cpu服务器":
		return "server"
	case "switch", "交换机":
		return "switch"
	case "storage", "storage_appliance", "存储", "存储设备", "存储阵列":
		return "storage"
	case "rack_scale_system", "整柜", "整柜系统", "nvl72":
		return "rack_scale_system"
	}
	return ""
}

func bomDeviceRole(category, kind, raw, platform string) (string, string) {
	role := strings.ToLower(strings.TrimSpace(strings.NewReplacer("-", "_", " ", "_").Replace(raw)))
	if kind == "rack_scale_system" {
		return "compute", ""
	}
	if kind == "switch" {
		switch role {
		case "leaf", "compute_leaf", "gpu_leaf", "计算leaf", "计算接入":
			return "compute", "leaf"
		case "spine", "compute_spine", "gpu_spine", "计算spine", "计算汇聚":
			return "compute", "spine"
		case "super_spine", "superspine":
			return "compute", "super_spine"
		case "compute", "gpu", "计算", "计算网":
			return "compute", ""
		case "management", "inband", "in_band", "management_switch", "带内", "带内管理", "管理交换机":
			return "management", "management_switch"
		case "oob", "oob_switch", "带外", "带外管理", "带外交换机":
			return "oob", "oob_switch"
		case "oob_aggregation", "oob_aggregation_switch", "带外汇聚":
			return "oob", "oob_aggregation"
		case "storage", "storage_switch", "存储网", "存储交换机":
			return "storage", "storage_switch"
		case "storage_backend", "storage_backend_switch", "存储后端":
			return "storage_backend", "storage_backend_switch"
		}
		if category == "storage" && role == "" {
			return "storage", "storage_switch"
		}
		return "", ""
	}
	if kind == "storage" {
		return "storage", ""
	}
	if kind != "server" {
		return "", ""
	}
	switch role {
	case "management", "management_server", "管理", "管理服务器":
		return "management", "management_server"
	case "storage", "storage_server", "存储", "存储服务器":
		return "storage", "storage_server"
	case "cpu", "cpu_compute", "cpu_server", "cpu计算":
		return "cpu_compute", "cpu_compute"
	case "compute", "gpu", "gpu_compute", "gpu计算":
		return "compute", "gpu_compute"
	}
	switch category {
	case "gpu":
		return "compute", "gpu_compute"
	case "cpu":
		return "cpu_compute", "cpu_compute"
	case "storage":
		return "storage", "storage_server"
	default:
		if platform != "" {
			return "compute", "gpu_compute"
		}
	}
	return "", ""
}

func (s *Service) recognizePlanningBOM(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if err != nil {
		return err
	}
	var in c.KickoffPlanningBOMRequest
	if iam.Decode(r, &in) != nil || !in.Category.Valid() || in.SourceDocumentId == uuid.Nil {
		return iam.Invalid
	}
	tables, err := s.planningResourceTables(r, project, in.SourceDocumentId)
	if err != nil {
		return err
	}
	rows := planningBOMRows(tables)
	if len(rows) == 0 {
		return planningError("BOM_COLUMNS_REQUIRED", "未识别到包含型号或料号、数量的记录 / No rows with model or part number and quantity")
	}
	if len(rows) > 1000 {
		return planningError("BOM_TOO_MANY_LINES", "单份 BOM 最多 1000 条物料明细 / Use up to 1000 BOM lines per file")
	}
	names := map[string]bool{}
	for _, row := range rows {
		names[strings.ToLower(row.model)] = true
		if row.sku != "" {
			names[strings.ToLower(row.sku)] = true
		}
	}
	reader, ok := s.CMDB.(interface {
		PlanningBOMModels(context.Context, iam.Principal, []string) ([]cmdb.PlanningBOMModel, error)
	})
	if !ok {
		return iam.Unavailable
	}
	models, err := reader.PlanningBOMModels(r.Context(), *iam.Current(r), slices.Sorted(maps.Keys(names)))
	if err != nil {
		return err
	}
	byKey := map[string][]cmdb.PlanningBOMModel{}
	for _, model := range models {
		byKey[model.Key] = append(byKey[model.Key], model)
	}
	out := c.KickoffPlanningBOM{SourceDocumentId: in.SourceDocumentId, Items: make([]c.KickoffPlanningBOMItem, 0, len(rows))}
	for _, row := range rows {
		item := c.KickoffPlanningBOMItem{Sheet: row.sheet, Row: row.row, Model: row.model, Quantity: row.quantity}
		kind := bomKind(row.kind)
		key := row.model
		if row.sku != "" {
			key = row.sku
		}
		matches := slices.DeleteFunc(slices.Clone(byKey[strings.ToLower(key)]), func(model cmdb.PlanningBOMModel) bool {
			m := bomKind(model.Type)
			return kind != "" && m != kind || kind == "" && row.role == "" && in.Category == "gpu" && m == "server" && model.Platform == ""
		})
		var found cmdb.PlanningBOMModel
		if len(matches) == 1 {
			found = matches[0]
			kind = bomKind(found.Type)
		} else if kind == "" && len(matches) > 0 {
			candidate := bomKind(matches[0].Type)
			if !slices.ContainsFunc(matches, func(m cmdb.PlanningBOMModel) bool { return bomKind(m.Type) != candidate }) {
				kind = candidate
			}
		}
		if kind == "" && len(matches) == 0 && row.kind == "" {
			switch in.Category {
			case "gpu", "cpu":
				kind = "server"
			case "storage":
				kind = "storage"
			}
		}
		var issue string
		if found.Revision == uuid.Nil {
			issue = "请选择唯一的已发布型号配置 / Select the matching published configuration"
		}
		if row.quantity == 0 {
			issue = "数量须为 1–100000 的整数 / Quantity must be an integer between 1 and 100000"
		} else if kind == "cable" || kind == "optic" {
			materialType := c.KickoffPlanningBOMItemMaterialType(kind)
			item.MaterialType = &materialType
			if found.Revision != uuid.Nil {
				item.Material = &c.KickoffPlanningMaterialDemand{
					ModelRevisionId: found.Revision, MaterialType: c.KickoffPlanningMaterialDemandMaterialType(kind), Label: &found.Label, Quantity: row.quantity,
				}
			}
		} else if kind != "" {
			purpose, role := bomDeviceRole(string(in.Category), kind, row.role, found.Platform)
			label := row.model
			var revision *uuid.UUID
			if found.Revision != uuid.Nil {
				revision = &found.Revision
				label = found.Label
			}
			groupID := uuid.NewSHA1(in.SourceDocumentId, []byte(fmt.Sprintf("%s/%d/%s", row.sheet, row.row, in.Category)))
			groupKey := fmt.Sprintf("%s-%d-%s", strings.ToUpper(string(in.Category)), row.row, groupID.String()[:8])
			item.Device = &c.KickoffInteractiveDeviceGroup{GroupKey: groupKey, AssetType: kind, ModelDescription: label, ModelRevisionId: revision, Quantity: row.quantity, Purpose: purpose}
			if role != "" {
				item.Device.Role = &role
			}
			if found.Platform != "" && purpose == "compute" && kind != "switch" {
				p := c.KickoffInteractiveDeviceGroupPlatform(found.Platform)
				if p.Valid() {
					item.Device.Platform = &p
				}
			}
			if purpose == "" {
				issue = "请确认设备用途 / Confirm the equipment role"
			}
		} else {
			issue = "无法确定可规划的设备或物料类型 / Equipment or material type unresolved"
		}
		if issue != "" {
			item.Issue = &issue
		}
		out.Items = append(out.Items, item)
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}
