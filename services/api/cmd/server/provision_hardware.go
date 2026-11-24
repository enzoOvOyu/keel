package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"

	"keel/services/api/internal/cmdb"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/provision"
	"keel/services/api/internal/provision/redfish"
)

func provisionHardware(facts *cmdb.Service, secrets secretstore.SecretStore, objects func(context.Context) (storage.ObjectStore, error)) (*provision.HardwareService, error) {
	endpoints := map[string][]string{}
	if raw := os.Getenv("KEEL_PROVISION_BMC_PROJECT_ENDPOINTS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &endpoints); err != nil {
			return nil, errors.New("invalid Provision BMC project endpoint configuration")
		}
	}
	var policy redfish.Policy
	for key, hosts := range endpoints {
		for i, host := range hosts {
			hosts[i] = strings.ToLower(strings.TrimSpace(host))
		}
		endpoints[key] = hosts
		policy.Hosts = append(policy.Hosts, hosts...)
	}
	if path := os.Getenv("KEEL_PROVISION_BMC_CA_FILE"); path != "" {
		pem, err := os.ReadFile(path)
		if err != nil {
			return nil, errors.New("Provision BMC CA configuration unavailable")
		}
		policy.CAPEM = pem
	}
	simulator := os.Getenv("KEEL_PROVISION_SIM") == "true"
	if simulator && os.Getenv("KEEL_ENVIRONMENT") != "development" {
		return nil, errors.New("Provision SIM requires a development deployment")
	}
	if simulator {
		for _, authority := range policy.Hosts {
			host, _, err := net.SplitHostPort(authority)
			if err != nil || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
				return nil, errors.New("Provision SIM endpoints must be local loopback addresses with an explicit port")
			}
		}
	}
	type qualification struct {
		provision.HardwareQualification
		ProjectID string
		Evidence  string
	}
	var qualified []qualification
	if raw := os.Getenv("KEEL_PROVISION_BMC_QUALIFICATIONS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &qualified); err != nil {
			return nil, errors.New("invalid Provision BMC qualification configuration")
		}
	}
	signingFiles := map[string]string{}
	if raw := os.Getenv("KEEL_PROVISION_FIRMWARE_SIGNING_ROOTS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &signingFiles); err != nil {
			return nil, errors.New("invalid Provision firmware signing root configuration")
		}
	}
	signingRoots := make(map[string]*x509.CertPool, len(signingFiles))
	for vendor, path := range signingFiles {
		pem, err := os.ReadFile(path)
		roots := x509.NewCertPool()
		if err != nil || vendor == "" || !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid Provision vendor signing certificate bundle")
		}
		signingRoots[vendor] = roots
	}
	hardware := &provision.HardwareService{
		Connect: policy.Connect, Secrets: secrets, Store: objects, Simulator: simulator,
		CheckIdentity:        facts.CheckProvisionHardwareIdentity,
		ResolveDeployment:    facts.ResolveProvisionHardwareDeployment,
		FirmwareSigningRoots: signingRoots,
		AuthorizeEndpoint: func(_ context.Context, actor iam.Principal, endpoint string) error {
			parsed, err := url.Parse(endpoint)
			if err != nil || actor.ProjectID == nil || parsed.Scheme != "https" ||
				!slices.Contains(endpoints[actor.ProjectID.String()], strings.ToLower(parsed.Host)) {
				return &iam.Failure{Status: 422, Code: "BMC_ENDPOINT_UNAUTHORIZED", Message: "The HTTPS endpoint is not configured for this project"}
			}
			return nil
		},
		Enable: func(_ context.Context, actor iam.Principal, device provision.HardwareQualification) bool {
			if actor.ProjectID == nil {
				return false
			}
			return slices.ContainsFunc(qualified, func(q qualification) bool {
				return q.ProjectID == actor.ProjectID.String() && q.Evidence != "" && q.HardwareQualification == device
			})
		},
		RecordFacts: func(ctx context.Context, actor iam.Principal, item provision.HardwareFacts) ([]provision.HardwareFactReceipt, error) {
			return hardwareFactReceipts(facts.ApplyProvisionHardwareReadback(ctx, actor, cmdb.ProvisionHardwareReadback{
				OperationID: item.OperationID, AssetID: item.AssetID, ObservedAt: item.ObservedAt,
				Versions: item.Versions, Simulator: item.Simulator,
			}))
		},
		RecordDiscovery: func(ctx context.Context, actor iam.Principal, item provision.HardwareFacts) ([]provision.HardwareFactReceipt, error) {
			return hardwareFactReceipts(facts.RecordProvisionBMCIdentity(ctx, actor, item.AssetID, item.BindingID, item.Endpoint,
				item.SystemUUID, item.ObservedAt, item.Simulator))
		},
	}
	return hardware, nil
}

func hardwareFactReceipts(out c.CmdbObservationBulkResponse, err error) ([]provision.HardwareFactReceipt, error) {
	if err != nil {
		return nil, err
	}
	receipts := make([]provision.HardwareFactReceipt, 0, len(out.Items))
	for _, fact := range out.Items {
		if fact.ObservationId != nil {
			receipts = append(receipts, provision.HardwareFactReceipt{ObservationId: *fact.ObservationId, Status: string(fact.Status)})
		}
	}
	return receipts, nil
}
