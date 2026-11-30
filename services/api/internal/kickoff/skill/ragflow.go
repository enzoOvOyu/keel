package skill

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"keel/services/api/internal/platform/ragflow"
)

type KnowledgeInjection struct {
	Ref             uuid.UUID `json:"reference_id"`
	ChunkID         string    `json:"chunk_id"`
	Text            string    `json:"injected_text"`
	EstimatedTokens int       `json:"estimated_tokens"`
	Truncated       bool      `json:"truncated"`
}

type RetrievalEvidence struct {
	Profiles              []string                    `json:"equipment_profiles"`
	Rejected              map[string]int              `json:"rejected,omitempty"`
	Storage               map[string]any              `json:"storage,omitempty"`
	RelatedResults        []ragflow.Result            `json:"related_retrievals,omitempty"`
	Result                ragflow.Result              `json:"retrieval"`
	Injected              []KnowledgeInjection        `json:"injected"`
	Status                string                      `json:"status"`
	Error                 string                      `json:"error,omitempty"`
	ProviderMillis        int64                       `json:"provider_duration_ms"`
	ProviderTokens        int                         `json:"provider_tokens"`
	ProviderCalls         int                         `json:"provider_calls"`
	ProviderStatus        string                      `json:"provider_status,omitempty"`
	OfficialReferences    []ragflow.OfficialReference `json:"official_references,omitempty"`
	OfficialSearchFailure string                      `json:"official_search_failure,omitempty"`
	RefinementStatus      string                      `json:"refinement_status,omitempty"`
	AppliedRegions        []string                    `json:"applied_regions,omitempty"`
	ApprovedPack          []RegionKnowledge           `json:"approved_pack,omitempty"`
}

var deviceTerm = regexp.MustCompile(`(?i)\b(?:SN[0-9]{4}|QM[0-9]{4}|CX[- ]?[4-9]|ConnectX[- ]?[4-9]|BlueField[- ]?[23]|R4[0-9]{3}G[0-9]|M(?:MS|FP|MA|AM|FM)[A-Z0-9-]{5,}|NVL72)\b`)
var networkTerm = regexp.MustCompile(`(?i)\b(?:RoCEv?[12]?|InfiniBand|Ethernet|NVLink|NVSwitch|OOB|BMC|MPO(?:12|16)?|breakout)\b|带外|管理网|存储网|无损网络`)

func recognitionRetrieval(in Input) (ragflow.Query, bool) {
	if len(in.EntityTypes) != 1 {
		return ragflow.Query{}, false
	}
	role := in.Task == "cross_file_resolution" && in.EntityTypes[0] == "engineering_role"
	if !role && !(in.Task == "document_semantics" && in.EntityTypes[0] == "engineering_plan") {
		return ragflow.Query{}, false
	}
	if in.RecognitionFocus == nil {
		needsRoleKnowledge, _ := in.Context["needs_network_identity_knowledge"].(bool)
		if !role || !needsRoleKnowledge {
			return ragflow.Query{}, false
		}
	}
	platforms := slices.Clone(in.EquipmentProfiles)
	devices := []string{}
	networks := []string{}
	add := func(dst *[]string, pattern *regexp.Regexp, value string) {
		for _, term := range pattern.FindAllString(value, 8) {
			term = strings.ToUpper(term)
			if len(*dst) < 8 && !slices.Contains(*dst, term) {
				*dst = append(*dst, term)
			}
		}
	}
	for _, e := range in.Evidence {
		if e.Kind != "project_file" {
			continue
		}
		add(&platforms, engineeringFamilyTerm, e.Text)
		add(&devices, deviceTerm, e.Text)
		add(&networks, networkTerm, e.Text)
	}
	if role {
		// Use only recognized technical terms, not project identifiers or full workbook contents.
		structure := string(marshal(in.Context["groups"]))
		add(&devices, deviceTerm, structure)
		add(&networks, networkTerm, structure)
	}
	if len(devices)+len(networks) == 0 && in.RecognitionFocus == nil {
		return ragflow.Query{}, false
	}
	slices.Sort(platforms)
	slices.Sort(devices)
	slices.Sort(networks)
	q := ragflow.Query{Limit: 5, Profiles: platforms}
	if focus := in.RecognitionFocus; focus != nil {
		var meaning string
		switch focus.Topic {
		case "port_notation":
			q.Domains = []string{"network-infrastructure", "engineering-standards", "device-specifications"}
			meaning = "physical port naming, slot and breakout channel notation"
		case "device_identity":
			q.Domains = []string{"gpu-platform", "device-specifications", "network-infrastructure"}
			meaning = "equipment architecture, rack and tray component hierarchy, device versus component identity"
		case "network_purpose":
			q.Domains = []string{"network-infrastructure", "gpu-platform", "engineering-standards"}
			meaning = "network plane role, compute fabric, storage, in-band and out-of-band management, BMC interface purpose"
		case "equipment_specification":
			q.Domains = []string{"device-specifications", "engineering-standards", "network-infrastructure"}
			meaning = "vendor specifications, cable and optic compatibility, rack dimensions and power rating terminology"
		default:
			return ragflow.Query{}, false
		}
		q.Limit = 4
		q.Question = strings.Join(focus.Terms, " ") + " " + strings.Join(platforms, " ") + " " + meaning
		return q, true
	}
	if len(platforms) > 0 {
		q.Domains = append(q.Domains, "gpu-platform")
	}
	if len(devices) > 0 {
		q.Domains = append(q.Domains, "device-specifications")
	}
	if len(platforms) > 0 || len(networks) > 0 || role {
		q.Domains = append(q.Domains, "network-infrastructure", "engineering-standards")
	}
	q.Question = strings.Join(append(append(platforms, devices...), networks...), " ")
	if role {
		q.Question += " device role network plane physical port breakout and cable termination"
	} else {
		q.Question += " engineering layout equipment identity and A/Z port mapping terminology"
	}
	return q, true
}

