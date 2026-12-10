package kickoff

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
)

const (
	exportResources     = "场地资源"
	exportDevices       = "设备与落位"
	exportMaterials     = "物料规划"
	exportSpares        = "备件规划"
	exportPower         = "电力测算"
	exportPaths         = "线缆路径"
	exportComputeAccess = "计算接入端接"
	exportComputeUplink = "计算上联端接"
	exportManagement    = "带内管理端接"
	exportOOB           = "带外管理端接"
	exportStorage       = "存储端接"
	exportRackLinks     = "NVL72 柜间端接"
	exportOtherLinks    = "其他端接"
)

type workbookTable struct {
	writer *excelize.StreamWriter
	row    int
}

func (t *workbookTable) add(values ...any) error {
	t.row++
	return t.writer.SetRow(fmt.Sprintf("A%d", t.row), values)
}

type networkDiagramKey struct {
	family, group, plane, technology, source, target string
}

type networkDiagramLink struct {
	count int
	rates map[int64]bool
}

func (s *Service) exportPlanning(w http.ResponseWriter, r *http.Request) error {
	id, _, _, err := s.generationAccess(r, "kickoff.import.read")
	if err != nil {
		return err
	}
	key := r.URL.Query().Get("solution")
	var inputRaw, resultRaw []byte
	var inputVersion, proposalVersion int
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT g.matched_input,g.input_version,g.proposal_revision,sol
		FROM kickoff.planning_run g CROSS JOIN LATERAL jsonb_array_elements(g.solutions) sol
		WHERE g.generation_id=$1 AND g.state='succeeded' AND sol->>'solution_key'=$2`, id, key).
		Scan(&inputRaw, &inputVersion, &proposalVersion, &resultRaw)
	if err != nil {
		if err == pgx.ErrNoRows {
			return iam.Missing
		}
		return err
	}
	var input c.KickoffInteractiveInput
	var solution c.KickoffPlanningSolution
	if err = json.Unmarshal(inputRaw, &input); err != nil {
		return err
	}
	if err = json.Unmarshal(resultRaw, &solution); err != nil {
		return err
	}
	if solution.EffectiveDeviceGroups != nil {
		input.DeviceGroups = *solution.EffectiveDeviceGroups
	}
	if solution.EffectiveNetworkRequirements != nil {
		site := deref(input.SiteConstraints)
		site.NetworkRequirements = solution.EffectiveNetworkRequirements
		input.SiteConstraints = &site
	}
	opticLabels, err := s.planningExportOptics(r.Context(), *iam.Current(r), id, key)
	if err != nil {
		return err
	}
	f := excelize.NewFile()
	defer f.Close()
	const layout = "机房布局"
	if err = f.SetSheetName("Sheet1", layout); err != nil {
		return err
	}
	for _, name := range []string{exportRackElevation, exportFabricDiagram} {
		if _, err = f.NewSheet(name); err != nil {
			return err
		}
	}
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"193450"}},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	if err != nil {
		return err
	}
	revision := fmt.Sprintf("输入版本 %d · 方案修订 %d · 生成批次 %s · 接线方案 %s", inputVersion, proposalVersion, id, key)
	tables := map[string]*workbookTable{}
	newTable := func(name string, headers []string) (*workbookTable, error) {
		if t := tables[name]; t != nil {
			return t, nil
		}
		if _, e := f.NewSheet(name); e != nil {
			return nil, e
		}
		sw, e := f.NewStreamWriter(name)
		if e != nil {
			return nil, e
		}
		if e = sw.SetColWidth(1, len(headers), 21); e != nil {
			return nil, e
		}
		cells := make([]any, len(headers))
		for i, header := range headers {
			cells[i] = excelize.Cell{StyleID: headerStyle, Value: header}
			switch header {
			case "本端模块型号 / 料号", "对端模块型号 / 料号":
				if e = sw.SetColWidth(i+1, i+1, 42); e != nil {
					return nil, e
				}
			case "本端模块修订 ID", "对端模块修订 ID":
				if e = sw.SetColWidth(i+1, i+1, 39); e != nil {
					return nil, e
				}
			}
		}
		headerRow := 3
		t := &workbookTable{writer: sw}
		switch name {
		case "Nodes", "Links", "Patch":
			// CVT uses a single header row so this workbook can be re-imported.
			headerRow = 1
		}
		if e = sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: headerRow, TopLeftCell: fmt.Sprintf("A%d", headerRow+1), ActivePane: "bottomLeft"}); e != nil {
			return nil, e
		}
		if headerRow == 3 {
			if e = t.add(revision); e != nil {
				return nil, e
			}
			if e = t.add("工程规划 · 空白表示未登记或不适用"); e != nil {
				return nil, e
			}
		}
		t.row++
		if e = sw.SetRow(fmt.Sprintf("A%d", headerRow), cells, excelize.RowOpts{Height: 31}); e != nil {
			return nil, e
		}

		tables[name] = t
		return t, nil
	}
	headers := map[string][]string{
		exportResources: {"机柜", "机柜 CI", "型号修订", "站点", "机房", "排", "排内顺序", "可用 U", "占用 U", "预留 U", "可用功率 W", "回路（容量/现有/预留 W）", "PDU", "走线节点", "X m", "Y m", "宽 m", "深 m", "朝向", "机房布局 ID", "机柜显示名", "现场故障域"},
		exportDevices:   {"设备", "设备组", "设备类型", "角色", "型号", "型号修订", "机柜", "起始 U", "高度 U", "安装面", "状态", "上级设备", "装配路径", "平台", "采购口径"},
		exportMaterials: {"类别", "型号 / 物料需求", "型号修订", "规划量", "采购量", "标准长度 m", "状态", "计数口径", "连接器 A", "连接器 B", "线速 bps", "适用条件", "业务与两端用途"},
		exportPower:     {"机柜", "规划负载 W", "计入预留前可用功率 W", "电力预留比例", "覆盖状态", "功耗口径", "回路负载 W", "单路失效时负载 W"},
		exportPaths:     {"路径", "起点", "终点", "长度 m", "路径类型", "支持的介质"},
	}
	cvtNodes := map[string]string{}
	var cvtLinks *workbookTable
	if count := deref(solution.ReferenceConnectionCount); count > 0 && count <= maxOpticalScheduleCircuits {
		cvtLinks, err = newTable("Links", []string{
			"Circuit-ID", "A-Node", "A-Port", "Z-Node", "Z-Port", "Protocol", "Plane", "Rail", "Keel-Purpose", "Keel-Line-Rate-Bps",
			"Cable-PN", "Keel-Cable-Revision", "Shuffle-ID", "Keel-A-Optic-Revision", "Keel-A-Optic-Connector", "Keel-A-Optic-Channel",
			"Keel-Z-Optic-Revision", "Keel-Z-Optic-Connector", "Keel-Z-Optic-Channel",
		})
		if err != nil {
			return err
		}
		if _, err = newTable("Patch", []string{
			"Circuit-ID", "Segment-Index", "Termination-1-Name", "Termination-1-Port", "Termination-1-Keel-Channel",
			"Termination-2-Name", "Termination-2-Port", "Termination-2-Keel-Channel", "Cable-PN", "Keel-Cable-Revision",
		}); err != nil {
			return err
		}
	}
	linkHeaders := []string{"规划键", "本端机柜", "本端设备", "本端端口", "本端模块型号 / 料号", "对端机柜", "对端设备", "对端端口", "对端模块型号 / 料号", "线缆型号", "标准长度 m", "线缆型号修订", "介质", "网络用途", "技术", "线速 bps", "网络组", "平面", "Rail", "SU", "施工路径下界 m", "施工路径上界 m", "路径口径", "Bond 所属设备", "Bond 计划成员数", "线缆组件键", "组件型号修订", "组件标准长度 mm", "状态", "本端模块修订 ID", "对端模块修订 ID", "光路编号", "段序", "总段数"}
	groupedAccess := slices.ContainsFunc(deref(solution.ComputeAccessReview), func(r c.KickoffComputeAccessReview) bool {
		return r.SelectedGroupNodes != nil
	})
	accessHeaders := linkHeaders
	if groupedAccess {
		accessHeaders = append(slices.Clone(linkHeaders), "计算网接入组")
	}
	for _, name := range []string{exportResources, exportDevices, exportPower, exportMaterials} {
		if _, err = newTable(name, headers[name]); err != nil {
			return err
		}
	}
	if paths := deref(input.PathSegments); len(paths) > 0 {
		table, e := newTable(exportPaths, headers[exportPaths])
		if e != nil {
			return e
		}
		for _, path := range paths {
			if e = table.add(path.SegmentKey, path.FromNode, path.ToNode, path.LengthM, deref(path.Kind), strings.Join(deref(path.Media), ", ")); e != nil {
				return e
			}
		}
	}

	// 小型索引保留机柜、设备和落位。逐条端接和物料流式写入，避免下载大项目时保留整份明细。
	var resources, placements []c.KickoffPlanningRecord
	resourceByKey := map[string]c.KickoffPlanningRecord{}
	devices := map[string]c.KickoffPlanningRecord{}
	devicesOrder := []string{}
	placementsByDevice := map[string]c.KickoffPlanningRecord{}
	diagrams := map[networkDiagramKey]*networkDiagramLink{}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT record FROM kickoff.planning_record
		WHERE generation_id=$1 AND solution_key=$2 AND kind IN ('resource','device','placement','connection','bom','demand')
		ORDER BY record_key`, id, key)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var record c.KickoffPlanningRecord
		if err = rows.Scan(&record); err != nil {
			return err
		}
		switch record.Kind {
		case "resource":
			if record.Resource != nil {
				resources = append(resources, record)
				resourceByKey[record.Resource.ResourceKey] = record
				err = writePlanningResource(tables[exportResources], record)
			}
		case "device":
			devices[record.Label] = record
			devicesOrder = append(devicesOrder, record.Label)
		case "placement":
			placements = append(placements, record)
			placementsByDevice[record.Label] = record
		case "demand":
			err = tables[exportMaterials].add("设备", record.Label+" · "+deref(record.ModelLabel), excelUUID(record.ModelRevisionId),
				excelOptional(record.Quantity), excelOptional(record.PurchaseQuantity), "", record.Status, deref(record.Procurement), "", "", "", deref(record.Message))
		case "bom":
			var purchase any
			if deref(record.QuantityBasis) == "catalog_sku" {
				purchase = excelOptional(record.Quantity)
			}
			var uses []string
			for _, u := range deref(record.MaterialUses) {
				text := u.Application
				if u.Service != nil {
					text += " / " + *u.Service
				}
				text += " · " + u.EndpointARole + " → " + u.EndpointBRole
				if u.InstalledSide != nil {
					text += " · 模块安装端 " + strings.ToUpper(string(*u.InstalledSide))
				}
				uses = append(uses, text)
			}
			err = tables[exportMaterials].add(deref(record.ProcurementKind), record.Label, excelUUID(record.ModelRevisionId),
				excelOptional(record.Quantity), purchase, excelOptional(record.LengthM), record.Status, deref(record.QuantityBasis),
				deref(record.ConnectorA), deref(record.ConnectorB), excelOptional(record.TargetSpeedBps), deref(record.Message), strings.Join(uses, "\n"))
		case "connection":
			if ref := record.ReferenceCircuit; ref != nil {
				table, e := newTable("待核光路", []string{"规划键", "本端设备", "本端设备键", "本端端口路径", "对端设备", "对端设备键", "对端端口路径", "Plane", "Rail", "SU", "线速 bps", "路由长度下界 m", "路由长度上界 m"})
				if e != nil {
					return e
				}
				if e = table.add(record.RecordKey, ref.DeviceA, ref.DeviceKeyA, ref.PortPathA, ref.DeviceB, ref.DeviceKeyB, ref.PortPathB,
					ref.LogicalPlane, ref.Rail, deref(ref.ScalableUnit), excelOptional(record.TargetSpeedBps),
					excelOptional(record.LengthMinM), excelOptional(record.LengthMaxM)); e != nil {
					return e
				}
				if cvtLinks != nil {
					cvtNodes[ref.DeviceKeyA], cvtNodes[ref.DeviceKeyB] = ref.DeviceA, ref.DeviceB
					if e = cvtLinks.add(record.RecordKey, ref.DeviceKeyA, ref.PortPathA, ref.DeviceKeyB, ref.PortPathB,
						"ethernet", ref.LogicalPlane, ref.Rail, "compute", excelOptional(record.TargetSpeedBps)); e != nil {
						return e
					}
				}
				continue
			}
			link := planningExportLink(record, devices, opticLabels)
			headers := linkHeaders
			if link.sheet == exportComputeAccess && groupedAccess {
				headers = accessHeaders
				group := ""
				if record.Item != nil {
					group = deref(record.Item.Attributes.Engineering)["network.compute_access_group"]
				}
				link.columns = append(link.columns, group)
			}
			table, e := newTable(link.sheet, headers)
			if e != nil {
				return e
			}
			err = table.add(link.columns...)
			d := diagrams[link.diagram]
			if d == nil {
				d = &networkDiagramLink{rates: map[int64]bool{}}
				diagrams[link.diagram] = d
			}
			d.count++
			if record.TargetSpeedBps != nil && *record.TargetSpeedBps > 0 {
				d.rates[*record.TargetSpeedBps] = true
			}
		}
		if err != nil {
			return err
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if cvtLinks != nil {
		nodes, e := newTable("Nodes", []string{"NodeName", "Keel-Device-Key", "设备名称"})
		if e != nil {
			return e
		}
		for _, key := range slices.Sorted(maps.Keys(cvtNodes)) {
			if err = nodes.add(key, key, cvtNodes[key]); err != nil {
				return err
			}
		}
	}
	if len(deref(input.MaterialDemands)) > 0 {
		spares, e := newTable(exportSpares, []string{"物料类型", "型号 / 料号", "型号修订", "录入数量", "本期用量", "自动备件", "短缺"})
		if e != nil {
			return e
		}
		if err = s.writePlanningMaterialBalance(r.Context(), spares, id, key); err != nil {
			return err
		}
	}
	slices.Sort(devicesOrder)
	for _, name := range devicesOrder {
		d, p := devices[name], placementsByDevice[name]
		rack := deref(p.RackKey)
		if rack == "" {
			rack = deref(d.RackKey)
		}
		if err = tables[exportDevices].add(name, deref(d.GroupKey), deref(d.AssetType), deref(d.DeviceRole),
			deref(d.ModelLabel), excelUUID(d.ModelRevisionId), rack, excelOptional(p.UStart), excelOptional(p.UHeight),
			deref(p.MountingFace), d.Status, deref(d.ParentLabel), deref(d.AssemblyTemplatePath), deref(d.ComputePlatform), deref(d.Procurement)); err != nil {
			return err
		}
	}
	reserve := float32(.30)
	if input.Policy != nil && input.Policy.PowerReserveRatio != nil {
		reserve = *input.Policy.PowerReserveRatio
	}
	for _, rack := range solution.Racks {
		res := resourceByKey[rack.RackKey].Resource
		var capacity any
		if res != nil {
			capacity = excelOptional(res.AvailablePowerW)
		}
		if err = tables[exportPower].add(rack.RackKey, excelOptional(rack.PlanningPowerW), capacity, reserve,
			rack.PowerCoverage, rack.PowerBasis, powerFeedsText(rack.FeedLoads), powerFeedsText(deref(rack.FeedFailoverLoads))); err != nil {
			return err
		}
	}
	for _, table := range tables {
		if err = table.writer.Flush(); err != nil {
			return err
		}
	}
	if err = writePlanningDiagrams(f, layout, revision, resources, placements, diagrams); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"planning-%s-%s.xlsx\"", id, key))
	return f.Write(w)
}

