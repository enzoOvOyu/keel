// Package ports 定义 Kickoff 与 CMDB/消费者的应用服务边界。
// 接口由后续业务步骤实现并在启动处装配，不提供假实现或跨模块私有表访问。
package ports

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoffclient"
)

// PublishedReleaseReader 仅返回已发布且当前主体仍有权读取的精确版本。
// 实现必须核查租户/项目/部署、consumer 对应 release_type、CMDB/IPAM revision
// 和成员 hash；不接受 latest、不从草稿伪造发布，不由 CMDB 查询 Kickoff 私有表。
type PublishedReleaseReader interface {
	ReadPublished(context.Context, iam.Principal, ReleaseBinding) (kickoffclient.KickoffRelease, error)
}

type ReleaseBinding struct {
	Scope            kickoffclient.KickoffScope
	ReleaseID        uuid.UUID
	Consumer         kickoffclient.ConsumerReceiptConsumerModule
	CMDBRevisionID   uuid.UUID
	IPPlanRevisionID *uuid.UUID
}

// ConsumerReceipts 在应用装配时绑定可信消费者身份，不暴露浏览器回执写入 API。
// 实现需复核 release_type、consumed_revision、scope；同 key 同内容重放，异内容冲突。
// RetryDelivery 只重试已有失败投递，不生成 accepted；未部署消费者保持未消费。
type ConsumerReceipts interface {
	Record(context.Context, iam.Principal, string, kickoffclient.ConsumerReceipt) error
	RetryDelivery(context.Context, iam.Principal, uuid.UUID, string) error
}

// CMDBPlanning 是首个正式写入闭环需要的最小事务接口。
// tx 由应用编排开启并最终提交，领域实现不得自行 commit/rollback；事实、项目关联、
// provenance、Outbox 和 Kickoff chunk checkpoint 才能共享一个原子边界。
// 可信导入证据由 ImportEvidence 提供；不能把来源伪装为 manual 或绕过原领域权限。
// 此接口仅覆盖规划创建；型号/关系等仍调用 CMDB 对应公开领域服务，不落入通用 JSON 写库。
type CMDBPlanning interface {
	ValidatePlanning(context.Context, iam.Principal, cmdbclient.CmdbPlanningBatch) (cmdbclient.CmdbPlanningValidation, error)
	CommitPlanning(context.Context, pgx.Tx, iam.Principal, ImportEvidence, cmdbclient.CmdbPlanningBatch) (cmdbclient.CmdbPlanningBatchResult, error)
}

type ImportEvidence struct {
	ImportID         uuid.UUID
	ChunkID          uuid.UUID
	DecisionID       uuid.UUID
	SourceRevisionID uuid.UUID
	EvidenceIDs      []uuid.UUID
	IdempotencyKey   string
}

// CMDBRevisions 用于发布前固定编制事实；不依赖已发布 Release，避免循环门禁。
type CMDBRevisions interface {
	Capture(context.Context, iam.Principal, string, cmdbclient.CmdbRevisionCreate) (cmdbclient.CmdbRevisionResponse, error)
	Read(context.Context, iam.Principal, uuid.UUID) (cmdbclient.CmdbRevisionResponse, error)
}

// ImportLookup is a bounded batch query. Display names are suggestions, never CI identity.
type ImportLookup struct {
	ItemID          string     `json:"item_id"`
	AssetID         *uuid.UUID `json:"asset_id"`
	Name            string     `json:"name"`
	AssetType       string     `json:"asset_type"`
	AssetSubtype    string     `json:"asset_subtype"`
	Serial          string     `json:"serial"`
	Manufacturer    string     `json:"manufacturer"`
	ModelName       string     `json:"model_name"`
	ModelRevisionID *uuid.UUID `json:"model_revision_id"`
	PlanningKey     string     `json:"planning_key"`
	RackResourceKey string     `json:"rack_resource_key,omitempty"`
}
type ImportMatch struct {
	Assigned       map[uuid.UUID]bool     `json:"assigned"`
	ManufacturerID *uuid.UUID             `json:"manufacturer_id"`
	ModelNames     map[string]string      `json:"model_names"`
	ItemID         string                 `json:"item_id"`
	Assets         []cmdbclient.CmdbAsset `json:"assets"`
	Models         []uuid.UUID            `json:"models"`
}
type ImportChange struct {
	Patch                       *cmdbclient.CmdbAssetPatch
	Identity                    *cmdbclient.CmdbIdentityKey
	ProjectID                   uuid.UUID
	DeploymentID                *uuid.UUID
	Asset                       *cmdbclient.CmdbAssetCreate
	TargetID                    *uuid.UUID
	ExpectedRevision            int64
	ModelRevisionID             *uuid.UUID
	Assign                      bool
	PlanningSpare               bool
	ReuseUnchangedPlanningAsset bool
}
type ImportResult struct {
	ConnectionPlanningApplied bool `json:"-"`
	SkippedModelRevisionID    *uuid.UUID
	Revisions                 map[string]int64
	CIID                      uuid.UUID
	Revision                  int64
}
type CMDBImports interface {
	LookupImports(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, []ImportLookup) ([]ImportMatch, error)
	ApplyImport(context.Context, pgx.Tx, iam.Principal, ImportEvidence, ImportChange) (ImportResult, error)
}

