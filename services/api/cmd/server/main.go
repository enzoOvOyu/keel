package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/fabric"
	"keel/services/api/internal/flows"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/knowledge"
	"keel/services/api/internal/kickoff/skill"
	"keel/services/api/internal/lifecycle"
	"keel/services/api/internal/platform/admin"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/platform/ragflow"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/platform/telemetry"
	"keel/services/api/internal/project"
	"keel/services/api/internal/provision"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("startup_failed", "error_code", "STARTUP_FAILED")
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	logger, shutdown, err := telemetry.New(ctx, os.Getenv("KEEL_ENVIRONMENT"))
	if err != nil {
		return err
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(c)
	}()
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("database configuration missing")
	}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	check := func(c context.Context) error {
		var ok bool
		err := pool.QueryRow(c, `SELECT to_regclass('platform.secret_record') IS NOT NULL AND to_regclass('kickoff.job') IS NOT NULL AND (SELECT count(*)=2 FROM pg_extension WHERE extname IN ('btree_gist','pg_trgm'))`).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("foundation migrations missing")
		}
		return nil
	}
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = check(startup)
	cancel()
	if err != nil {
		return err
	}
	version := os.Getenv("KEEL_SECRET_KEY_VERSION")
	if version == "" {
		version = "v1"
	}
	keys := map[string]string{}
	if raw := os.Getenv("KEEL_SECRET_PREVIOUS_KEYS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &keys); err != nil {
			return errors.New("invalid previous keys")
		}
	}
	if keys == nil {
		return errors.New("invalid previous keys")
	}
	keys[version] = os.Getenv("KEEL_SECRET_MASTER_KEY")
	secrets, err := secretstore.New(database.New(pool), version, keys)
	if err != nil {
		return err
	}
	var storageProbe httpapi.Probe
	loadCredential := func(purpose, ref, initial string) (string, error) {
		owner := "storage"
		if purpose == "kestra_password" {
			owner = "flows"
		}
		identity := secretstore.Identity{Purpose: purpose, Scope: "platform", Owner: owner}
		var id uuid.UUID
		var err error
		if ref != "" {
			id, err = uuid.Parse(ref)
		} else if os.Getenv("KEEL_ENVIRONMENT") == "development" && secrets.Available() {
			id, err = secrets.Bootstrap(ctx, identity, []byte(initial))
		} else {
			return "", secretstore.ErrUnavailable
		}
		if err != nil {
			return "", err
		}
		value, err := secrets.Get(ctx, id, identity)
		defer clear(value)
		return string(value), err
	}
	access, accessErr := loadCredential("s3_access_key", os.Getenv("S3_ACCESS_KEY_REF"), os.Getenv("S3_ACCESS_KEY"))
	secret, secretErr := loadCredential("s3_secret_key", os.Getenv("S3_SECRET_KEY_REF"), os.Getenv("S3_SECRET_KEY"))
	if accessErr == nil && secretErr == nil {
		store, storeErr := storage.New(ctx, storage.Config{Endpoint: os.Getenv("S3_ENDPOINT"), Region: os.Getenv("S3_REGION"), Bucket: os.Getenv("S3_BUCKET"), AccessKey: access, SecretKey: secret, PathStyle: os.Getenv("S3_PATH_STYLE") != "false"})
		if storeErr == nil {
			storageProbe = store.Ping
		}
	}
	if storageProbe == nil {
		logger.Warn("storage_unavailable", "error_code", "STORAGE_CONFIGURATION_MISSING")
	}
	logsProbe := func(c context.Context) error {
		for _, endpoint := range []string{os.Getenv("LOKI_URL") + "/ready", os.Getenv("OTEL_HEALTH_URL")} {
			req, err := http.NewRequestWithContext(c, "GET", endpoint, nil)
			if err != nil {
				return err
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 200 {
				return errors.New("logs unavailable")
			}
		}
		return nil
	}
	app := &httpapi.Server{Logger: logger, Database: check, Storage: storageProbe, Logs: logsProbe, Secrets: secrets.Available()}
	publicURL := os.Getenv("KEEL_PUBLIC_URL")
	if publicURL == "" {
		publicURL = "http://localhost:5174"
	}
	identity := &iam.Service{Pool: pool, Secure: os.Getenv("KEEL_ENVIRONMENT") != "development", PublicURL: publicURL}
	policy := egress.Policy{TrustedHosts: map[string]bool{"minio": true}}
	for _, host := range strings.Split(os.Getenv("KEEL_TRUSTED_EGRESS_HOSTS"), ",") {
		if host != "" {
			policy.TrustedHosts[host] = true
		}
	}
	configuration := &admin.Admin{IAM: identity, Secrets: secrets, Policy: policy, LokiURL: os.Getenv("LOKI_URL"), InitialStorage: storage.Config{Endpoint: os.Getenv("S3_ENDPOINT"), Region: os.Getenv("S3_REGION"), Bucket: os.Getenv("S3_BUCKET"), PathStyle: true, AccessKey: access, SecretKey: secret}}
	oidc := &iam.OIDC{IAM: identity, Secrets: secrets, Policy: policy}
	worker := &jobs.Worker{Pool: pool, Logger: logger, Concurrency: 2, Lease: 2 * time.Minute, Handlers: map[string]jobs.Handler{}}
	projects := &project.Service{IAM: identity}
	scanner := os.Getenv("CLAMAV_ADDRESS")
	if scanner == "" {
		scanner = "127.0.0.1:3310"
	}
	cmdbService := &cmdb.Service{IAM: identity, Projects: projects}
	kickoffService := &kickoff.Service{CMDB: cmdbService, IAM: identity, Projects: projects, Store: configuration.ObjectStorage, Scanner: ingestion.ClamAV{Address: scanner}, Worker: worker}
	knowledgeService := &knowledge.Service{IAM: identity, Store: configuration.ObjectStorage, Scanner: ingestion.ClamAV{Address: scanner}}
	cmdbService.TopologyRelease = kickoffService.VerifyTopologyRelease
	cmdbService.FabricRelease = kickoffService.VerifyFabricRelease
	cmdbService.ProvisionRelease = kickoffService.VerifyProvisionRelease
	kickoffService.ProvisionCatalog, err = provision.LoadCatalog(os.Getenv("KEEL_PROVISION_CATALOG_FILE"))
	if err != nil {
		logger.Warn("provision_catalog_unavailable", "error_code", "PROVISION_CATALOG_INVALID")
	}
	kickoffService.Knowledge = knowledgeService
	kickoffService.SkillEnabled = os.Getenv("KEEL_AI_ENABLED") == "true"
	gateway := &aigateway.Service{IAM: identity, Secrets: secrets, Policy: policy, Enabled: os.Getenv("KEEL_AI_ENABLED") == "true"}
	kickoffService.Skill = &skill.Runner{Knowledge: knowledgeService, Gateway: gateway}
	ragURL := os.Getenv("KEEL_RAGFLOW_URL")
	ragKey := os.Getenv("KEEL_RAGFLOW_API_KEY")
	if ragKey == "" {
		ragKey = os.Getenv("KEEL_RAGFLOW_LOCAL_API_KEY")
	}
	ragManagement, _ := ragflow.NewManagement(ragURL, ragKey)
	var rag *ragflow.Client
	if os.Getenv("KEEL_KICKOFF_RAGFLOW_ENABLED") == "true" {
		var datasets map[string]string
		configErr := json.Unmarshal([]byte(os.Getenv("KEEL_RAGFLOW_DATASETS")), &datasets)
		if configErr == nil {
			rag, configErr = ragflow.New(ragflow.Config{URL: ragURL, Key: ragKey,
				KnowledgeVersion: os.Getenv("KEEL_RAGFLOW_KNOWLEDGE_VERSION"), Reranker: os.Getenv("KEEL_RAGFLOW_RERANKER"), Datasets: datasets})
		}
		if configErr != nil {
			logger.Warn("kickoff_ragflow_configuration_invalid", "error_code", ragflow.ErrConfiguration.Error())
		}
		if rag != nil {
			kickoffService.Skill.Retriever = rag
			kickoffService.Skill.OfficialReferences = ragflow.NewOfficialFinder(os.Getenv("KEEL_KICKOFF_OFFICIAL_SEARCH_KEY"),
				strings.Split(os.Getenv("KEEL_KICKOFF_OFFICIAL_SEARCH_HOSTS"), ","))
		}
	}
	worker.Handlers["knowledge_ingest"] = knowledgeService.Ingest
	worker.Handlers["knowledge_pack"] = knowledgeService.Build
	worker.Handlers["import"] = kickoffService.HandleImport
	kestraUsername := os.Getenv("KESTRA_USERNAME")
	if kestraUsername == "" {
		kestraUsername = os.Getenv("KESTRA_ADMIN_USERNAME")
	}
	flowAdapter := &flows.Adapter{BaseURL: os.Getenv("KESTRA_URL"), Username: kestraUsername}
	if flowAdapter.BaseURL != "" {
		credential, err := loadCredential("kestra_password", os.Getenv("KESTRA_PASSWORD_REF"), os.Getenv("KESTRA_ADMIN_PASSWORD"))
		if err != nil {
			return err
		}
		flowAdapter.Password = credential
	}
	flowService := &flows.Service{IAM: identity, Projects: projects, Adapter: flowAdapter, Gateway: gateway, Secrets: secrets, ValidateTargets: cmdbService.ValidateExecutionTargets}
	// A separate development API can serve a worktree without claiming jobs or
	// rewriting shared bootstrap definitions owned by the running application.
	preview := os.Getenv("KEEL_ENVIRONMENT") == "development" && os.Getenv("KEEL_DISABLE_BACKGROUND_WORKERS") == "true"
	if !preview {
		if err = flowService.Bootstrap(ctx); err != nil {
			return err
		}
	}
	keaURL := os.Getenv("KEEL_KEA_CONTROL_URL")
	keaPassword := os.Getenv("KEEL_KEA_PASSWORD")
	if path := os.Getenv("KEEL_KEA_PASSWORD_FILE"); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			keaPassword = strings.TrimSpace(string(data))
		}
	}
	fabricService := &fabric.Service{Kea: &fabric.KeaAdapter{URL: keaURL, Username: "keel", Password: keaPassword}, Worker: worker, IAM: identity, Projects: projects, CMDB: cmdbService, Releases: kickoffService, Receipts: kickoffService, Gateway: gateway, Knowledge: knowledgeService, Execution: flowService.ReadExecution, ExecutionOutputs: flowService.ReadExecutionOutputs, Jobs: flowService, Engineering: flowService, Files: flowService, ZTPKeys: secrets, Store: configuration.ObjectStorage, Scanner: ingestion.ClamAV{Address: scanner}}
	kickoffService.NetworkProfiles = fabricService.KickoffNetworkProfiles
	projects.PurgeResources = func(ctx context.Context, tenant, id uuid.UUID, resources project.PurgeResources) error {
		if err := flowService.PurgeProject(ctx, id); err != nil {
			return err
		}
		if err := fabricService.PurgeProjectBoot(ctx, resources); err != nil {
			return err
		}
		if err := configuration.PurgeProjectObjects(ctx, tenant, id, resources.Objects); err != nil {
			return &iam.Failure{Status: 503, Code: "PROJECT_STORAGE_CLEANUP_FAILED", Message: "Project files could not be removed from object storage"}
		}
		return nil
	}

	cmdbService.FabricDelivery = fabricService.DeliveryProgress
	cmdbService.FabricTopologyDelivery = fabricService.ReadTopologyDelivery
	kickoffService.ProvisionBootDeliveries = fabricService.ProvisionBootDeliveries
	flowService.ValidateRelease = fabricService.ValidateExecutionRelease
	flowService.ValidateArtifact = fabricService.ValidateConfigurationArtifact
	worker.Handlers["fabric"] = fabricService.HandleBackgroundTask
	if !preview {
		go fabricService.Run(ctx)
	}
	provisionService := &provision.Service{ProvisionLoginPublicKey: flowService.ProvisionLoginPublicKey, VerifyProvisionLogin: flowService.VerifyProvisionLogin, HostAddressPrefixes: cmdbService.HostAddressPrefixes, HostAddressPlan: cmdbService.HostAddressPlan, PublishAddressPlan: kickoffService.PublishProvisionIPPlan, Gateway: gateway, PlanningHandoff: kickoffService.ReadProvisionPlanningHandoff, IAM: identity, Projects: projects, Catalog: kickoffService.ProvisionCatalog, Worker: worker,
		InstallInput: kickoffService.ReadProvisionInstallation, Targets: cmdbService.ProvisionTargets, FilterTargets: cmdbService.FilterProvisionMembers, Receipts: kickoffService,
		ValidateLiveTargets:    cmdbService.ValidateExecutionTargets,
		ResolvedObservationIDs: cmdbService.ProvisionResolvedObservationIDs,
		Boot:                   &provision.BootArtifacts{Root: os.Getenv("KEEL_PROVISION_ARTIFACT_ROOT"), Cache: os.Getenv("KEEL_PROVISION_ARTIFACT_CACHE"), PublicURL: os.Getenv("KEEL_PROVISION_BOOT_URL")},
		Flows:                  flowService, CaptureRevision: cmdbService.CaptureEngineeringRevision,
		CommitBaselineFacts: func(ctx context.Context, actor iam.Principal, in provision.BaselineFacts) (cm.CmdbObservationBulkResponse, error) {
			gpus := make([]cmdb.ProvisionGPUFact, 0, len(in.Discovery.GPU))
			for _, gpu := range in.Discovery.GPU {
				gpus = append(gpus, cmdb.ProvisionGPUFact{UUID: gpu.UUID, PCIBDF: gpu.PCIBDF, Name: gpu.Name, Slot: gpu.Slot})
			}
			hardware := make([]cmdb.ProvisionComponentFact, 0, len(in.Discovery.Hardware))
			for _, item := range in.Discovery.Hardware {
				hardware = append(hardware, cmdb.ProvisionComponentFact{ComponentType: item.ComponentType, Source: item.Source,
					Vendor: item.Vendor, Model: item.Model, PartNumber: item.PartNumber, Serial: item.Serial, Slot: item.Slot, PCIBDF: item.PCIBDF, IBGUID: item.IBGUID,
					CapacityBytes: item.CapacityBytes})
			}
			interfaces := make([]cmdb.ProvisionInterfaceFact, 0, len(in.Discovery.Interfaces))
			for _, item := range in.Discovery.Interfaces {
				interfaces = append(interfaces, cmdb.ProvisionInterfaceFact(item))
			}
			return cmdbService.ApplyReviewedProvisionDiscovery(ctx, actor, cmdb.ReviewedProvisionDiscovery{AssetID: in.AssetID, PlanningRevision: in.PlanningRevision, PortBindings: in.PortBindings, FlowID: in.FlowID, ReviewID: in.BaselineID,
				ObservedAt: in.ObservedAt, Serial: in.Discovery.Serial, Manufacturer: in.Discovery.Manufacturer, BootID: in.Discovery.BootID, Software: in.Discovery.Software, GPU: gpus, Hardware: hardware, Interfaces: interfaces})
		},
		VerifyDeliverySnapshot: func(ctx context.Context, actor iam.Principal, revision uuid.UUID, in []provision.DeliveryEvidence) error {
			return cmdbService.VerifyProvisionDeliverySnapshot(ctx, actor, revision, provisionDeliveryEvidence(in))
		},
		CheckDeliveryEvidence: func(ctx context.Context, actor iam.Principal, in []provision.DeliveryEvidence) error {
			return cmdbService.CheckProvisionDeliveryEvidence(ctx, actor, provisionDeliveryEvidence(in))
		},
	}
	worker.Handlers[jobs.KindProvisionBoot] = provisionService.HandleBootPreparation
	worker.Handlers[jobs.KindProvisionBaseline] = provisionService.HandleBaselineCollection
	worker.Handlers[jobs.KindProvisionImplementation] = provisionService.HandleImplementationRun

	provisionService.Hardware, err = provisionHardware(cmdbService, secrets, configuration.ObjectStorage)
	if err != nil {
		return err
	}

	flowService.Firmware = &flows.FirmwareOrchestration{
		CallbackURL: os.Getenv("KEEL_FIRMWARE_CALLBACK_URL"), CallbackToken: os.Getenv("KEEL_FIRMWARE_CALLBACK_TOKEN"),
		AllowHTTP: os.Getenv("KEEL_ENVIRONMENT") == "development", Process: provisionService.ProcessFirmware,
	}
	provisionService.Hardware.ScheduleFirmware = flowService.ScheduleFirmware
	provisionService.Hardware.FirmwareReferences = func(ctx context.Context, actor iam.Principal, id uuid.UUID) ([]httpapi.ProvisionHardwareFlowReference, error) {
		refs, err := flowService.FirmwareReferences(ctx, actor, id)
		if err != nil {
			return nil, err
		}
		out := make([]httpapi.ProvisionHardwareFlowReference, 0, len(refs))
		for _, ref := range refs {
			out = append(out, httpapi.ProvisionHardwareFlowReference{
				DispatchId: ref.DispatchID, DispatchState: ref.DispatchState, Phase: ref.Phase,
				KestraExecutionId: ref.KestraExecutionID, NativeState: ref.NativeState,
			})
		}
		return out, nil
	}

	cmdbService.ProvisionTopologyDelivery = provisionService.ReadTopologyInstallDelivery
	cmdbService.ProvisionSoftwareEvidence = provisionService.TopologyInstallSoftware
	cmdbService.FleetProvision = provisionService.FleetStatus
	validationService := &lifecycle.Service{IAM: identity, Projects: projects, Worker: worker, CMDB: cmdbService,
		Kickoff: kickoffService, Fabric: fabricService, Provision: provisionService,
		TestFlows: flowService,
		ValidateReference: func(ctx context.Context, actor iam.Principal, kind string, id uuid.UUID) error {
			switch kind {
			case "fabric_changeset", "fabric_delivery":
				return fabricService.ValidateLifecycleReference(ctx, actor, kind, id)
			case "provision_operation", "provision_baseline":
				return provisionService.ValidateLifecycleReference(ctx, actor, kind, id)
			case "flows_execution":
				return flowService.ValidateLifecycleReference(ctx, actor, kind, id)
			default:
				return iam.Invalid
			}
		},
	}
	worker.Handlers[jobs.KindLifecycleComparison] = validationService.RunComparison
	worker.Handlers[jobs.KindLifecycleSuite] = validationService.RunProfessionalSuite
	identity.RegisterExtra = func(mux *http.ServeMux) {
		validationService.Register(mux)
		provisionService.Register(mux)
		fabricService.Register(mux)
		flowService.Register(mux)
		configuration.Register(mux)
		knowledgeService.Register(mux)
		kickoff.RegisterRAGFlowDiagnostics(mux, identity, rag, ragManagement)
		kickoff.RegisterRAGFlowEmbedding(mux, identity, ragManagement, gateway)
		oidc.Register(mux)
		projects.Register(mux)
		kickoffService.Register(mux)
		cmdbService.Register(mux)
	}
	app.Register = identity.Register
	if accessErr == nil && secretErr == nil {
		if err := configuration.BootstrapStorage(ctx); err != nil {
			return err
		}
	}
	app.Storage = configuration.StorageHealth
	if !preview {
		go projects.RunDeletions(ctx)
		go func() {
			if err := worker.Run(ctx); err != nil && ctx.Err() == nil {
				logger.ErrorContext(ctx, "job_worker_stopped", "module", "platform", "operation", "job_worker_run", "result", "failure", "error_code", "JOB_WORKER_STOPPED", "reason", err.Error())
			}
		}()
	}
	address := os.Getenv("KEEL_HTTP_ADDR")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{Addr: address, Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 130 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	logger.Info("server_started", "module", "platform", "operation", "startup", "result", "success")
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	c, close := context.WithTimeout(context.Background(), 10*time.Second)
	defer close()
	return server.Shutdown(c)
}

func provisionDeliveryEvidence(in []provision.DeliveryEvidence) []cmdb.ProvisionDeliveryEvidence {
	targets := make([]cmdb.ProvisionDeliveryEvidence, len(in))
	for i, target := range in {
		targets[i] = cmdb.ProvisionDeliveryEvidence(target)
	}
	return targets
}