// 导出与集中核查读取同一份方案物料汇总，型号候选不计作实际用量。
func (s *Service) writePlanningMaterialBalance(ctx context.Context, table *workbookTable, generation uuid.UUID, solution string) error {
	rows, err := s.IAM.Pool.Query(ctx, planningSpareSKUs+`
 SELECT asset_type,label,sku,requested,used,planned
 FROM skus WHERE requested IS NOT NULL ORDER BY asset_type,label,sku`, generation, solution)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, label, sku string
		var requested, used, planned int64
		if err := rows.Scan(&kind, &label, &sku, &requested, &used, &planned); err != nil {
			return err
		}
		if kind == "cable" {
			kind = "线缆"
		} else if kind == "optic" {
			kind = "光模块"
		}
		if err := table.add(kind, label, sku, requested, used, planned, max(0, used-requested)); err != nil {
			return err
		}
	}
	return rows.Err()
}

func powerFeedsText(feeds map[string]float32) string {
	labels := make([]string, 0, len(feeds))
	for name, watts := range feeds {
		labels = append(labels, fmt.Sprintf("%s: %g", name, watts))
	}
	slices.Sort(labels)
	return strings.Join(labels, " · ")
}

func writePlanningResource(table *workbookTable, record c.KickoffPlanningRecord) error {
	r := *record.Resource
	geometry := deref(record.RackLayout)
	intervals := func(values []c.KickoffPlanningInterval) string {
		parts := make([]string, 0, len(values))
		for _, v := range values {
			parts = append(parts, fmt.Sprintf("%g + %g U %s", v.Start, v.Height, deref(v.Face)))
		}
		return strings.Join(parts, " · ")
	}
	var feeds, pdus, free []string
	for _, v := range r.AvailableU {
		free = append(free, fmt.Sprintf("%g + %g U", v.Start, v.Height))
	}
	for _, v := range deref(r.Feeds) {
		feeds = append(feeds, fmt.Sprintf("%s: %g/%v/%v", v.FeedKey, v.CapacityW, excelOptional(v.ExistingLoadW), excelOptional(v.ReservedW)))
	}
	for _, pdu := range deref(r.Pdus) {
		pdus = append(pdus, pdu.ResourceKey+" → "+pdu.FeedKey+" ("+excelUUID(pdu.ModelRevisionId)+")")
	}
	return table.add(r.ResourceKey, excelUUID(r.RackCiId), excelUUID(r.ModelRevisionId), deref(r.Site), deref(r.Room), deref(r.Row),
		excelOptional(r.RowOrder), strings.Join(free, " · "), intervals(deref(r.OccupiedU)), intervals(deref(r.ReservedU)),
		excelOptional(r.AvailablePowerW), strings.Join(feeds, " · "), strings.Join(pdus, " · "), deref(r.PathNode),
		excelOptional(geometry.XM), excelOptional(geometry.YM), excelOptional(geometry.WidthM), excelOptional(geometry.DepthM),
		geometry.Facing, excelUUID(record.RoomLayoutId), deref(r.DisplayName), deref(r.FailureDomain))
}

