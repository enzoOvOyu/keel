package provision

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"io"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

var archiveHTTP = &http.Client{Timeout: 12 * time.Second}

type pinnedPackage struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
	Suite        string `json:"suite"`
	Digest       string `json:"sha256"`
	File         string `json:"file"`
	URL          string `json:"url,omitempty"`
	Mirror       string `json:"mirror,omitempty"`
}

func archiveArch(raw string) string {
	switch raw {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	}
	return raw
}
func ubuntuSuite(os string) string {
	os = strings.ToLower(os)
	for k, version := range map[string]string{"noble": "24.04", "resolute": "26.04"} {
		if os == k || strings.Contains(os, "ubuntu") && (strings.Contains(os, version) || strings.Contains(os, k)) {
			return k
		}
	}
	return ""
}
func fetchArchive(ctx context.Context, q url.Values, out any) error {
	base := os.Getenv("KEEL_UBUNTU_CATALOG_URL")
	if base == "" {
		base = "http://ubuntu-repository:8090"
	}
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/catalog?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := archiveHTTP.Do(req)
	if err != nil {
		return businessFailure(503, "UBUNTU_CATALOG_UNAVAILABLE", "无法读取本地已签名软件源")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return businessFailure(res.StatusCode, "UBUNTU_CATALOG_UNAVAILABLE", "发行版或架构不可用，或首轮官方索引同步尚未完成")
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}
func (s *Service) ubuntuCatalog(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "provision.read")
	if e != nil {
		return e
	}
	id, e := iam.ID(r, "batch_id")
	if e != nil {
		return e
	}
	var architectures, images []string
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT array_agg(DISTINCT coalesce(t.config#>>'{profile,architecture}','')),array_agg(DISTINCT coalesce(t.config#>>'{profile,baseline,os}','')) `+targetJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4 GROUP BY b.batch_id`, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&architectures, &images)
	if e != nil {
		return visibleRowError(e)
	}
	q := r.URL.Query()
	arch := archiveArch(q.Get("architecture"))
	if arch == "" && len(architectures) == 1 {
		arch = archiveArch(architectures[0])
	}
	if !slices.ContainsFunc(architectures, func(v string) bool { return archiveArch(v) == arch }) {
		return iam.Invalid
	}
	q.Set("architecture", arch)
	if q.Get("suite") == "" && len(images) == 1 {
		q.Set("suite", ubuntuSuite(images[0]))
	}
	if q.Get("suite") == "" {
		return businessFailure(422, "UBUNTU_SUITE_REQUIRED", "选择与目标镜像对应的 Ubuntu 发行版")
	}
	var out h.ProvisionUbuntuCatalog
	if e = fetchArchive(r.Context(), q, &out); e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}

// APT 在实际目标上执行同一版签名索引的依赖求解，主包另外固定内容摘要。
func resolvePackage(ctx context.Context, t implementationTarget, p h.ProvisionImplementationPackage) (pinnedPackage, error) {
	arch, suite := archiveArch(t.architecture), ubuntuSuite(t.imageOS)
	if p.Architecture != nil && arch != *p.Architecture {
		return pinnedPackage{}, businessFailure(422, "PACKAGE_ARCHITECTURE", "所选包与装机架构不一致："+p.Name)
	}
	if p.SourceSuite != nil {
		if suite != "" && suite != *p.SourceSuite {
			return pinnedPackage{}, businessFailure(422, "PACKAGE_SUITE", "所选包与镜像发行版不一致："+p.Name)
		}
		suite = *p.SourceSuite
	}
	if suite == "" {
		return pinnedPackage{}, businessFailure(422, "PACKAGE_SUITE", "请为软件包选择镜像对应的官方发行版："+p.Name)
	}
	q := url.Values{"architecture": {arch}, "suite": {suite}, "exact": {p.Name}, "version": {p.Version}, "limit": {"2"}}
	if p.SourceSha256 != nil {
		q.Set("sha256", *p.SourceSha256)
	}
	var response struct {
		Items []pinnedPackage `json:"items"`
	}
	if e := fetchArchive(ctx, q, &response); e != nil {
		return pinnedPackage{}, e
	}
	if len(response.Items) != 1 {
		return pinnedPackage{}, businessFailure(422, "PACKAGE_NOT_IN_ARCHIVE", "当前发行版和架构的官方索引没有唯一匹配："+p.Name+"="+p.Version)
	}
	item := response.Items[0]
	if item.Name != p.Name || item.Version != p.Version || len(item.Digest) != 64 {
		return pinnedPackage{}, iam.Conflict
	}
	mirror := strings.TrimRight(os.Getenv("KEEL_UBUNTU_REPO_PUBLIC_URL"), "/")
	if mirror != "" {
		item.Mirror = mirror + "/" + arch
		item.URL = item.Mirror + "/" + item.File
	}
	return item, nil
}

func resolveWorkbenchPackages(ctx context.Context, groups []h.ProvisionImplementationGroup, targets map[uuid.UUID]implementationTarget) error {
	cache := map[string]pinnedPackage{}
	for _, g := range groups {
		for _, id := range g.TargetIds {
			t := targets[id]
			selected := effectiveGroup(g, id).Packages
			want := map[string]h.ProvisionImplementationPackage{}
			for _, p := range selected {
				want[p.Name] = p
			}
			for _, baseline := range t.settings {
				if baseline.Kind != "driver_package" && baseline.Kind != "software_package" {
					continue
				}
				old, ok := want[baseline.Name]
				if ok && old.Version != baseline.Value {
					return businessFailure(422, "PACKAGE_BASELINE_CONFLICT", baseline.Name+" 已有不同的已发布版本")
				}
				if !ok {
					want[baseline.Name] = h.ProvisionImplementationPackage{Name: baseline.Name, Version: baseline.Value}
				}
			}
			t.official = map[string]pinnedPackage{}
			for _, pkg := range want {
				key := jsonText([]any{t.architecture, t.imageOS, pkg})
				item, ok := cache[key]
				if !ok {
					var err error
					item, err = resolvePackage(ctx, t, pkg)
					if err != nil {
						return err
					}
					cache[key] = item
				}
				t.official[pkg.Name] = item
			}
			targets[id] = t
		}
	}
	return nil
}
