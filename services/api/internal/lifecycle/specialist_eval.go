package lifecycle

import (
	"encoding/hex"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

var ncclCollectives = []string{"all_reduce", "all_gather", "reduce_scatter", "all_to_all", "broadcast", "reduce", "send_recv"}
var ncclModes = []string{"out_of_place", "in_place"}
var ncclMeasurements = map[string]string{"bus_bandwidth": "GB/s", "algorithm_bandwidth": "GB/s", "latency": "us", "wrong_elements": "count"}
var networkFailoverMeasurements = map[string]string{
	"network_failover_interruption_ms":   "ms",
	"network_failover_lost_packets":      "count",
	"network_failover_recovery_failures": "count",
}
var installedPackage = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9+._:-]{0,127}$`)
var nvBandwidthCase = regexp.MustCompile(`^(multinode_)?device_to_device_[a-z0-9_]+$`)

type professionalConfiguration struct {
	Collective       string            `json:"collective"`
	MessageSizes     []int64           `json:"message_sizes"`
	GPUsPerNode      int               `json:"gpus_per_node"`
	Iterations       int               `json:"iterations"`
	WarmupIterations int               `json:"warmup_iterations"`
	Duration         float64           `json:"duration_seconds"`
	MinDuration      float64           `json:"min_duration_seconds"`
	MinSamples       int               `json:"min_samples"`
	MaxSampleGap     float64           `json:"max_sample_gap_seconds"`
	SampleInterval   int               `json:"sample_interval_seconds"`
	DiagnosticLevel  int               `json:"diagnostic_level"`
	TestCase         string            `json:"test_case"`
	Transport        string            `json:"transport"`
	ToolVersion      string            `json:"tool_version"`
	CPUThreads       int               `json:"cpu_threads"`
	CPUMaxPrime      int               `json:"cpu_max_prime"`
	Packages         map[string]string `json:"packages"`
	FailoverMode     string            `json:"failover_mode"`
}

func professionalConfigurationOf(profile h.LifecycleProfessionalProfile) (out professionalConfiguration, err error) {
	data, err := json.Marshal(profile.Configuration)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(data, &out)
	if out.MinDuration == 0 {
		out.MinDuration = out.Duration
	}
	return
}

func professionalProfileError(message string) error {
	return failure(422, "VALIDATION_TEST_PROFILE_INVALID", message)
}

func validateProfessionalProfile(profile h.LifecycleProfessionalProfile) error {
	kind := string(profile.Kind)
	if !profile.Kind.Valid() || !profile.Workspace.Valid() || !professionalKindWorkspace(profile) {
		return professionalProfileError("The test must use its owning engineering workspace.")
	}
	unit := string(profile.Unit)
	if !slices.Contains([]string{"node", "rack", "multi_node", "multi_rack", "asset"}, unit) {
		return professionalProfileError("Choose a supported engineering test unit.")
	}
	cfg, err := professionalConfigurationOf(profile)
	if err != nil || cfg.MinSamples < 0 || cfg.MaxSampleGap < 0 || cfg.Duration < 0 || cfg.Duration > 86400 ||
		math.Trunc(cfg.Duration) != cfg.Duration || cfg.MinDuration < 0 || cfg.MinDuration > 86400 ||
		cfg.GPUsPerNode < 0 || cfg.GPUsPerNode > 128 || cfg.Iterations < 0 || cfg.Iterations > 100000 ||
		cfg.WarmupIterations < 0 || cfg.WarmupIterations > 100000 || cfg.SampleInterval < 0 || cfg.SampleInterval > 300 ||
		cfg.DiagnosticLevel < 0 || cfg.DiagnosticLevel > 4 ||
		(cfg.Transport != "" && !slices.Contains([]string{"nvlink", "ib", "roce", "rdma", "socket"}, cfg.Transport)) {
		return professionalProfileError("Test parameters must identify a valid scope and measurement window.")
	}
	if profile.Workspace == "stability" && cfg.Duration <= 0 {
		return professionalProfileError("A stability profile must specify its required whole-second duration, up to one day.")
	}
	if kind == "nvbandwidth" && (!nvBandwidthCase.MatchString(cfg.TestCase) || cfg.GPUsPerNode < 1) {
		return professionalProfileError("Select an approved NVBandwidth GPU-pair test case and GPU ranks per node.")
	}
	if kind == "nvbandwidth" && cfg.Transport != "" && cfg.Transport != "nvlink" {
		return professionalProfileError("NVBandwidth profiles can require a verified NVLink fabric.")
	}
	if kind == "rdma" && cfg.Transport != "" && !slices.Contains([]string{"roce", "ib", "rdma"}, cfg.Transport) {
		return professionalProfileError("RDMA profiles use the recorded RoCE or InfiniBand transport.")
	}
	if kind == "network_failover" && (profile.Unit != "multi_node" || cfg.Duration < 5 ||
		!slices.Contains([]string{"bond", "redundant_path"}, cfg.FailoverMode)) {
		return professionalProfileError("Failover requires two selected hosts, an approved path type and a measurement of at least five seconds.")
	}
	if kind == "nccl" {
		if !slices.Contains(ncclCollectives, cfg.Collective) || cfg.GPUsPerNode < 1 || cfg.Iterations < 1 ||
			len(cfg.MessageSizes) == 0 || len(cfg.MessageSizes) > 64 {
			return professionalProfileError("NCCL requires a collective, GPU ranks per node, iterations, and approved message sizes.")
		}
		for i, size := range cfg.MessageSizes {
			if size < 1 || (i > 0 && cfg.MessageSizes[i-1] >= size) {
				return professionalProfileError("NCCL message sizes must be positive, ascending, and unique.")
			}
		}
	}
	switch kind {
	case "cpu":
		if cfg.CPUThreads < 0 || cfg.CPUThreads > 1024 || cfg.CPUMaxPrime < 0 || cfg.CPUMaxPrime == 1 || cfg.CPUMaxPrime > 10000000 {
			return professionalProfileError("CPU thread and prime bounds must match the supported sysbench settings.")
		}
	case "cuda_functional":
		if cfg.GPUsPerNode < 1 {
			return professionalProfileError("The CUDA functional test requires the exact GPU count per node.")
		}
	case "software_packages":
		if len(cfg.Packages) == 0 || len(cfg.Packages) > 200 {
			return professionalProfileError("Approve one to 200 package names and exact installed versions.")
		}
		for name, version := range cfg.Packages {
			if !installedPackage.MatchString(name) || strings.TrimSpace(version) == "" || len(version) > 300 ||
				strings.ContainsAny(version, "\n\r\t") {
				return professionalProfileError("Each approved package must identify an exact installed version.")
			}
		}
	}
	if len(profile.Criteria) == 0 || len(profile.Criteria) > 128 {
		return professionalProfileError("Set at least one approved measurement criterion.")
	}
	var hasNCCLPerformanceRule bool
	var hasFailoverPerformanceRule bool
	keys := map[string]struct{}{}
	for _, rule := range profile.Criteria {
		key := professionalCriterionKey(rule)
		if _, exists := keys[key]; exists {
			return professionalProfileError("An approved metric and its selectors can appear only once.")
		}
		keys[key] = struct{}{}
		if strings.TrimSpace(rule.Metric) == "" || strings.TrimSpace(rule.Unit) == "" ||
			math.IsInf(rule.Threshold, 0) || math.IsNaN(rule.Threshold) ||
			!slices.Contains([]string{"gte", "lte", "eq"}, string(rule.Operator)) {
			return professionalProfileError("Criteria require a metric, unit, finite threshold, and supported comparison.")
		}
		if kind == "nccl" {
			if ncclMeasurements[rule.Metric] != rule.Unit ||
				(rule.Collective != nil && *rule.Collective != cfg.Collective) ||
				(rule.SizeBytes != nil && !slices.Contains(cfg.MessageSizes, *rule.SizeBytes)) ||
				(rule.Mode != nil && !slices.Contains(ncclModes, *rule.Mode)) {
				return professionalProfileError("NCCL criteria must use a measured quantity and the approved sweep and placement modes.")
			}
			if rule.Metric == "wrong_elements" && (rule.Operator != "eq" || rule.Threshold != 0) {
				return professionalProfileError("NCCL correctness requires zero incorrect elements.")
			}
			hasNCCLPerformanceRule = hasNCCLPerformanceRule || rule.Metric != "wrong_elements"
		}
		if kind == "network_failover" {
			if networkFailoverMeasurements[rule.Metric] != rule.Unit || rule.Collective != nil || rule.SizeBytes != nil ||
				(rule.Mode != nil && *rule.Mode != cfg.FailoverMode) ||
				(rule.Metric != "network_failover_recovery_failures" && rule.Operator != "lte") ||
				rule.Threshold < 0 {
				return professionalProfileError("Approve an upper interruption or packet-loss bound for the selected failover mode.")
			}
			hasFailoverPerformanceRule = hasFailoverPerformanceRule || rule.Metric != "network_failover_recovery_failures"
		}
		if intrinsicallyZero(kind, rule.Metric) && (rule.Unit != "count" || rule.Operator != "eq" || rule.Threshold != 0) {
			return professionalProfileError("Tool correctness criteria require zero observed errors.")
		}
	}
	if kind == "nccl" && !hasNCCLPerformanceRule {
		return professionalProfileError("Set an independent NCCL performance criterion alongside the zero-error requirement.")
	}
	if kind == "network_failover" && !hasFailoverPerformanceRule {
		return professionalProfileError("Approve at least one maximum interruption or packet-loss limit.")
	}
	return nil
}

func correctnessMetric(kind string) string {
	switch kind {
	case "hpl", "hpl_mxp":
		return "correctness_errors"
	case "dcgm":
		return "diagnostic_failures"
	case "fio":
		return "io_errors"
	case "cpu":
		return "cpu_errors"
	case "memory_bandwidth":
		return "memory_errors"
	case "cuda_functional":
		return "cuda_errors"
	case "software_packages":
		return "package_mismatches"
	case "network_failover":
		return "network_failover_recovery_failures"
	}
	return ""
}

func intrinsicallyZero(kind, metric string) bool {
	return metric != "" && metric == correctnessMetric(kind)
}

func professionalCriterionKey(criterion h.LifecycleProfessionalCriterion) string {
	return jsonHash([]any{criterion.Metric, criterion.Unit, criterion.Collective, criterion.SizeBytes, criterion.Mode})
}

func professionalResultError(message string) error {
	return failure(422, "VALIDATION_SPECIALIST_RESULT_INVALID", message)
}

func evaluateProfessionalResult(profile h.LifecycleProfessionalProfile, targets []uuid.UUID, result h.LifecycleProfessionalResult) ([]h.LifecycleProfessionalEvaluation, string, error) {
	return evaluateProfessionalResultStream(profile, targets, result, func(each func(h.LifecycleProfessionalMeasurement) error) error {
		for _, sample := range result.Measurements {
			if err := each(sample); err != nil {
				return err
			}
		}
		return nil
	})
}

func evaluateProfessionalResultStream(profile h.LifecycleProfessionalProfile, targets []uuid.UUID, result h.LifecycleProfessionalResult, samples func(func(h.LifecycleProfessionalMeasurement) error) error) ([]h.LifecycleProfessionalEvaluation, string, error) {
	if err := validateProfessionalProfile(profile); err != nil {
		return nil, "", err
	}
	if string(profile.Kind) != string(result.Kind) || strings.TrimSpace(result.Tool) == "" ||
		strings.TrimSpace(result.ToolVersion) == "" || result.ObservedAt.IsZero() || result.ElapsedSeconds < 0 ||
		math.IsNaN(result.ElapsedSeconds) || math.IsInf(result.ElapsedSeconds, 0) || len(targets) == 0 {
		return nil, "", professionalResultError("The result must identify the selected protocol, actual tool version, and measured execution window.")
	}
	cfg, _ := professionalConfigurationOf(profile)
	members := deliveryIDSet(targets)
	rankCoverage, knownGPUs, err := professionalRanks(profile, cfg, members, result)
	if err != nil {
		return nil, "", err
	}
	criteria := slices.Clone(profile.Criteria)
	if metric := correctnessMetric(string(profile.Kind)); metric != "" &&
		!slices.ContainsFunc(criteria, func(rule h.LifecycleProfessionalCriterion) bool {
			return rule.Metric == metric && rule.Unit == "count" && rule.Collective == nil && rule.SizeBytes == nil && rule.Mode == nil
		}) {
		criteria = append(criteria, h.LifecycleProfessionalCriterion{Metric: metric, Unit: "count", Operator: "eq", Threshold: 0})
	}
	nccl := profile.Kind == "nccl"
	nvPairs := profile.Kind == "nvbandwidth"
	failover := profile.Kind == "network_failover"
	failoverPairs := map[string]map[[2]uuid.UUID]bool{}
	requiredNCCL := map[collectiveSample]bool{}
	if nccl {
		registry := map[string]bool{}
		for _, criterion := range criteria {
			registry[professionalCriterionKey(criterion)] = true
		}
		for _, size := range cfg.MessageSizes {
			for _, mode := range ncclModes {
				for _, metric := range []string{"latency", "algorithm_bandwidth", "bus_bandwidth", "wrong_elements"} {
					requiredNCCL[collectiveSample{size, mode, metric}] = false
				}
				rule := h.LifecycleProfessionalCriterion{Metric: "wrong_elements", Unit: "count",
					Collective: &cfg.Collective, SizeBytes: &size, Mode: &mode, Operator: "eq", Threshold: 0}
				if !registry[professionalCriterionKey(rule)] {
					criteria = append(criteria, rule)
				}
			}
		}
	}
	byMetric := map[string][]*professionalSampleTracker{}
	trackers := make([]*professionalSampleTracker, 0, len(criteria))
	for _, criterion := range criteria {
		tracker := &professionalSampleTracker{rule: criterion, groups: map[sampleIdentity]*professionalSampleGroup{},
			devices: map[uuid.UUID]map[string]bool{}}
		trackers = append(trackers, tracker)
		byMetric[criterion.Metric] = append(byMetric[criterion.Metric], tracker)
	}
	gpuIndices := make(map[string]uint64, len(knownGPUs))
	for gpu := range knownGPUs {
		gpuIndices[gpu] = uint64(len(gpuIndices))
	}
	gpuOwner := make(map[string]uuid.UUID, len(knownGPUs))
	if result.Ranks != nil {
		for _, rank := range *result.Ranks {
			gpuOwner[strings.ToLower(rank.GpuUuid)] = rank.AssetId
		}
	}
	peerCoverage := new(professionalPeerCoverage)
	err = samples(func(measured h.LifecycleProfessionalMeasurement) error {
		if measured.Metric == "" || measured.Unit == "" || math.IsNaN(measured.Value) || math.IsInf(measured.Value, 0) ||
			(measured.Timestamp != nil && measured.Timestamp.After(result.ObservedAt)) {
			return professionalResultError("Each measurement requires a named quantity, unit, and finite observed value.")
		}
		if (measured.AssetId != nil && !members[*measured.AssetId]) || (measured.PeerId != nil && !members[*measured.PeerId]) {
			return professionalResultError("The result includes a target outside the actual execution scope.")
		}
		var src, dst string
		if measured.GpuUuid != nil {
			src = strings.ToLower(*measured.GpuUuid)
		}
		if measured.PeerGpuUuid != nil {
			dst = strings.ToLower(*measured.PeerGpuUuid)
		}
		if len(knownGPUs) > 0 && ((src != "" && !knownGPUs[src]) || (dst != "" && !knownGPUs[dst])) {
			return professionalResultError("A measured GPU pair is outside the observed rank set.")
		}
		if (src != "" && measured.AssetId != nil && gpuOwner[src] != uuid.Nil && gpuOwner[src] != *measured.AssetId) ||
			(dst != "" && measured.PeerId != nil && gpuOwner[dst] != uuid.Nil && gpuOwner[dst] != *measured.PeerId) {
			return professionalResultError("A GPU measurement does not belong to its labeled endpoint.")
		}
		if unit, core := ncclMeasurements[measured.Metric]; nccl && core {
			if unit != measured.Unit || measured.Value < 0 || measured.Collective == nil ||
				*measured.Collective != cfg.Collective || measured.SizeBytes == nil || !slices.Contains(cfg.MessageSizes, *measured.SizeBytes) ||
				measured.Mode == nil || !slices.Contains(ncclModes, *measured.Mode) ||
				(measured.Metric == "wrong_elements" && measured.Value != math.Trunc(measured.Value)) {
				return professionalResultError("An NCCL measurement has an unexpected unit, collective, message size, mode, or error count.")
			}
			requiredNCCL[collectiveSample{*measured.SizeBytes, *measured.Mode, measured.Metric}] = true
		}
		if nvPairs && src != "" && dst != "" && src != dst && measured.Mode != nil && *measured.Mode == cfg.TestCase &&
			measured.AssetId != nil && measured.PeerId != nil && measured.Value >= 0 &&
			(measured.Metric == "bandwidth" && measured.Unit == "GB/s" ||
				measured.Metric == "latency" && (measured.Unit == "us" || measured.Unit == "ns")) {
			peerCoverage.add(gpuIndices[src]*uint64(len(gpuIndices)) + gpuIndices[dst])
		}
		if failover {
			if expected, measuredFailover := networkFailoverMeasurements[measured.Metric]; measuredFailover {
				if measured.Unit != expected || measured.AssetId == nil || measured.PeerId == nil ||
					*measured.AssetId == *measured.PeerId || measured.Mode == nil || *measured.Mode != cfg.FailoverMode ||
					measured.Value < 0 || measured.Timestamp == nil || (expected == "count" && measured.Value != math.Trunc(measured.Value)) ||
					(measured.Metric == "network_failover_recovery_failures" && measured.Value > 1) {
					return professionalResultError("A failover observation does not match its approved directed path, unit or time.")
				}
				if failoverPairs[measured.Metric] == nil {
					failoverPairs[measured.Metric] = map[[2]uuid.UUID]bool{}
				}
				pair := [2]uuid.UUID{*measured.AssetId, *measured.PeerId}
				if failoverPairs[measured.Metric][pair] {
					return professionalResultError("The report repeats a directional failover observation.")
				}
				failoverPairs[measured.Metric][pair] = true
			}
		}
		for _, tracker := range byMetric[measured.Metric] {
			tracker.add(measured, cfg)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	if nvPairs {
		rankCoverage = rankCoverage && peerCoverage.count == len(knownGPUs)*(len(knownGPUs)-1)
	}
	complete := result.ExecutionState == "completed" && rankCoverage && result.ElapsedSeconds >= cfg.MinDuration &&
		(cfg.ToolVersion == "" || cfg.ToolVersion == result.ToolVersion) && hasProfessionalArtifact(result)
	for _, covered := range requiredNCCL {
		complete = complete && covered
	}
	if failover {
		complete = complete && len(targets) == 2 && len(failoverPairs["network_failover_lost_packets"]) == 2 &&
			len(failoverPairs["network_failover_recovery_failures"]) == 2 && len(failoverPairs["network_failover_interruption_ms"]) == 2 &&
			result.Events != nil && slices.ContainsFunc(*result.Events, func(event h.LifecycleProfessionalEvent) bool {
			return event.Kind == "network_failover_standby_active" && event.AssetId != nil && members[*event.AssetId]
		})
	}
	if cfg.Transport != "" && (nccl || nvPairs || profile.Kind == "rdma" && cfg.Transport != "rdma") {
		expectedTransport := cfg.Transport
		if cfg.Transport == "roce" {
			expectedTransport = "rocev2"
			pinned := map[uuid.UUID]bool{}
			if result.Events != nil {
				for _, event := range *result.Events {
					if event.Kind == "rocev2_gid_selected" && event.AssetId != nil && members[*event.AssetId] {
						pinned[*event.AssetId] = true
					}
				}
			}
			complete = complete && len(pinned) == len(members)
		}
		complete = complete && result.Events != nil &&
			slices.ContainsFunc(*result.Events, func(event h.LifecycleProfessionalEvent) bool {
				return event.Kind == "transport_verified" && event.Message == expectedTransport
			}) && !slices.ContainsFunc(*result.Events, func(event h.LifecycleProfessionalEvent) bool {
			return event.Kind == "transport_unverified"
		})
	}
	conclusion := "passed"
	if !complete {
		conclusion = "insufficient_evidence"
	}
	evaluations := make([]h.LifecycleProfessionalEvaluation, 0, len(trackers))
	for _, tracker := range trackers {
		out := h.LifecycleProfessionalEvaluation{Criterion: tracker.rule, Status: "insufficient_evidence", Measurement: tracker.worst}
		if tracker.worst != nil {
			if !professionalMeetsCriterion(tracker.rule, tracker.worst.Value) {
				out.Status, conclusion = "difference", "difference"
			} else if tracker.covered(cfg, members, result.ObservedAt) {
				out.Status = "passed"
			}
		}
		if out.Status == "insufficient_evidence" && conclusion == "passed" {
			conclusion = "insufficient_evidence"
		}
		evaluations = append(evaluations, out)
	}
	return evaluations, conclusion, nil
}

type collectiveSample struct {
	size       int64
	mode, name string
}

// Peer coverage uses sparse fixed-sized bitsets so the complete directed matrix can
// be evaluated without retaining all measurements or large hash-table keys.
type professionalPeerCoverage struct {
	blocks map[uint64]*[64]uint64
	count  int
}

func (p *professionalPeerCoverage) add(index uint64) {
	if p.blocks == nil {
		p.blocks = make(map[uint64]*[64]uint64)
	}
	block := p.blocks[index/4096]
	if block == nil {
		block = new([64]uint64)
		p.blocks[index/4096] = block
	}
	word := &block[(index/64)%64]
	mask := uint64(1) << (index % 64)
	if *word&mask == 0 {
		*word |= mask
		p.count++
	}
}

func hasProfessionalArtifact(result h.LifecycleProfessionalResult) bool {
	if result.ArtifactRef == nil || strings.TrimSpace(*result.ArtifactRef) == "" || result.ArtifactSha256 == nil ||
		result.ArtifactVerified == nil || !*result.ArtifactVerified {
		return false
	}
	digest, err := hex.DecodeString(*result.ArtifactSha256)
	return err == nil && len(digest) == 32
}

func professionalRanks(profile h.LifecycleProfessionalProfile, cfg professionalConfiguration, members map[uuid.UUID]bool, result h.LifecycleProfessionalResult) (bool, map[string]bool, error) {
	gpus := map[string]bool{}
	required := profile.Kind == "nccl" || profile.Kind == "nvbandwidth"
	if result.Ranks == nil {
		return !required, gpus, nil
	}
	ranks := map[int]bool{}
	counts := map[uuid.UUID]int{}
	for _, rank := range *result.Ranks {
		gpu := strings.ToLower(strings.TrimSpace(rank.GpuUuid))
		identifier, identifierError := uuid.Parse(strings.TrimPrefix(gpu, "gpu-"))
		if identifierError != nil || identifier == uuid.Nil || !members[rank.AssetId] || rank.Rank < 0 || ranks[rank.Rank] || gpus[gpu] {
			return false, nil, professionalResultError("A rank must identify a unique observed GPU inside the actual execution scope.")
		}
		ranks[rank.Rank], gpus[gpu] = true, true
		counts[rank.AssetId]++
	}
	if !required {
		return true, gpus, nil
	}
	if len(counts) != len(members) || len(ranks) < 2 {
		return false, gpus, nil
	}
	for i := 0; i < len(ranks); i++ {
		if !ranks[i] {
			return false, gpus, nil
		}
	}
	for _, count := range counts {
		if cfg.GPUsPerNode > 0 && count != cfg.GPUsPerNode {
			return false, gpus, nil
		}
	}
	return true, gpus, nil
}

type sampleIdentity struct {
	asset uuid.UUID
	gpu   string
}

type professionalSampleGroup struct {
	count      int
	timestamps []time.Time
}

type professionalSampleTracker struct {
	rule    h.LifecycleProfessionalCriterion
	worst   *h.LifecycleProfessionalMeasurement
	groups  map[sampleIdentity]*professionalSampleGroup
	devices map[uuid.UUID]map[string]bool
}

func (t *professionalSampleTracker) add(sample h.LifecycleProfessionalMeasurement, cfg professionalConfiguration) {
	rule := t.rule
	if sample.Unit != rule.Unit ||
		(rule.SizeBytes != nil && (sample.SizeBytes == nil || *rule.SizeBytes != *sample.SizeBytes)) ||
		(rule.Mode != nil && (sample.Mode == nil || *rule.Mode != *sample.Mode)) ||
		(rule.Collective != nil && (sample.Collective == nil || *rule.Collective != *sample.Collective)) {
		return
	}
	if t.worst == nil || professionalDeviation(rule, sample.Value) > professionalDeviation(rule, t.worst.Value) {
		t.worst = &sample
	}
	var key sampleIdentity
	if sample.AssetId != nil && sample.PeerId == nil {
		key.asset = *sample.AssetId
		if sample.GpuUuid != nil {
			key.gpu = strings.ToLower(*sample.GpuUuid)
		}
		if t.devices[key.asset] == nil {
			t.devices[key.asset] = map[string]bool{}
		}
		t.devices[key.asset][key.gpu] = true
	}
	group := t.groups[key]
	if group == nil {
		group = new(professionalSampleGroup)
		t.groups[key] = group
	}
	group.count++
	if cfg.MaxSampleGap > 0 && sample.Timestamp != nil {
		group.timestamps = append(group.timestamps, *sample.Timestamp)
	}
}

func (t *professionalSampleTracker) covered(cfg professionalConfiguration, members map[uuid.UUID]bool, end time.Time) bool {
	if len(t.groups) == 0 || len(t.devices) != 0 && len(t.devices) != len(members) {
		return false
	}
	for _, gpus := range t.devices {
		if cfg.GPUsPerNode > 0 && !gpus[""] && len(gpus) != cfg.GPUsPerNode {
			return false
		}
	}
	switch t.rule.Metric {
	case "correctness_errors", "diagnostic_failures", "io_errors", "cpu_errors", "memory_errors", "cuda_errors", "package_mismatches",
		"network_failover_recovery_failures":
		// 终值判定不要求在整段负载时窗内重复采样。
		return true
	}
	for _, group := range t.groups {
		if group.count < cfg.MinSamples {
			return false
		}
		if cfg.MaxSampleGap <= 0 {
			continue
		}
		timestamps := group.timestamps
		slices.SortFunc(timestamps, func(a, b time.Time) int { return a.Compare(b) })
		timestamps = slices.CompactFunc(timestamps, func(a, b time.Time) bool { return a.Equal(b) })
		if len(timestamps) < max(2, cfg.MinSamples) {
			return false
		}
		for i := 1; i < len(timestamps); i++ {
			if timestamps[i].Sub(timestamps[i-1]).Seconds() > cfg.MaxSampleGap {
				return false
			}
		}
		if cfg.MinDuration > 0 && (end.Sub(timestamps[len(timestamps)-1]).Seconds() > cfg.MaxSampleGap ||
			timestamps[len(timestamps)-1].Sub(timestamps[0]).Seconds()+2*cfg.MaxSampleGap < cfg.MinDuration) {
			return false
		}
	}
	return true
}

func professionalDeviation(rule h.LifecycleProfessionalCriterion, v float64) float64 {
	switch rule.Operator {
	case "gte":
		return rule.Threshold - v
	case "lte":
		return v - rule.Threshold
	default:
		return math.Abs(v - rule.Threshold)
	}
}

func professionalMeetsCriterion(rule h.LifecycleProfessionalCriterion, value float64) bool {
	return professionalDeviation(rule, value) <= 0
}
