package kickoff

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

type planningBOMRow struct {
	Sheet, Model, SKU, Configuration, Kind, Role, Service string
	StandardLengthM                                       float32
	Row, Quantity                                         int
}

func bomColumn(raw string) string {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, raw)
	switch key {
	case "model", "modelname", "modelnumber", "productmodel", "型号", "设备型号", "产品型号", "物料型号", "型号model", "线缆型号", "光模块型号":
		return "model"
	case "modelrevisionid", "sku", "pn", "partno", "partnumber", "物料编码", "料号", "partnumber料号", "料号partnumber":
		return "sku"
	case "vendorconfiguration", "vendorconfig", "configurationvariant", "publishedconfiguration", "modelconfiguration", "modelvariant", "厂商配置", "型号配置", "型号版本", "规格版本", "配置版本":
		return "configuration"
	case "qty", "quantity", "count", "数量", "需求数量", "采购数量", "数量qty", "qty数量", "需求":
		return "quantity"
	case "role", "purpose", "networkrole", "用途", "角色", "设备角色", "设备用途", "网络用途", "业务类型":
		return "role"
	case "标准线长m", "标准长度m", "lengthm":
		return "length_m"
	case "type", "category", "devicetype", "itemtype", "设备类型", "物料类型", "类型", "类别":
		return "type"
	}
	return ""
}

