// Package provision owns installation configuration, independently of CMDB facts.
package provision

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

// Catalog is deployment-supplied installation metadata. No credentials or image
// bytes are stored in it. Kickoff freezes the resolved values at readiness time.
type Catalog struct {
	Revision              uuid.UUID  `json:"revision"`
	CompatibilityRevision *uuid.UUID `json:"compatibility_revision"`
	Profiles              []Profile  `json:"profiles"`
}

type Profile struct {
	Name             string                    `json:"name"`
	Revision         uuid.UUID                 `json:"revision"`
	Project          uuid.UUID                 `json:"project_id"`
	Deployment       *uuid.UUID                `json:"deployment_id"`
	ModelRevisions   []uuid.UUID               `json:"model_revision_ids"`
	Groups           map[uuid.UUID][]uuid.UUID `json:"groups"`
	ImageID          uuid.UUID                 `json:"image_ref"`
	ImageDigest      string                    `json:"image_digest"`
	BootScript       string                    `json:"boot_script,omitempty"`
	BootScriptSHA256 string                    `json:"boot_script_sha256,omitempty"`
	KeaSubnetID      int                       `json:"kea_subnet_id,omitempty"`
	ImageSource      string                    `json:"image_source"`
	Architecture     string                    `json:"architecture"`
	BootMethod       string                    `json:"boot_method"`
	ProductionBoot   bool                      `json:"production_network_boot"`
	BootNetwork      string                    `json:"boot_network"`
	TargetDisk       string                    `json:"target_disk"`
	Baseline         map[string]string         `json:"baseline"`
}

type InstallConfig struct {
	FirstBootReportedAt *time.Time                    `json:"first_boot_reported_at,omitempty"`
	FirstBootNICCount   *int                          `json:"first_boot_nic_count,omitempty"`
	DiscoveryTask       *uuid.UUID                    `json:"discovery_task_id,omitempty"`
	Bootstrap           *ubuntuBootstrap              `json:"bootstrap,omitempty"`
	RuntimeRequirements map[string]string             `json:"runtime_requirements,omitempty"`
	AlignmentPlan       *alignmentPlan                `json:"alignment_plan,omitempty"`
	ParameterRevision   *uuid.UUID                    `json:"parameter_revision_id,omitempty"`
	ApprovedSettings    []h.ProvisionAlignmentSetting `json:"approved_settings,omitempty"`
	HostLinks           []h.ProvisionHostLink         `json:"host_links,omitempty"`
	Ref                 uuid.UUID                     `json:"ref"`
	Revision            uuid.UUID                     `json:"revision"`
	Asset               uuid.UUID                     `json:"asset_id"`
	Model               uuid.UUID                     `json:"model_revision_id"`
	Group               *uuid.UUID                    `json:"group_id"`
	Hostname            string                        `json:"hostname"`
	BootMAC             string                        `json:"boot_mac,omitempty"`
	BootPaths           []InstallBootPath             `json:"boot_paths,omitempty"`
	Profile             Profile                       `json:"profile"`
}

type InstallBootPath struct {
	NetworkReleaseID uuid.UUID `json:"network_release_id"`
	DeliveryRevision uuid.UUID `json:"delivery_revision_id"`
	TargetPortID     uuid.UUID `json:"target_port_id"`
	SwitchID         uuid.UUID `json:"switch_id"`
	SwitchPortID     uuid.UUID `json:"switch_port_id"`
	MACs             []string  `json:"known_macs,omitempty"`
}

var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (p Profile) PXEArtifactReferencesValid() bool {
	if !filepath.IsLocal(p.ImageSource) || !digest.MatchString(p.ImageDigest) {
		return false
	}
	if p.BootScript == "" && p.BootScriptSHA256 == "" {
		return strings.EqualFold(filepath.Ext(p.ImageSource), ".iso")
	}
	return filepath.IsLocal(p.BootScript) && digest.MatchString(p.BootScriptSHA256)
}

func LoadCatalog(path string) (*Catalog, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var catalog Catalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, err
	}
	if catalog.Revision == uuid.Nil {
		return nil, fmt.Errorf("Provision catalog requires a revision")
	}
	seen := make(map[uuid.UUID]bool, len(catalog.Profiles))
	for _, p := range catalog.Profiles {
		if p.Revision == uuid.Nil || seen[p.Revision] || p.Project == uuid.Nil ||
			p.ImageID == uuid.Nil || !digest.MatchString(p.ImageDigest) ||
			strings.TrimSpace(p.ImageSource) == "" || strings.TrimSpace(p.Architecture) == "" ||
			strings.TrimSpace(p.BootMethod) == "" || len(p.ModelRevisions) == 0 {
			return nil, fmt.Errorf("invalid Provision profile revision %s", p.Revision)
		}
		seen[p.Revision] = true
	}
	return &catalog, nil
}

func (c *Catalog) Profile(id uuid.UUID, project uuid.UUID, deployment *uuid.UUID) (Profile, bool) {
	if c != nil {
		for _, p := range c.Profiles {
			if p.Revision == id && p.inScope(project, deployment) {
				return p, true
			}
		}
	}
	return Profile{}, false
}

func (p Profile) inScope(project uuid.UUID, deployment *uuid.UUID) bool {
	return p.Project == project && ((p.Deployment == nil && deployment == nil) || (p.Deployment != nil && deployment != nil && *p.Deployment == *deployment))
}

func Freeze(asset, model uuid.UUID, group *uuid.UUID, hostname, bootMAC string, profile Profile) InstallConfig {
	// Group membership is authoring input, not part of the target configuration.
	profile.Groups = nil
	out := InstallConfig{Ref: uuid.NewSHA1(asset, profile.Revision[:]), Asset: asset,
		Model: model, Group: group, Hostname: hostname, BootMAC: bootMAC, Profile: profile}
	out.freezeRevision()
	return out
}

func (config *InstallConfig) BindBootPaths(paths []InstallBootPath) {
	config.BootPaths = paths
	if config.BootMAC == "" {
		// 启动口明确时继承已登记 MAC。多个候选或任一未知时保留现场确认。
		mac := ""
		for _, path := range paths {
			if len(path.MACs) != 1 || mac != "" && mac != path.MACs[0] {
				mac = ""
				break
			}
			mac = path.MACs[0]
		}
		config.BootMAC = mac
	}
	config.freezeRevision()
}

func (config InstallConfig) allowsBootMAC(mac string) bool {
	// 历史配置未冻结端口清单。未知 MAC 的合格端口仍可使用现场确认值。
	return len(config.BootPaths) == 0 || slices.ContainsFunc(config.BootPaths, func(path InstallBootPath) bool {
		return len(path.MACs) == 0 || slices.Contains(path.MACs, mac)
	})
}

func (config *InstallConfig) freezeRevision() {
	config.Revision = uuid.Nil
	raw, _ := json.Marshal(config)
	sum := sha256.Sum256(raw)
	config.Revision = uuid.NewSHA1(config.Ref, sum[:])
}

func (config *InstallConfig) BindImplementation(revision *uuid.UUID, settings []h.ProvisionAlignmentSetting, links []h.ProvisionHostLink) {
	config.ParameterRevision, config.ApprovedSettings, config.HostLinks = revision, settings, links
	config.freezeRevision()
}
