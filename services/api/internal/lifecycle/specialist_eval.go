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
var nvBandwidthCase = regexp.MustCompile(`^(multinode_)?device_to_device_[a-z0-9_]+$`)

type professionalConfiguration struct {
	Collective       string  `json:"collective"`
	MessageSizes     []int64 `json:"message_sizes"`
	GPUsPerNode      int     `json:"gpus_per_node"`
	Iterations       int     `json:"iterations"`
	WarmupIterations int     `json:"warmup_iterations"`
	Duration         float64 `json:"duration_seconds"`
	MinDuration      float64 `json:"min_duration_seconds"`
	MinSamples       int     `json:"min_samples"`
	MaxSampleGap     float64 `json:"max_sample_gap_seconds"`
	SampleInterval   int     `json:"sample_interval_seconds"`
	DiagnosticLevel  int     `json:"diagnostic_level"`
	TestCase         string  `json:"test_case"`
	Transport        string  `json:"transport"`
	ToolVersion      string  `json:"tool_version"`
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
	if len(profile.Criteria) == 0 || len(profile.Criteria) > 128 {
		return professionalProfileError("Set at least one approved measurement criterion.")
	}
	var hasNCCLPerformanceRule bool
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
		if intrinsicallyZero(kind, rule.Metric) && (rule.Unit != "count" || rule.Operator != "eq" || rule.Threshold != 0) {
			return professionalProfileError("Tool correctness criteria require zero observed errors.")
		}
	}
	if kind == "nccl" && !hasNCCLPerformanceRule {
		return professionalProfileError("Set an independent NCCL performance criterion alongside the zero-error requirement.")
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
	measurementLimit := 200000 // 正式曲线可分窗返回，此处不接收无限增长的结构化报告。
	if len(result.Measurements) > measurementLimit {
		return nil, "", professionalResultError("The result contains too many measurement rows.")
	}
	rankCoverage, knownGPUs, err := professionalRanks(profile, cfg, members, result)
	if err != nil {
		return nil, "", err
	}
	measurements := make(map[string][]h.LifecycleProfessionalMeasurement)
	for _, measured := range result.Measurements {
		if measured.Metric == "" || measured.Unit == "" || math.IsNaN(measured.Value) || math.IsInf(measured.Value, 0) ||
			(measured.Timestamp != nil && measured.Timestamp.After(result.ObservedAt)) {
			return nil, "", professionalResultError("Each measurement requires a named quantity, unit, and finite observed value.")
		}
		if (measured.AssetId != nil && !members[*measured.AssetId]) || (measured.PeerId != nil && !members[*measured.PeerId]) {
			return nil, "", professionalResultError("The result includes a target outside the actual execution scope.")
		}
		if len(knownGPUs) > 0 &&
			((measured.GpuUuid != nil && !knownGPUs[strings.ToLower(*measured.GpuUuid)]) ||
				(measured.PeerGpuUuid != nil && !knownGPUs[strings.ToLower(*measured.PeerGpuUuid)])) {
			return nil, "", professionalResultError("A measured GPU pair is outside the observed rank set.")
		}
		if string(profile.Kind) == "nccl" {
			unit, known := ncclMeasurements[measured.Metric]
			if !known || unit != measured.Unit || measured.Value < 0 || measured.Collective == nil ||
				*measured.Collective != cfg.Collective || measured.SizeBytes == nil || !slices.Contains(cfg.MessageSizes, *measured.SizeBytes) ||
				measured.Mode == nil || !slices.Contains(ncclModes, *measured.Mode) ||
				(measured.Metric == "wrong_elements" && measured.Value != math.Trunc(measured.Value)) {
				return nil, "", professionalResultError("An NCCL measurement has an unexpected unit, collective, message size, mode, or error count.")
			}
		}
		measurements[measured.Metric] = append(measurements[measured.Metric], measured)
	}
	if string(profile.Kind) == "nvbandwidth" {
		coverage := map[string]bool{}
		for _, rows := range measurements {
			for _, row := range rows {
				if row.GpuUuid != nil && row.PeerGpuUuid != nil && row.Mode != nil && *row.Mode == cfg.TestCase &&
					!strings.EqualFold(*row.GpuUuid, *row.PeerGpuUuid) {
					coverage[strings.ToLower(*row.GpuUuid)+"/"+strings.ToLower(*row.PeerGpuUuid)] = true
				}
			}
		}
		rankCoverage = rankCoverage && len(coverage) == len(knownGPUs)*(len(knownGPUs)-1)
	}
	state := string(result.ExecutionState)
	complete := state == "completed" && rankCoverage && result.ElapsedSeconds >= cfg.MinDuration &&
		(cfg.ToolVersion == "" || cfg.ToolVersion == result.ToolVersion) && hasProfessionalArtifact(result)
	if cfg.Transport != "" && (profile.Kind == "nccl" || profile.Kind == "nvbandwidth") {
		complete = complete && result.Events != nil &&
			slices.ContainsFunc(*result.Events, func(event h.LifecycleProfessionalEvent) bool {
				return event.Kind == "transport_verified" && event.Message == cfg.Transport
			}) && !slices.ContainsFunc(*result.Events, func(event h.LifecycleProfessionalEvent) bool {
			return event.Kind == "transport_unverified"
		})
	}
	criteria := slices.Clone(profile.Criteria)
	if metric := correctnessMetric(string(profile.Kind)); metric != "" &&
		!slices.ContainsFunc(criteria, func(rule h.LifecycleProfessionalCriterion) bool {
			return rule.Metric == metric && rule.Unit == "count" && rule.Collective == nil && rule.SizeBytes == nil && rule.Mode == nil
		}) {
		criteria = append(criteria, h.LifecycleProfessionalCriterion{Metric: metric, Unit: "count", Operator: "eq", Threshold: 0})
	}
	if string(profile.Kind) == "nccl" {
		present := map[string]bool{}
		for _, samples := range measurements {
			for _, row := range samples {
				criterion := h.LifecycleProfessionalCriterion{Metric: row.Metric, Unit: row.Unit, Collective: row.Collective, SizeBytes: row.SizeBytes, Mode: row.Mode}
				present[professionalCriterionKey(criterion)] = true
			}
		}
		// 模式和消息尺寸需要逐项覆盖。每个测点的零错误标准由验收规则规定。
		seen := map[string]bool{}
		for _, criterion := range criteria {
			seen[professionalCriterionKey(criterion)] = true
		}
		for _, size := range cfg.MessageSizes {
			for _, mode := range ncclModes {
				for metric, unit := range ncclMeasurements {
					rule := h.LifecycleProfessionalCriterion{Metric: metric, Unit: unit, Collective: &cfg.Collective, SizeBytes: &size, Mode: &mode}
					key := professionalCriterionKey(rule)
					if !present[key] {
						complete = false
					}
					if metric == "wrong_elements" && !seen[key] {
						rule.Operator, rule.Threshold = "eq", 0
						criteria = append(criteria, rule)
					}
				}
			}
		}
	}
	conclusion := "passed"
	if !complete {
		conclusion = "insufficient_evidence"
	}
	evaluations := make([]h.LifecycleProfessionalEvaluation, 0, len(criteria))
	for _, rule := range criteria {
		selected, coverage := professionalMatchingSamples(rule, measurements[rule.Metric], cfg, members, result.ObservedAt)
		out := h.LifecycleProfessionalEvaluation{Criterion: rule, Status: "insufficient_evidence"}
		if selected != nil {
			out.Measurement = selected
			if !professionalMeetsCriterion(rule, selected.Value) {
				out.Status, conclusion = "difference", "difference"
			} else if coverage {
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

func hasProfessionalArtifact(result h.LifecycleProfessionalResult) bool {
	if result.ArtifactRef == nil || strings.TrimSpace(*result.ArtifactRef) == "" || result.ArtifactSha256 == nil {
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

func professionalMatchingSamples(rule h.LifecycleProfessionalCriterion, samples []h.LifecycleProfessionalMeasurement, cfg professionalConfiguration, members map[uuid.UUID]bool, end time.Time) (*h.LifecycleProfessionalMeasurement, bool) {
	// 对范围级规则，最差实测值返回给 UI，完整样本仍属于原工件。
	var worst *h.LifecycleProfessionalMeasurement
	type sampleGroup struct {
		count      int
		timestamps []time.Time
	}
	keyed := map[string]*sampleGroup{}
	devices := map[uuid.UUID]map[string]bool{}
	for _, sample := range samples {
		if sample.Unit != rule.Unit ||
			(rule.SizeBytes != nil && (sample.SizeBytes == nil || *rule.SizeBytes != *sample.SizeBytes)) ||
			(rule.Mode != nil && (sample.Mode == nil || *rule.Mode != *sample.Mode)) ||
			(rule.Collective != nil && (sample.Collective == nil || *rule.Collective != *sample.Collective)) {
			continue
		}
		if worst == nil || professionalDeviation(rule, sample.Value) > professionalDeviation(rule, worst.Value) {
			worst = &sample
		}
		var key string
		if sample.AssetId != nil && sample.PeerId == nil {
			gpu := ""
			if sample.GpuUuid != nil {
				gpu = strings.ToLower(*sample.GpuUuid)
			}
			key = sample.AssetId.String() + "/" + gpu
			if devices[*sample.AssetId] == nil {
				devices[*sample.AssetId] = map[string]bool{}
			}
			devices[*sample.AssetId][gpu] = true
		}
		if keyed[key] == nil {
			keyed[key] = &sampleGroup{}
		}
		keyed[key].count++
		if sample.Timestamp != nil {
			keyed[key].timestamps = append(keyed[key].timestamps, *sample.Timestamp)
		}
	}
	coverage := len(keyed) > 0 && (len(devices) == 0 || len(devices) == len(members))
	for _, gpus := range devices {
		if cfg.GPUsPerNode > 0 && !gpus[""] && len(gpus) != cfg.GPUsPerNode {
			coverage = false
		}
	}
	if rule.Metric == "correctness_errors" || rule.Metric == "diagnostic_failures" || rule.Metric == "io_errors" {
		// 诊断结束时的结论是终值，不要求其在负载窗口内重复采样。
		return worst, coverage
	}
	for _, group := range keyed {
		coverage = coverage && group.count >= cfg.MinSamples
		if cfg.MaxSampleGap <= 0 {
			continue
		}
		timestamps := group.timestamps
		slices.SortFunc(timestamps, func(a, b time.Time) int { return a.Compare(b) })
		timestamps = slices.CompactFunc(timestamps, func(a, b time.Time) bool { return a.Equal(b) })
		coverage = coverage && len(timestamps) >= max(2, cfg.MinSamples)
		for i := 1; i < len(timestamps); i++ {
			if timestamps[i].Sub(timestamps[i-1]).Seconds() > cfg.MaxSampleGap {
				coverage = false
			}
		}
		if cfg.MinDuration > 0 && len(timestamps) > 0 {
			if end.Sub(timestamps[len(timestamps)-1]).Seconds() > cfg.MaxSampleGap ||
				timestamps[len(timestamps)-1].Sub(timestamps[0]).Seconds()+2*cfg.MaxSampleGap < cfg.MinDuration {
				coverage = false
			}
		}
	}
	return worst, coverage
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