type exportedPlanningLink struct {
	sheet   string
	columns []any
	diagram networkDiagramKey
}

func (s *Service) planningExportOptics(ctx context.Context, principal iam.Principal, generation uuid.UUID, solution string) (map[string]string, error) {
	var refs []string
	err := s.IAM.Pool.QueryRow(ctx, `SELECT ARRAY(
		SELECT DISTINCT ref FROM kickoff.planning_record r
		CROSS JOIN LATERAL (VALUES
			(r.record #>> '{item,attributes,engineering,optics.a.model_revision_id}'),
			(r.record #>> '{item,attributes,engineering,optics.b.model_revision_id}')
		) AS optics(ref)
		WHERE r.generation_id=$1 AND r.solution_key=$2 AND r.kind='connection' AND nullif(ref,'') IS NOT NULL
	)`, generation, solution).Scan(&refs)
	if err != nil || len(refs) == 0 {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(refs))
	for _, ref := range refs {
		if id, err := uuid.Parse(ref); err == nil {
			ids = append(ids, id)
		}
	}
	reader, ok := s.CMDB.(interface {
		ModelRevisionPartLabels(context.Context, iam.Principal, []uuid.UUID) (map[string]string, error)
	})
	if !ok {
		return nil, iam.Unavailable
	}
	return reader.ModelRevisionPartLabels(ctx, principal, ids)
}