func (r EngineeringSkillRunner) addRecognitionKnowledge(ctx context.Context, in *Input) *RetrievalEvidence {
	query, ok := recognitionRetrieval(*in)
	if !ok {
		return nil
	}
	audit := &RetrievalEvidence{Profiles: in.EquipmentProfiles, Status: "disabled"}
	if r.Retriever == nil {
		return audit
	}
	// The worker deadline applies to both replay and retrieval. Private identifiers, workbook rows and evidence never go to RAGFlow.
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	result, err := r.Retriever.Retrieve(ctx, query)
	audit.Result = result
	audit.Status = "no_match"
	if err != nil {
		audit.Status = "degraded"
		switch {
		case errors.Is(err, ragflow.ErrAuthentication):
			audit.Error = ragflow.ErrAuthentication.Error()
		case errors.Is(err, ragflow.ErrKnowledgeVersion):
			audit.Error = ragflow.ErrKnowledgeVersion.Error()
		case errors.Is(err, ragflow.ErrRequest):
			audit.Error = ragflow.ErrRequest.Error()
		default:
			audit.Error = ragflow.ErrUnavailable.Error()
		}
	}
	localKnowledge := slices.ContainsFunc(in.Evidence, func(e Evidence) bool { return e.Kind == "knowledge_pack" })
	if r.OfficialReferences != nil && !localKnowledge && (err == nil && len(result.Chunks) == 0 || errors.Is(err, ragflow.ErrKnowledgeVersion)) {
		refs, searchErr := r.OfficialReferences.Find(ctx, query.Question)
		audit.OfficialReferences = refs
		if searchErr != nil {
			audit.OfficialSearchFailure = searchErr.Error()
		}
	}
	maxTokens := 1200
	seen := map[uuid.UUID]bool{}
	for _, chunk := range result.Chunks {
		if err != nil || maxTokens <= 0 || len(in.Evidence) >= 640 {
			break
		}
		// Reserve a conservative budget for multilingual text. The Gateway measures the full context separately.
		original := redact(chunk.Text)
		var terms []string
		if in.RecognitionFocus != nil {
			terms = in.RecognitionFocus.Terms
		}
		text := recognitionExcerpt(original, min(maxTokens, 600), terms)
		length := utf8.RuneCountInString(text)
		maxTokens -= length
		truncated := len(text) < len(original)
		digest := sha256.Sum256([]byte(chunk.Text))
		ref := retrievalReference(result.ID, chunk)
		if seen[ref] {
			continue
		}
		seen[ref] = true
		locator := map[string]any{"origin": "ragflow", "retrieval_id": result.ID, "dataset_id": chunk.DatasetID,
			"document_id": chunk.DocumentID, "chunk_id": chunk.ID, "title": chunk.Title, "knowledge_version": result.KnowledgeVersion,
			"metadata": chunk.Metadata, "content_hash": digest, "positions": chunk.Positions, "excerpt": truncated}
		in.Evidence = append(in.Evidence, Evidence{ID: ref, Kind: "knowledge_pack", Approved: true, Text: text, Locator: locator, externalKnowledge: true})
		audit.Injected = append(audit.Injected, KnowledgeInjection{Ref: ref, ChunkID: chunk.ID, Text: text, EstimatedTokens: length, Truncated: truncated})
	}
	if len(audit.Injected) > 0 {
		audit.Status = "retrieved"
	}
	slog.Info("kickoff_recognition_retrieval", "import_id", in.ImportID, "task", in.Task, "profiles", in.EquipmentProfiles, "status", audit.Status,
		"version", result.Version, "retrieval_id", result.ID, "dataset_ids", result.Datasets, "hits", len(result.Chunks), "duration_ms", result.Millis, "attempts", result.Attempts, "reason", audit.Error)
	return audit
}

