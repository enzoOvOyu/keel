package provision

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

type baselineFlowPages struct {
	executionFlows
	pages map[string]f.ScriptBatchDetail
	reads []string
}

func (s *baselineFlowPages) ReadScriptBatch(_ context.Context, _ iam.Principal, _ uuid.UUID, cursor string, _ int) (f.ScriptBatchDetail, error) {
	s.reads = append(s.reads, cursor)
	return s.pages[cursor], nil
}

func TestBaselineBatchReadsEveryPageByStableAssetID(t *testing.T) {
	now := time.Now()
	first, second, unfinished := uuid.NewString(), uuid.NewString(), uuid.NewString()
	next := "next"
	flows := &baselineFlowPages{pages: map[string]f.ScriptBatchDetail{
		"": {
			Execution: &f.WorkbenchExecutionSummary{EndedAt: &now},
			Progress: &f.WorkbenchBatchPage{
				HasMore: true, NextCursor: &next,
				Items: []f.WorkbenchBatchTarget{{TargetId: first, Completed: true, Status: "success"}},
			},
		},
		next: {
			Execution: &f.WorkbenchExecutionSummary{EndedAt: &now},
			Progress: &f.WorkbenchBatchPage{
				Items: []f.WorkbenchBatchTarget{
					{TargetId: unfinished, Status: "pending"},
					{TargetId: second, Completed: true, Status: "failed"},
				},
			},
		},
	}}
	items, done, err := readBaselineBatchOutput(context.Background(), flows, iam.Principal{}, uuid.New())
	if err != nil || !done || len(flows.reads) != 2 || len(items) != 2 || items[first].Status != "success" || items[second].Status != "failed" {
		t.Fatalf("expected both completed IDs and their real outcomes across pages: %v, done=%v, reads=%v, err=%v", items, done, flows.reads, err)
	}
}
