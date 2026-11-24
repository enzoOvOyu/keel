package fabric

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (s *Service) registerZTP(m *http.ServeMux) {
	for pattern, h := range map[string]iam.Handler{"GET /fabric/ztp/profiles": s.listZTPProfiles, "POST /fabric/ztp/profiles": s.saveZTPProfile, "PUT /fabric/ztp/profiles/{profile_id}": s.saveZTPProfile, "GET /fabric/ztp/batches": s.listZTPBatches, "POST /fabric/ztp/batches": s.createZTPBatch, "GET /fabric/ztp/batches/{batch_id}": s.getZTPBatch, "POST /fabric/ztp/batches/{batch_id}/dhcp-publication": s.recordDHCP, "POST /fabric/ztp/batches/{batch_id}/kea-publication": s.publishKeaBatch} {
		s.IAM.Route(m, strings.Replace(pattern, " /", " /api/v1/", 1), "", h)
	}
	s.IAM.Public(m, "GET /api/v1/fabric/bootstrap/{token}", s.downloadBootstrap)
	s.IAM.Public(m, "POST /api/v1/fabric/bootstrap/{token}/callback", s.bootstrapCallback)
}

const ztpProfileJSON = `jsonb_strip_nulls(to_jsonb(p)-ARRAY['tenant_id','project_id','created_by'])`

func (s *Service) ztpProfile(ctx context.Context, p iam.Principal, id uuid.UUID, rev int) (out f.FabricZTPProfile, err error) {
	var b []byte
	err = s.IAM.Pool.QueryRow(ctx, `SELECT `+ztpProfileJSON+` FROM fabric.ztp_profile_revision p WHERE tenant_id=$1 AND project_id=$2 AND profile_id=$3 AND revision=$4`, p.TenantID, p.ProjectID, id, rev).Scan(&b)
	if err == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	return
}
func (s *Service) saveZTPProfile(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	var in f.FabricZTPProfileWrite
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.ChangeNote) == "" || in.ExpectedRevision < 0 {
		return iam.Invalid
	}
	p := *iam.Current(r)
	if err := validateZTPBootVersion(in.BootVersion); err != nil {
		return err
	}
	out := nativeZTPProfile(p)
	if in.FileRef != nil {
		if s.Files == nil {
			return iam.Unavailable
		}
		file, content, err := s.Files.ReadNamespaceFile(r.Context(), p, *in.FileRef)
		if err != nil {
			return err
		}
		if len(content) > 8<<20 || !strings.HasPrefix(string(content), "#!") || !strings.Contains(string(content), "CUMULUS-AUTOPROVISIONING") || file.Revision == nil || file.Sha256 == nil {
			return taskError("INVALID_CUMULUS_BOOTSTRAP", "Select a script with a shebang and CUMULUS-AUTOPROVISIONING marker (up to 8 MiB)")
		}
		kind := f.FabricZTPProfileSourceKind("flows")
		out.FileRef, out.FilePath, out.FileRevision, out.Sha256, out.SourceKind = *in.FileRef, file.Path, *file.Revision, *file.Sha256, &kind
	}
	id := uuid.New()
	var e error
	if r.PathValue("profile_id") != "" {
		id, e = iam.ID(r, "profile_id")
		if e != nil {
			return e
		}
	}
	out.ProfileId, out.Name, out.ChangeNote, out.BootVersion = id, strings.TrimSpace(in.Name), in.ChangeNote, in.BootVersion
	e = s.IAM.Transaction(r, "fabric.ztp.profile.save", id.String(), func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, id.String()); e != nil {
			return e
		}
		var latest int
		e := tx.QueryRow(r.Context(), `SELECT coalesce(max(revision),0) FROM fabric.ztp_profile_revision WHERE profile_id=$1 AND tenant_id=$2 AND project_id=$3`, id, p.TenantID, p.ProjectID).Scan(&latest)
		if e != nil {
			return e
		}
		if latest != in.ExpectedRevision {
			return iam.Conflict
		}
		if r.Method == "PUT" && latest == 0 {
			return iam.Missing
		}
		out.Revision, out.CreatedAt = int64(latest+1), time.Now().UTC()
		var boot []byte
		if out.BootVersion != nil {
			boot = jsonBytes(out.BootVersion)
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO fabric.ztp_profile_revision(profile_id,revision,tenant_id,project_id,name,file_ref,file_path,file_revision,sha256,change_note,created_by,created_at,source_kind,boot_version)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, id, out.Revision, p.TenantID, p.ProjectID, out.Name, out.FileRef, out.FilePath, out.FileRevision, out.Sha256, out.ChangeNote, p.UserID, out.CreatedAt, *out.SourceKind, boot)
		iam.Audit(r, nil, map[string]any{"profile_id": id, "revision": out.Revision, "sha256": out.Sha256})
		return e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}

