package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// 360 组合现有领域查询；独立端点与聚合端点使用同一规则和游标，不另建事实副本。
func (s *Service) asset360(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	sections := []string{"overview", "hardware", "interfaces", "connections", "placement", "identity", "facts", "history"}
	if raw := r.URL.Query().Get("sections"); raw != "" {
		sections = strings.Split(raw, ",")
	}
	allowed := map[string]bool{"overview": true, "hardware": true, "interfaces": true, "connections": true, "placement": true, "identity": true, "facts": true, "history": true, "configuration_refs": true, "runtime_allocation": true, "baseline": true}
	for _, section := range sections {
		if !allowed[section] {
			return iam.Invalid
		}
	}
	// 权限集合在持有事务连接前读取，避免每个分区再从同一有限池申请连接。
	scope, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return e
	}
	r = r.WithContext(context.WithValue(r.Context(), accessScopeKey{"cmdb.assets.read"}, scope))
	tx, e := s.IAM.Pool.BeginTx(r.Context(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return e
	}
	defer tx.Rollback(r.Context())
	overview, e := s.assetOverviewValue(r, tx)
	if e != nil {
		return e
	}
	at := overview.GeneratedAt.UTC()
	values := map[string]any{}
	links := map[string]string{}
	partial := false
	request := func(path string, extra url.Values) *http.Request {
		child := r.Clone(r.Context())
		u := *r.URL
		u.Path = path
		q := url.Values{"limit": {"50"}, "valid_at": {at.Format(time.RFC3339Nano)}, "known_at": {at.Format(time.RFC3339Nano)}}
		for k, v := range extra {
			q[k] = v
		}
		u.RawQuery = q.Encode()
		child.URL = &u
		child.SetPathValue("assetId", id.String())
		child.SetPathValue("ciId", id.String())
		child.SetPathValue("id", "")
		child.SetPathValue("rackId", "")
		return child
	}
	add := func(key string, value any, query *http.Request) {
		values[key] = value
		b, _ := json.Marshal(value)
		var page struct {
			HasMore bool    `json:"has_more"`
			Next    *string `json:"next_cursor"`
		}
		_ = json.Unmarshal(b, &page)
		if page.HasMore && page.Next != nil {
			partial = true
			q := query.URL.Query()
			q.Set("cursor", *page.Next)
			links[key] = "/api/v1" + query.URL.Path + "?" + q.Encode()
		}
	}
	base := "/cmdb/assets/" + id.String()
	for _, section := range sections {
		switch section {
		case "overview":
			values[section] = overview
		case "hardware":
			q := request(base+"/components", nil)
			v, err := s.hardwarePage(q, tx)
			if err != nil {
				return err
			}
			add(section, v, q)
			q = request(base+"/component-expectations", nil)
			expected, err := s.expectationPage(q, tx)
			if err != nil {
				return err
			}
			add("expectations", expected, q)
		case "interfaces":
			for _, kind := range []string{"interfaces", "ports"} {
				q := request(base+"/"+kind, nil)
				v, err := s.endpointPage(q, tx)
				if err != nil {
					return err
				}
				add(kind, v, q)
			}
		case "connections":
			q := request("/cmdb/connections", url.Values{"asset_id": {id.String()}})
			v, err := s.connectionPage(q, tx)
			if err != nil {
				return err
			}
			add(section, v, q)
		case "placement":
			q := request(base+"/placements", nil)
			v, err := s.placementPage(q, tx)
			if err != nil {
				return err
			}
			add(section, v, q)
		case "identity":
			q := request("/cmdb/ci/"+id.String()+"/external-refs", nil)
			v, err := s.externalRefPage(q, tx)
			if err != nil {
				return err
			}
			add(section, v, q)
		case "facts":
			q := request(base+"/observations", url.Values{"field_path": {"all"}})
			v, err := s.observationPage(q, tx)
			if err != nil {
				return err
			}
			add(section, v, q)
		case "history":
			q := request("/cmdb/ci/"+id.String()+"/history", nil)
			params := q.URL.Query()
			params.Del("valid_at")
			q.URL.RawQuery = params.Encode()
			v, err := s.historyPage(q, tx)
			if err != nil {
				return err
			}
			add(section, v, q)
		default:
			authority := "Provision/Fabric"
			if section == "runtime_allocation" {
				authority = "Kubernetes/Slurm"
			}
			if section == "baseline" {
				authority = "Provision"
			}
			values[section] = map[string]string{"state": "unavailable", "reason": "Authoritative module projection is not connected", "authority": authority}
			partial = true
		}
	}
	var projected contract.CmdbAsset360Sections
	b, e := json.Marshal(values)
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, &projected); e != nil {
		return e
	}
	out := contract.CmdbAsset360Response{CiId: id, AssetId: &id, Revision: overview.Asset.Revision, GeneratedAt: at, ValidAt: &at, KnownAt: &at, Sections: projected, Partial: partial, SectionLinks: &links}
	if e = tx.Commit(r.Context()); e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