func bomColumns(row []string) map[string]int {
	cols := map[string]int{}
	for i, cell := range row {
		if key := bomColumn(cell); key != "" {
			if _, exists := cols[key]; exists {
				cols[key] = -1
			} else {
				cols[key] = i
			}
		}
	}
	_, hasModel := cols["model"]
	_, hasSKU := cols["sku"]
	_, hasQuantity := cols["quantity"]
	if (!hasModel && !hasSKU) || !hasQuantity {
		return nil
	}
	return cols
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

func (s *Service) recognizePlanningBOM(ctx context.Context, actor iam.Principal, source uuid.UUID, category c.KickoffPlanningBOMCategory, rows []planningBOMRow) ([]c.KickoffPlanningBOMItem, error) {
	if len(rows) == 0 {
		return nil, planningError("BOM_COLUMNS_REQUIRED", "未识别到包含型号或料号、数量的记录 / No rows with model or part number and quantity")
	}
	names := map[string]bool{}
	for _, row := range rows {
		names[strings.ToLower(row.Model)] = true
		if row.Configuration != "" {
			names[strings.ToLower(row.Configuration)] = true
		}
		if row.SKU != "" {
			names[strings.ToLower(row.SKU)] = true
		}
	}
	reader, ok := s.CMDB.(interface {
		PlanningBOMModels(context.Context, iam.Principal, []string) ([]cmdb.PlanningBOMModel, error)
	})
	if !ok {
		return nil, iam.Unavailable
	}
	models, err := reader.PlanningBOMModels(ctx, actor, slices.Sorted(maps.Keys(names)))
	if err != nil {
		return nil, err
	}
	byKey := map[string][]cmdb.PlanningBOMModel{}
	for _, model := range models {
		if model.Platform == "" {
			model.Platform = skill.MatrixPlatform(model.Model)
		}
		byKey[model.Key] = append(byKey[model.Key], model)
	}
	items := make([]c.KickoffPlanningBOMItem, 0, len(rows))
	for _, row := range rows {
		item := c.KickoffPlanningBOMItem{Sheet: row.Sheet, Row: row.Row, Model: row.Model, Quantity: row.Quantity}
		kind := bomKind(row.Kind)
		family := byKey[strings.ToLower(row.Model)]
		matches := slices.Clone(family)
		if row.SKU != "" {
			matches = slices.Clone(byKey[strings.ToLower(row.SKU)])
			if len(family) > 0 {
				matches = slices.DeleteFunc(matches, func(m cmdb.PlanningBOMModel) bool {
					return !slices.ContainsFunc(family, func(f cmdb.PlanningBOMModel) bool { return f.Revision == m.Revision })
				})
			}
		}
		if row.Configuration != "" {
			configs := byKey[strings.ToLower(row.Configuration)]
			matches = slices.DeleteFunc(matches, func(m cmdb.PlanningBOMModel) bool {
				return !slices.ContainsFunc(configs, func(c cmdb.PlanningBOMModel) bool { return c.Revision == m.Revision })
			})
		}

		matches = slices.DeleteFunc(matches, func(model cmdb.PlanningBOMModel) bool {
			m := bomKind(model.Type)
			return (m == "cable" && row.StandardLengthM > 0 && model.LengthM != row.StandardLengthM) || kind != "" && m != kind || kind == "" && row.Role == "" && category == "gpu" && m == "server" && model.Platform == ""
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
		if kind == "" && len(matches) == 0 && row.Kind == "" {
			switch category {
			case "gpu", "cpu":
				kind = "server"
			case "storage":
				kind = "storage"
			}
		}
		material := kind == "optic" || kind == "cable"
		if category == "equipment" && material || category == "materials" && !material {
			continue
		}
		if material && row.Role != "" {
			item.SourceUse = &row.Role
			item.Applications = skill.BOMMaterialApplications(row.Role)
		}
		if material && row.StandardLengthM > 0 {
			item.StandardLengthM = &row.StandardLengthM
		}
		var issue string
		if len(matches) == 0 {
			issue = "未匹配到同一已发布配置，请核对型号、料号和配置 / No published configuration matches the model, part and configuration"
		} else if len(matches) > 1 {
			issue = fmt.Sprintf("有 %d 个已发布配置，请选择 / Choose from %d published configurations", len(matches), len(matches))
		}
		label := row.Model
		var revision *uuid.UUID
		if found.Revision != uuid.Nil {
			revision = &found.Revision
			label = found.Label
		}
		purpose, role := bomDeviceRole(string(category), kind, row.Role, found.Platform)
		var service *c.KickoffConvergedService
		labelService := row.Service
		if labelService == "" {
			labelService = skill.BOMConvergedService(row.Role)
		}
		if label := labelService; label != "" && (kind == "server" || kind == "storage") {
			selected := c.KickoffConvergedService(label)
			service = &selected
		}
		if row.Quantity == 0 {
			issue = "请确认本期订购数量 / Confirm the requested quantity"
			if kind != "" {
				group := bomGroupKey(source, category, row)
				item.UnresolvedQuantity = &c.KickoffPlanningBOMMatch{
					AssetType: kind, Label: label, ModelRevisionId: revision,
					GroupKey: &group, Purpose: &purpose, Role: &role, ConvergedService: service,
				}
				p := c.KickoffPlanningBOMMatchPlatform(found.Platform)
				if p.Valid() && purpose == "compute" && kind != "switch" {
					item.UnresolvedQuantity.Platform = &p
				}
			}
		} else if kind == "cable" || kind == "optic" {
			materialType := c.KickoffPlanningBOMItemMaterialType(kind)
			item.MaterialType = &materialType
			if revision != nil {
				item.Material = &c.KickoffPlanningMaterialDemand{
					ModelRevisionId: *revision, MaterialType: c.KickoffPlanningMaterialDemandMaterialType(kind), Label: &label, Quantity: row.Quantity,
					Applications: item.Applications,
				}
			}
			if item.Material != nil && row.Role != "" {
				item.Material.SourceUses = &[]string{row.Role}
			}
		} else if kind != "" {
			item.Device = &c.KickoffInteractiveDeviceGroup{GroupKey: bomGroupKey(source, category, row), AssetType: kind, ModelDescription: label, ModelRevisionId: revision, Quantity: row.Quantity, Purpose: purpose}
			item.Device.ConvergedService = service
			if role != "" {
				item.Device.Role = &role
			}
			if found.Platform != "" && purpose == "compute" && kind != "switch" {
				p := c.KickoffInteractiveDeviceGroupPlatform(found.Platform)
				if p.Valid() {
					item.Device.Platform = &p
				}
			}
			if purpose == "" && issue == "" {
				issue = "请确认设备用途 / Confirm the equipment role"
			}
		} else {
			issue = "无法确定可规划的设备或物料类型 / Equipment or material type unresolved"
		}
		if issue != "" {
			item.Issue = &issue
		}
		items = append(items, item)
	}
	return items, nil
}

func bomGroupKey(source uuid.UUID, category c.KickoffPlanningBOMCategory, row planningBOMRow) string {
	groupID := uuid.NewSHA1(source, []byte(fmt.Sprintf("%s/%d/%s", row.Sheet, row.Row, category)))
	return fmt.Sprintf("%s-%d-%s", strings.ToUpper(string(category)), row.Row, groupID.String()[:8])
}