type ImportRelationQuery struct {
	GeneratedPlanning                                     bool
	ParentName, AssemblyTemplatePath                      string
	RackPlanningKey, RackResourceKey                      string
	Action                                                string
	EndpointName, PortKind, InterfaceKind, NetworkPurpose string
	SupportedSpeeds                                       []int
	MAC                                                   *string
	ItemID                                                string
	Kind                                                  string
	AssetName, RackName, EndpointA, EndpointB             string
	EndpointAScope, EndpointBScope                        EndpointScope
	SourceEndpointOwners                                  [2]string
	AssetID, RackID                                       *uuid.UUID
	UStart, UHeight                                       float64
	MountingFace                                          string

	PortPlanning *cmdbclient.CmdbPlannedPortTopology
}
type ImportRelationPlan struct {
	// A generated port may fill missing catalog capabilities on this existing planned CI.
	EnrichPortID   *uuid.UUID   `json:"enrich_port_id,omitempty"`
	EndpointOwners [2]uuid.UUID `json:"-"`
	// Set only when executing a confirmed planning candidate.
	NewPlanningCableName  string                           `json:"-"`
	NewConnectionPlanning map[string]string                `json:"-"`
	ParentAssetID         *uuid.UUID                       `json:"parent_asset_id,omitempty"`
	AssemblyTemplatePath  string                           `json:"assembly_template_path,omitempty"`
	SourceEndpoints       []SourceEndpoint                 `json:"source_endpoints,omitempty"`
	Action                string                           `json:"action,omitempty"`
	Previous              string                           `json:"previous,omitempty"`
	EndPlacementID        *uuid.UUID                       `json:"end_placement_id,omitempty"`
	EndPlacementRevision  int64                            `json:"end_placement_revision,omitempty"`
	EndConnectionID       *uuid.UUID                       `json:"end_connection_id,omitempty"`
	EndConnectionRevision int64                            `json:"end_connection_revision,omitempty"`
	NoChangeCIID          *uuid.UUID                       `json:"no_change_ci_id,omitempty"`
	OwnerID               *uuid.UUID                       `json:"owner_id,omitempty"`
	Port                  *cmdbclient.CmdbPortRecord       `json:"port,omitempty"`
	Interface             *cmdbclient.CmdbInterfaceRecord  `json:"interface,omitempty"`
	Placement             *cmdbclient.CmdbPlacementCreate  `json:"placement,omitempty"`
	Connection            *cmdbclient.CmdbConnectionCreate `json:"connection,omitempty"`
	Revisions             map[string]int64                 `json:"revisions"`
	Issue                 string                           `json:"issue,omitempty"`
	Summary               string                           `json:"summary"`

	PortPlanning *cmdbclient.CmdbPlannedPortTopology `json:"port_planning,omitempty"`
}
type CMDBImportRelations interface {
	PlanImportRelations(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, []ImportRelationQuery) (map[string]ImportRelationPlan, error)
	ApplyImportRelation(context.Context, pgx.Tx, iam.Principal, ImportEvidence, uuid.UUID, *uuid.UUID, ImportRelationPlan) (ImportResult, error)
}

type CMDBImportBaseline interface {
	CaptureImportBaseline(context.Context, pgx.Tx, iam.Principal, uuid.UUID, *uuid.UUID) (uuid.UUID, error)
}