func exportOpticLabel(labels map[string]string, ref string) string {
	if ref == "" {
		return ""
	}
	if label := labels[ref]; label != "" {
		return label
	}
	return "型号修订不可读取"
}

func planningExportLink(record c.KickoffPlanningRecord, devices map[string]c.KickoffPlanningRecord, opticLabels map[string]string) exportedPlanningLink {
	var a, b, aPort, bPort string
	var engineering map[string]string
	if record.Item != nil {
		attrs := record.Item.Attributes
		a, b = deref(attrs.EndpointADevice), deref(attrs.EndpointBDevice)
		aPort, bPort = deref(attrs.EndpointAPort), deref(attrs.EndpointBPort)
		engineering = deref(attrs.Engineering)
	}
	if a == "" && aPort == "" {
		a = deref(record.EndpointA)
	}
	if b == "" && bPort == "" {
		b = deref(record.EndpointB)
	}
	left, right := devices[a], devices[b]
	var opticalPath cm.CmdbPlannedOpticalPathSegment
	var opticalOrdinal, opticalSegments any
	if raw := engineering["expected.cable_assembly.passive_path"]; raw != "" &&
		json.Unmarshal([]byte(raw), &opticalPath) == nil && opticalPath.PathKey != "" {
		opticalOrdinal, opticalSegments = opticalPath.Ordinal, opticalPath.SegmentCount
	}
	family := deref(record.Plane)
	sheet := exportOtherLinks
	switch family {
	case "compute":
		sheet = exportComputeAccess
		switch {
		case deref(left.AssetType) == "switch" && deref(right.AssetType) == "switch":
			sheet = exportComputeUplink
		case opticalPath.PathKey != "" && engineering["network.planning_architecture_id"] != "" && engineering["network.planning_rail"] == "":
			sheet = exportComputeUplink
		case (deref(left.ParentLabel) != "" || deref(right.ParentLabel) != "") &&
			deref(left.RackKey) != "" && deref(right.RackKey) != "" && deref(left.RackKey) != deref(right.RackKey):
			sheet = exportRackLinks
		}
	case "management":
		sheet = exportManagement
	case "oob":
		sheet = exportOOB
	case "storage":
		sheet = exportStorage
	}
	groupLabel := func(d c.KickoffPlanningRecord) string {
		parts := []string{}
		if group := deref(d.GroupKey); group != "" {
			parts = append(parts, group)
		}
		if role := deref(d.DeviceRole); role != "" {
			parts = append(parts, role)
		}
		return strings.Join(parts, " · ")
	}
	opticA, opticB := engineering["optics.a.model_revision_id"], engineering["optics.b.model_revision_id"]
	return exportedPlanningLink{
		sheet: sheet,
		diagram: networkDiagramKey{family, engineering["network.group"], engineering["network.planning_plane"],
			deref(record.Technology), groupLabel(left), groupLabel(right)},
		columns: []any{record.RecordKey, deref(left.RackKey), a, aPort, exportOpticLabel(opticLabels, opticA),
			deref(right.RackKey), b, bPort, exportOpticLabel(opticLabels, opticB), engineering["cable.model"],
			excelOptional(record.LengthM), excelUUID(record.ModelRevisionId), deref(record.Medium), deref(record.Purpose),
			deref(record.Technology), excelOptional(record.TargetSpeedBps), engineering["network.group"], engineering["network.planning_plane"],
			engineering["network.planning_rail"], engineering["network.planning_unit"], excelOptional(record.LengthMinM),
			excelOptional(record.LengthMaxM), deref(record.LengthBasis), engineering["network.planning_bond_owner"], engineering["network.planning_bond_count"],
			engineering["expected.cable_assembly.key"], engineering["expected.cable_assembly.model_revision_id"], engineering["expected.cable_assembly.length_mm"], record.Status, opticA, opticB,
			opticalPath.PathKey, opticalOrdinal, opticalSegments},
	}
}