func recognitionExcerpt(text string, limit int, terms []string) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	for _, term := range terms {
		if _, start, hit := strings.Cut(strings.ToLower(text), term); hit {
			at := len(runes) - utf8.RuneCountInString(start) - utf8.RuneCountInString(term)
			from := min(max(0, at-limit/3), len(runes)-limit)
			return string(runes[from : from+limit])
		}
	}
	return string(runes[:limit])
}

// RegionKnowledge records sources used to interpret a table's fields. Project
// observations and connection endpoints retain their separate cell evidence.
type RegionKnowledge struct {
	Ref        uuid.UUID `json:"reference_id"`
	DatasetID  string    `json:"dataset_id"`
	DocumentID string    `json:"document_id"`
	ChunkID    string    `json:"chunk_id"`
	Title      string    `json:"title"`
	Version    string    `json:"knowledge_version"`
	SourceURL  string    `json:"source_url,omitempty"`
}

func retrievalReference(id uuid.UUID, chunk ragflow.Chunk) uuid.UUID {
	return uuid.NewSHA1(id, []byte(chunk.DatasetID+"/"+chunk.DocumentID+"/"+chunk.ID))
}

// PlanningReceipt keeps the audit bounded to receipt IDs, counts and approved citations.
func (e *RetrievalEvidence) PlanningReceipt(refs []uuid.UUID) map[string]any {
	if e == nil {
		return nil
	}
	var ids []uuid.UUID
	count := 0
	for _, result := range append([]ragflow.Result{e.Result}, e.RelatedResults...) {
		if result.ID != uuid.Nil {
			ids = append(ids, result.ID)
		}
		count += len(result.Chunks)
	}
	return map[string]any{
		"status": e.Status, "retrieval_id": e.Result.ID, "retrieval_ids": ids,
		"knowledge_version": e.Result.KnowledgeVersion, "retrieved": count,
		"used_in_context": len(e.Injected), "rejected": e.Rejected, "storage": e.Storage,
		"approved_pack_available": len(e.ApprovedPack), "citations": e.References(refs),
	}
}

func (e *RetrievalEvidence) References(refs []uuid.UUID) []RegionKnowledge {
	if e == nil {
		return nil
	}
	matches := []RegionKnowledge{}
	for _, ref := range e.ApprovedPack {
		if slices.Contains(refs, ref.Ref) {
			matches = append(matches, ref)
		}
	}
	for _, result := range append([]ragflow.Result{e.Result}, e.RelatedResults...) {
		for _, injection := range e.Injected {
			if !slices.Contains(refs, injection.Ref) {
				continue
			}
			for _, chunk := range result.Chunks {
				if retrievalReference(result.ID, chunk) == injection.Ref {
					ref := RegionKnowledge{
						Ref: injection.Ref, DatasetID: chunk.DatasetID, DocumentID: chunk.DocumentID, ChunkID: chunk.ID,
						Title: chunk.Title, Version: result.KnowledgeVersion,
					}
					if raw, ok := chunk.Metadata["source_url"].(string); ok {
						if source, err := url.Parse(raw); err == nil && source.Hostname() != "" && source.User == nil &&
							(source.Scheme == "https" || source.Scheme == "http") {
							ref.SourceURL = source.String()
						}
					}
					matches = append(matches, ref)
					break
				}
			}
		}
	}
	return matches
}
