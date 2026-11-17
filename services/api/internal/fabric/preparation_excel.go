package fabric

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
)

var preparationColumns = []string{"CI ID（只读）", "设备名称（只读）", "型号（只读）", "角色（只读）", "网络平面（只读）", "机柜（只读）", "连接地址", "SSH 用户名", "SSH 端口", "待补充信息（只读）", "参数版本（只读）", "输入版本（只读）", "工程快照（只读）"}

func exportIDs(r *http.Request) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	if raw := r.URL.Query().Get("asset_ids"); raw != "" {
		for _, v := range strings.Split(raw, ",") {
			id, e := uuid.Parse(v)
			if e != nil {
				return nil, iam.Invalid
			}
			out = append(out, id)
		}
	}
	return out, nil
}
func (s *Service) exportPreparation(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	workspace, e := s.workspace(r.Context(), *iam.Current(r))
	if e != nil {
		return e
	}
	ids, e := exportIDs(r)
	if e != nil {
		return e
	}
	assets, e := s.preparationAssets(r.Context(), *iam.Current(r), workspace, ids)
	if e != nil {
		return e
	}
	book := excelize.NewFile()
	defer book.Close()
	const sheet = "实施设备"
	if e = book.SetSheetName("Sheet1", sheet); e != nil {
		return e
	}
	stream, e := book.NewStreamWriter(sheet)
	if e != nil {
		return e
	}
	header := make([]interface{}, len(preparationColumns))
	for i, v := range preparationColumns {
		header[i] = v
	}
	if e = stream.SetRow("A1", header); e != nil {
		return e
	}
	row := 2
	str := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	for start := 0; start < len(assets); start += 200 {
		end := start + 200
		if end > len(assets) {
			end = len(assets)
		}
		preps, e := s.devicePreparation(r.Context(), *iam.Current(r), workspace, assets[start:end])
		if e != nil {
			return e
		}
		for i, v := range preps {
			a := assets[start+i]
			racks := []string{}
			if a.Locations != nil {
				for _, l := range *a.Locations {
					racks = append(racks, fmt.Sprintf("%s / U%g", l.RackName, l.UStart))
				}
			}
			issues := []string{}
			for _, i := range v.Issues {
				issues = append(issues, i.Message)
			}
			port := 22
			if v.SshPort != nil {
				port = *v.SshPort
			}
			values := []interface{}{a.CiId.String(), a.DisplayName, str(a.ModelName), str(v.InheritedRole), str(v.InheritedPlane), strings.Join(racks, "; "), str(v.ManagementHost), str(v.SshUsername), port, strings.Join(issues, "; "), v.Revision, workspace.Revision, workspace.CmdbRevisionId.String()}
			axis, _ := excelize.CoordinatesToCellName(1, row)
			if e = stream.SetRow(axis, values); e != nil {
				return e
			}
			row++
		}
	}
	if e = stream.Flush(); e != nil {
		return e
	}
	_ = book.SetColWidth(sheet, "A", "F", 24)
	_ = book.SetColWidth(sheet, "G", "I", 22)
	_ = book.SetColWidth(sheet, "J", "J", 60)
	_ = book.SetColVisible(sheet, "K:M", false)
	if e = book.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="fabric-device-preparation.xlsx"`)
	return book.Write(w)
}
func (s *Service) importPreparation(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.blueprint.write", true); e != nil {
		return e
	}
	workspace, e := s.workspace(r.Context(), *iam.Current(r))
	if e != nil {
		return e
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	if e = r.ParseMultipartForm(8 << 20); e != nil {
		return iam.Invalid
	}
	defer r.MultipartForm.RemoveAll()
	file, header, e := r.FormFile("file")
	if e != nil {
		return iam.Invalid
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".xlsx" && ext != ".csv" {
		return taskError("INVALID_PREPARATION_FILE", "请导入从当前页面导出的 XLSX，或保留相同表头的 CSV")
	}
	temp, e := os.CreateTemp("", "fabric-preparation-*")
	if e != nil {
		return e
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if _, e = io.Copy(temp, file); e != nil {
		return e
	}
	if _, e = temp.Seek(0, 0); e != nil {
		return e
	}
	if s.Scanner == nil {
		return iam.Unavailable
	}
	if e = s.Scanner.Scan(r.Context(), temp); e != nil {
		return e
	}
	out := f.FabricPreparationImport{WorkspaceRevision: workspace.Revision, Items: []f.FabricPreparationItem{}, Issues: []struct {
		Message string `json:"message"`
		Row     int    `json:"row"`
	}{}}
	seen := map[uuid.UUID]bool{}
	e = ingestion.Parse(r.Context(), temp.Name(), header.Filename, func(row ingestion.Row) error {
		values := map[string]string{}
		for i, h := range row.Headers {
			if i < len(row.Cells) {
				values[h] = strings.TrimSpace(row.Cells[i].Raw)
			}
		}
		if values[preparationColumns[0]] == "" {
			return nil
		}
		issue := func(message string) {
			out.Issues = append(out.Issues, struct {
				Message string `json:"message"`
				Row     int    `json:"row"`
			}{message, row.Number})
		}
		inputVersion, e := strconv.ParseInt(values[preparationColumns[11]], 10, 64)
		if e != nil || inputVersion != workspace.Revision || values[preparationColumns[12]] != workspace.CmdbRevisionId.String() {
			return &iam.Failure{Status: 409, Code: "PREPARATION_INPUT_CHANGED", Message: "表格不是当前工程输入版本，请重新导出后合并修改"}
		}
		id, e := uuid.Parse(values[preparationColumns[0]])
		if e != nil || seen[id] {
			issue("CI ID 无效或重复，请保留导出时的稳定标识")
			return nil
		}
		seen[id] = true
		revision, e := strconv.ParseInt(values[preparationColumns[10]], 10, 64)
		if e != nil || revision < 0 {
			issue("参数版本无效，请保留导出时的版本")
			return nil
		}
		item := f.FabricPreparationItem{AssetId: id, ExpectedRevision: revision, ManagementHost: textPointer(values[preparationColumns[6]]), SshUsername: textPointer(values[preparationColumns[7]])}
		if raw := values[preparationColumns[8]]; raw != "" {
			port, e := strconv.Atoi(raw)
			if e != nil || port < 1 || port > 65535 {
				issue("SSH 端口应为 1–65535")
				return nil
			}
			item.SshPort = &port
		}
		out.Items = append(out.Items, item)
		return nil
	})
	if e != nil {
		return e
	}
	if len(out.Items) == 0 && len(out.Issues) == 0 {
		return taskError("PREPARATION_COLUMNS_MISSING", "没有识别到导出模板中的设备行，请保留原表头和只读标识列")
	}
	// Resolve all imported IDs through the same fixed CMDB input before showing an applicable preview.
	imported := out.Items
	out.Items = []f.FabricPreparationItem{}
	for start := 0; start < len(imported); start += 200 {
		end := start + 200
		if end > len(imported) {
			end = len(imported)
		}
		ids := []uuid.UUID{}
		for _, v := range imported[start:end] {
			ids = append(ids, v.AssetId)
		}
		assets, e := s.CMDB.FabricDevices(r.Context(), *iam.Current(r), workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, ids)
		if e != nil {
			return e
		}
		if len(assets) != len(ids) {
			return iam.Denied
		}
		for _, a := range assets {
			if !networkDevice(a.AssetType) {
				return iam.Invalid
			}
		}

		prepared, e := s.devicePreparation(r.Context(), *iam.Current(r), workspace, assets)
		if e != nil {
			return e
		}
		byID := map[uuid.UUID]f.FabricDevicePreparation{}
		for _, v := range prepared {
			byID[v.AssetId] = v
		}
		for _, item := range imported[start:end] {
			current := byID[item.AssetId]
			same := func(a, b *string) bool {
				return (a == nil || *a == "") && (b == nil || *b == "") || a != nil && b != nil && *a == *b
			}
			if same(item.ManagementHost, current.ManagementHost) {
				item.ManagementHost = nil
			}
			if same(item.SshUsername, current.SshUsername) {
				item.SshUsername = nil
			}
			port := 22
			if current.SshPort != nil {
				port = *current.SshPort
			}
			if item.SshPort != nil && *item.SshPort == port {
				item.SshPort = nil
			}
			if item.ManagementHost != nil || item.SshUsername != nil || item.SshPort != nil {
				out.Items = append(out.Items, item)
			}
		}
	}
	iam.JSON(w, 200, out)
	return nil
}
