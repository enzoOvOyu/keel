package fabric

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/google/shlex"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

const reviewedConfigurationTask = "fabric.switch_commands.v1"

func parseReviewedCommands(script string) ([][]string, error) {
	return parseReviewedCommandsFor(cumulusAdapter, script)
}

func parseReviewedCommandsFor(adapter, script string) ([][]string, error) {
	out := [][]string{}
	for index, line := range strings.Split(script, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		argv, e := shlex.Split(line)
		if e != nil {
			return nil, taskError("COMMAND_SYNTAX", fmt.Sprintf("第%d行命令引号不完整", index+1))
		}
		if nativeCLI(adapter) {
			if !nativeReviewedLine(adapter, argv) {
				return nil, taskError("COMMAND_ADAPTER_UNSUPPORTED", fmt.Sprintf("第%d行不属于所选设备适配器的基线或端口命令", index+1))
			}
			out = append(out, argv)
			continue
		}
		if len(argv) < 2 || argv[0] != "nv" {
			return nil, taskError("COMMAND_ADAPTER_UNSUPPORTED", fmt.Sprintf("第%d行：当前设备适配器执行 NVUE 命令，请以 nv 开头", index+1))
		}
		valid := argv[1] == "set" || argv[1] == "unset" || argv[1] == "show" || (len(argv) >= 3 && argv[1] == "config" && argv[2] == "apply")
		if !valid {
			return nil, taskError("COMMAND_ADAPTER_UNSUPPORTED", fmt.Sprintf("第%d行不属于当前支持的 NVUE 设置、查询或应用命令", index+1))
		}
		out = append(out, argv)
	}
	return out, nil
}
func (s *Service) commandReview(ctx context.Context, p iam.Principal, id uuid.UUID, asset *uuid.UUID) (out f.FabricCommandReview, e error) {
	out = f.FabricCommandReview{Targets: []f.FabricCommandTarget{}, TargetAssetIds: []uuid.UUID{}}
	e = s.IAM.Pool.QueryRow(ctx, `SELECT command_revision,command_digest FROM fabric.configuration_changeset WHERE changeset_id=$1 AND tenant_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4::uuid`, id, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&out.Revision, &out.Digest)
	if e == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if e != nil {
		return
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT asset_id,CASE WHEN asset_id=$3::uuid THEN script ELSE NULL END,CASE WHEN asset_id=$3::uuid THEN commands ELSE NULL END FROM fabric.configuration_command_target WHERE changeset_id=$1 AND revision=$2 AND jsonb_array_length(commands)>0 ORDER BY asset_id`, id, out.Revision, asset)
	if e != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var aid uuid.UUID
		var script *string
		var raw []byte
		if e = rows.Scan(&aid, &script, &raw); e != nil {
			return
		}
		out.TargetAssetIds = append(out.TargetAssetIds, aid)
		if script != nil {
			v := f.FabricCommandTarget{AssetId: aid, Script: *script}
			if e = json.Unmarshal(raw, &v.Commands); e != nil {
				return
			}
			out.Targets = append(out.Targets, v)
		}
	}
	e = rows.Err()
	return
}
func (s *Service) getCommandReview(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	var asset *uuid.UUID
	if v := r.URL.Query().Get("asset_id"); v != "" {
		a, e := uuid.Parse(v)
		if e != nil {
			return iam.Invalid
		}
		asset = &a
	}
	out, e := s.commandReview(r.Context(), *iam.Current(r), id, asset)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) saveCommandReview(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	var in f.FabricCommandWrite
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || (len(in.Targets) == 0 && (in.UseGenerated == nil || !*in.UseGenerated)) || (len(in.Targets) > 0 && in.UseGenerated != nil && *in.UseGenerated) {
		return iam.Invalid
	}
	p := *iam.Current(r)
	values := map[uuid.UUID]f.FabricCommandTarget{}
	var selectedAssets []uuid.UUID
	if in.GeneratedTargetIds != nil {
		selectedAssets = *in.GeneratedTargetIds
	} else if len(in.Targets) > 0 {
		selectedAssets = make([]uuid.UUID, 0, len(in.Targets))
		for _, t := range in.Targets {
			selectedAssets = append(selectedAssets, t.AssetId)
		}
	}
	bindings, e := s.configurationBindings(r.Context(), p, id, selectedAssets)
	if e != nil {
		return e
	}
	if in.UseGenerated != nil && *in.UseGenerated {
		if _, e = s.changeSetSummary(r.Context(), p, id); e != nil {
			return e
		}
		var subset []uuid.UUID
		if in.GeneratedTargetIds != nil {
			subset = *in.GeneratedTargetIds
			if len(subset) == 0 {
				return iam.Invalid
			}
		}
		rows, err := s.IAM.Pool.Query(r.Context(), `SELECT t.asset_id,t.commands FROM fabric.configuration_target t WHERE t.changeset_id=$1 AND t.eligible AND t.status='ready' AND jsonb_array_length(t.commands)>0 AND ($2::uuid[] IS NULL OR t.asset_id=ANY($2)) AND NOT EXISTS(SELECT 1 FROM fabric.configuration_command_target saved JOIN fabric.configuration_changeset c ON c.changeset_id=saved.changeset_id AND c.command_revision=saved.revision WHERE saved.changeset_id=t.changeset_id AND saved.asset_id=t.asset_id) ORDER BY t.asset_id`, id, subset)
		if err != nil {
			return err
		}
		for rows.Next() {
			var aid uuid.UUID
			var raw []byte
			if err = rows.Scan(&aid, &raw); err != nil {
				rows.Close()
				return err
			}
			var commands [][]string
			if err = json.Unmarshal(raw, &commands); err != nil {
				rows.Close()
				return err
			}
			binding, ok := bindings[aid]
			if !ok {
				rows.Close()
				return iam.Denied
			}
			adapter := binding.adapter
			script := renderConfigurationScript(adapter, commands)
			parsed, err := parseReviewedCommandsFor(adapter, script)
			if err != nil {
				rows.Close()
				return err
			}
			values[aid] = f.FabricCommandTarget{AssetId: aid, Script: script, Commands: parsed}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(values) == 0 {
			existing, err := s.commandReview(r.Context(), p, id, nil)
			if err != nil {
				return err
			}
			if existing.Revision != in.ExpectedRevision {
				return iam.Conflict
			}
			iam.JSON(w, 200, existing)
			return nil
		}
	}
	for _, v := range in.Targets {
		if _, exists := values[v.AssetId]; exists {
			return iam.Invalid
		}
		if len(v.Script) > 65536 {
			return iam.Invalid
		}
		binding, ok := bindings[v.AssetId]
		if !ok {
			return iam.Denied
		}
		commands, e := parseReviewedCommandsFor(binding.adapter, v.Script)
		if e != nil {
			return e
		}
		values[v.AssetId] = f.FabricCommandTarget{AssetId: v.AssetId, Script: v.Script, Commands: commands}
	}
	e = s.IAM.Transaction(r, "fabric.configuration.commands.save", id.String(), func(tx pgx.Tx) error {
		var rev int
		var state string
		if e := tx.QueryRow(r.Context(), `SELECT command_revision,state FROM fabric.configuration_changeset WHERE changeset_id=$1 AND tenant_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4::uuid FOR UPDATE`, id, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&rev, &state); e != nil {
			if e == pgx.ErrNoRows {
				return iam.Missing
			}
			return e
		}
		if rev != in.ExpectedRevision || (state != "preview" && state != "approved") {
			return iam.Conflict
		}
		rows, e := tx.Query(r.Context(), `SELECT asset_id,script,commands FROM fabric.configuration_command_target WHERE changeset_id=$1 AND revision=$2`, id, rev)
		if e != nil {
			return e
		}
		for rows.Next() {
			var v f.FabricCommandTarget
			var raw []byte
			if e = rows.Scan(&v.AssetId, &v.Script, &raw); e != nil {
				rows.Close()
				return e
			}
			if _, edited := values[v.AssetId]; !edited {
				if e = json.Unmarshal(raw, &v.Commands); e != nil {
					rows.Close()
					return e
				}
				values[v.AssetId] = v
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		ids := []uuid.UUID{}
		for id := range values {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })

		// Compare all submitted scripts in one bounded query, not one query per device.
		originalRows, e := tx.Query(r.Context(), `SELECT asset_id,commands FROM fabric.configuration_target WHERE changeset_id=$1 AND asset_id=ANY($2)`, id, ids)
		if e != nil {
			return e
		}
		count, manual := 0, false
		for originalRows.Next() {
			var aid uuid.UUID
			var raw []byte
			var original [][]string
			if e = originalRows.Scan(&aid, &raw); e != nil {
				originalRows.Close()
				return e
			}
			if e = json.Unmarshal(raw, &original); e != nil {
				originalRows.Close()
				return e
			}
			count++
			v := values[aid]
			filtered := [][]string{}
			for _, cmd := range v.Commands {
				if len(cmd) >= 3 && cmd[1] == "config" && cmd[2] == "apply" {
					continue
				}
				filtered = append(filtered, cmd)
			}
			if len(v.Commands) > 0 && !reflect.DeepEqual(filtered, original) {
				manual = true
			}
		}
		e = originalRows.Err()
		originalRows.Close()
		if e != nil {
			return e
		}
		if count != len(ids) {
			return iam.Denied
		}

		canonical := []f.FabricCommandTarget{}
		for _, id := range ids {
			canonical = append(canonical, values[id])
		}
		digest := base64.RawURLEncoding.EncodeToString(iam.Digest(string(jsonBytes(canonical))))
		rev++
		if _, e = tx.Exec(r.Context(), `INSERT INTO fabric.configuration_command_revision(changeset_id,revision,digest,authored_by)VALUES($1,$2,$3,$4)`, id, rev, digest, p.UserID); e != nil {
			return e
		}
		records := [][]any{}
		for _, v := range canonical {
			records = append(records, []any{id, rev, v.AssetId, v.Script, jsonBytes(v.Commands)})
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"fabric", "configuration_command_target"}, []string{"changeset_id", "revision", "asset_id", "script", "commands"}, pgx.CopyFromRows(records)); e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET command_revision=$2,command_digest=$3,state='preview',approved_by=NULL,risk=CASE WHEN $4 THEN 'high' ELSE risk END WHERE changeset_id=$1`, id, rev, digest, manual)
		iam.Audit(r, nil, map[string]any{"command_revision": rev, "digest": digest, "targets": len(ids)})
		return e
	})
	if e != nil {
		return e
	}
	out, e := s.commandReview(r.Context(), p, id, nil)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) listConfigurationTargets(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	p := *iam.Current(r)
	// Header access is checked without materializing the full target collection.
	if _, e = s.changeSetSummary(r.Context(), p, id); e != nil {
		return e
	}
	after, limit, e := ztpPage(r)
	if e != nil {
		return e
	}
	status, search := r.URL.Query().Get("status"), r.URL.Query().Get("q")
	var asset *uuid.UUID
	if raw := r.URL.Query().Get("asset_id"); raw != "" {
		value, e := uuid.Parse(raw)
		if e != nil || value == uuid.Nil {
			return iam.Invalid
		}
		asset = &value
	}
	out := f.FabricConfigTargetPage{Items: []f.FabricConfigTarget{}, Counts: map[string]int{}}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT status,count(*) FROM fabric.configuration_target WHERE changeset_id=$1 AND ($2::uuid IS NULL OR asset_id=$2) GROUP BY status`, id, asset)
	if e != nil {
		return e
	}
	for rows.Next() {
		var st string
		var n int
		if e = rows.Scan(&st, &n); e != nil {
			rows.Close()
			return e
		}
		out.Counts[st] = n
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	const targetFilter = ` WHERE changeset_id=$1 AND ($2='' OR status=$2) AND ($3='' OR asset_id::text=lower($3) OR strpos(lower(display_name),lower($3))>0) AND ($4::uuid IS NULL OR asset_id=$4)`
	if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT count(*) FROM fabric.configuration_target`+targetFilter, id, status, search, asset).Scan(&out.Total); e != nil {
		return e
	}
	bindings, e := s.configurationBindings(r.Context(), *iam.Current(r), id, nil)
	if e != nil {
		return e
	}
	rows, e = s.IAM.Pool.Query(r.Context(), `SELECT `+configurationTargetJSON+` FROM fabric.configuration_target t`+targetFilter+` AND asset_id>$5 ORDER BY asset_id LIMIT $6`, id, status, search, asset, after, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v f.FabricConfigTarget
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		restoreUnchangedTargetCommands(bindings[v.AssetId].adapter, &v)
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		v := ztpPageBinding(r) + "." + out.Items[len(out.Items)-1].AssetId.String()
		out.NextCursor = &v
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) resolveConfigurationBinding(r *http.Request, id uuid.UUID, taskKey string) (fl.FlowBinding, error) {
	if s.Jobs == nil {
		return fl.FlowBinding{}, iam.Unavailable
	}
	p := *iam.Current(r)
	batches, _, e := s.configurationBatches(r.Context(), p, id, taskKey == configurationTask)
	if e != nil {
		return fl.FlowBinding{}, e
	}
	if len(batches) == 0 {
		return fl.FlowBinding{}, taskError("NO_CONFIGURATION_TARGETS", "没有可执行的目标设备，请先补充连接信息或核查设备适用性")
	}
	parameters := map[string]any{}
	_ = json.Unmarshal(jsonBytes(batches[0].Parameters), &parameters)
	def, binding, e := s.Jobs.TaskBinding(r.Context(), p, taskKey, parameters)
	if e != nil {
		return binding, e
	}
	if def.Domain != "fabric" {
		return binding, iam.Denied
	}
	return binding, nil
}
func (s *Service) updateConfigurationConnection(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	var in f.FabricConfigurationConnectionWrite
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	p := *iam.Current(r)
	e = s.IAM.Transaction(r, "fabric.configuration.connection", id.String(), func(tx pgx.Tx) error {
		var state string
		if e := tx.QueryRow(r.Context(), `SELECT state FROM fabric.configuration_changeset WHERE changeset_id=$1 AND tenant_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4::uuid FOR UPDATE`, id, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&state); e != nil {
			return e
		}
		if state != "preview" && state != "approved" {
			return iam.Conflict
		}
		for _, v := range in.Targets {
			if v.Host == "" || v.Username == "" || v.Port < 1 || v.Port > 65535 {
				return iam.Invalid
			}
			tag, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_target SET host=$3,username=$4,port=$5,
				module_issues=(SELECT coalesce(jsonb_agg(issue ORDER BY ord),'[]'::jsonb)
					FROM jsonb_array_elements(coalesce(module_issues,'[]'::jsonb)) WITH ORDINALITY i(issue,ord)
					WHERE issue->>'code' NOT IN ('DEVICE_MANAGEMENT_ADDRESS_REQUIRED','DEVICE_SSH_USER_REQUIRED'))
				WHERE changeset_id=$1 AND asset_id=$2`, id, v.AssetId, v.Host, v.Username, v.Port)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return iam.Missing
			}
		}
		_, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET ssh_private_key_secret=coalesce($2,ssh_private_key_secret),state='preview',approved_by=NULL WHERE changeset_id=$1`, id, in.SshPrivateKeySecret)
		return e
	})
	if e != nil {
		return e
	}
	out, e := s.changeSetSummary(r.Context(), p, id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}

var reviewedCommandToken = regexp.MustCompile(`^[a-zA-Z0-9_./:=,@+%-]+$`)

// 批量采用时逐设备保存自己的命令，不把某台的Hostname/端口/Router ID复制给整组。
func generatedConfigurationScript(commands [][]string) string {
	return renderConfigurationScript(cumulusAdapter, commands)
}

func renderConfigurationScript(adapter string, commands [][]string) string {
	lines := []string{}
	hasApply := false
	for _, command := range commands {
		if len(command) >= 3 && command[1] == "config" && command[2] == "apply" {
			hasApply = true
		}
		args := []string{}
		for _, arg := range command {
			if reviewedCommandToken.MatchString(arg) {
				args = append(args, arg)
			} else {
				args = append(args, "'"+strings.ReplaceAll(arg, "'", "'\\''")+"'")
			}
		}
		lines = append(lines, strings.Join(args, " "))
	}
	if len(lines) > 0 && !hasApply && adapter == cumulusAdapter {
		lines = append(lines, "nv config apply --assume-yes")
	}
	return strings.Join(lines, "\n")
}