func nativeZTPProfile(p iam.Principal) f.FabricZTPProfile {
	sum := fmt.Sprintf("%x", builtinBootstrapDigest())
	kind := f.FabricZTPProfileSourceKind("builtin")
	return f.FabricZTPProfile{
		ProfileId: uuid.NewSHA1(uuid.NameSpaceURL, []byte("keel:ztp:cumulus:"+p.ProjectID.String()+":"+sum)),
		Revision:  1, Name: "Keel Cumulus 原生接入", FileRef: "keel://fabric/bootstrap/cumulus-v2",
		FilePath: "builtin/cumulus-bootstrap-v2.py", FileRevision: 1, Sha256: sum,
		ChangeNote: "Built-in device-local bootstrap", SourceKind: &kind,
	}
}

func validateZTPBootVersion(boot *f.FabricZTPBootVersion) error {
	if boot == nil {
		return nil
	}
	switch boot.Mode {
	case "cumulus":
		if boot.ImageUrl != nil {
			return iam.Invalid
		}
	case "onie":
		u, err := url.Parse(configurationString(boot.ImageUrl))
		if !nonempty(boot.NosVersion) || err != nil || u.Host == "" || u.User != nil ||
			(u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "tftp") {
			return taskError("ZTP_IMAGE_REQUIRED", "Set the target NOS version and a reachable HTTP, HTTPS or TFTP installer URL")
		}
	default:
		return iam.Invalid
	}
	return nil
}
func ztpPage(r *http.Request) (uuid.UUID, int, error) {
	after := uuid.Nil
	var e error
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		parts := strings.SplitN(raw, ".", 2)
		if len(parts) != 2 || parts[0] != ztpPageBinding(r) {
			return after, 0, iam.Conflict
		}
		after, e = uuid.Parse(parts[1])
		if e != nil {
			return after, 0, iam.Invalid
		}
	}
	limit := 25
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, e = strconv.Atoi(raw)
		if e != nil || limit < 1 || limit > 200 {
			return after, 0, iam.Invalid
		}
	}
	return after, limit, nil
}
func (s *Service) listZTPProfiles(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	after, limit, e := ztpPage(r)
	if e != nil {
		return e
	}
	p := iam.Current(r)
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+ztpProfileJSON+` FROM(SELECT DISTINCT ON(profile_id) * FROM fabric.ztp_profile_revision WHERE tenant_id=$1 AND project_id=$2 AND profile_id>$3 ORDER BY profile_id,revision DESC)p ORDER BY profile_id LIMIT $4`, p.TenantID, p.ProjectID, after, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := f.FabricZTPProfilePage{Items: []f.FabricZTPProfile{}}
	for rows.Next() {
		var raw []byte
		var v f.FabricZTPProfile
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
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		v := ztpPageBinding(r) + "." + out.Items[len(out.Items)-1].ProfileId.String()
		out.NextCursor = &v
	}
	iam.JSON(w, 200, out)
	return nil
}

func ztpPageBinding(r *http.Request) string {
	p := iam.Current(r)
	return base64.RawURLEncoding.EncodeToString(iam.Digest(r.URL.Path + p.UserID.String() + p.ProjectID.String() + depString(p.DeploymentID) + r.URL.Query().Get("limit") + r.URL.Query().Get("status") + r.URL.Query().Get("q")))
}
