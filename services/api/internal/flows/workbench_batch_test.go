package flows

import "testing"

func TestBatchKeepsBusinessFailureDespiteEngineSuccess(t *testing.T) {
	parent := wbObject{"id": "batch", "state": wbObject{"current": "SUCCESS"}}
	children := []any{wbObject{"id": "child", "loopRun": wbObject{"value": `{"asset_id":"a","host":"server-a"}`}, "state": wbObject{"current": "SUCCESS", "startDate": "2026-11-17T01:00:00Z", "endDate": "2026-11-17T01:00:02Z"}}}
	rows, unit := batchRows(parent, children, []any{wbObject{"asset_id": "a", "host": "server-a"}}, wbObject{"a": wbObject{"status": "failed", "error": "IDENTITY_CONFLICT"}})
	if unit != "device" || len(rows) != 1 {
		t.Fatal(rows, unit)
	}
	row := wbMap(rows[0])
	if row["status"] != "failed" || row["completed"] != true || row["native_state"] != "SUCCESS" || row["error"] != "IDENTITY_CONFLICT" || row["execution_id"] != "child" {
		t.Fatal(row)
	}
}
func TestBatchIncludesNotStartedTargetsAndCountsAfterWholeProjection(t *testing.T) {
	targets := []any{}
	for _, id := range []string{"a", "b", "c"} {
		targets = append(targets, wbObject{"asset_id": id})
	}
	rows, _ := batchRows(wbObject{"state": wbObject{"current": "RUNNING"}}, []any{wbObject{"id": "child", "loopRun": wbObject{"value": `{"asset_id":"a"}`}, "state": wbObject{"current": "FAILED"}}}, targets, wbObject{})
	if len(rows) != 3 || len(wbSlice(rows, 0, 1)) != 1 {
		t.Fatal(rows)
	}
	if wbMap(rows[0])["completed"] != true || wbMap(rows[1])["status"] != "pending" {
		t.Fatal(rows)
	}
}
func TestBatchDoesNotInventSuccessfulMissingResults(t *testing.T) {
	rows, _ := batchRows(wbObject{"state": wbObject{"current": "SUCCESS"}}, nil, []any{wbObject{"asset_id": "not-run"}}, wbObject{})
	if row := wbMap(rows[0]); row["status"] != "unknown" || row["completed"] != false {
		t.Fatal(row)
	}
}

func TestScriptBatchKeepsExitCodeWhenRequiredResultFails(t *testing.T) {
	child := wbObject{
		"id": "child", "loopRun": wbObject{"value": `{"asset_id":"a"}`},
		"state":          wbObject{"current": "FAILED"},
		"_script_result": wbObject{"target_id": "a", "status": "failed", "exit_code": float64(0), "error": "Script did not emit a structured result"},
	}
	rows, _ := batchRows(wbObject{}, []any{child}, []any{wbObject{"asset_id": "a"}}, wbObject{})
	row := wbMap(rows[0])
	if row["status"] != "failed" || row["completed"] != true || row["exit_code"] != 0 || row["script_output"] != nil {
		t.Fatal(row)
	}
}
func TestBatchRepeatedDeviceIterationsRemainVisible(t *testing.T) {
	children := []any{wbObject{"id": "one", "loopRun": wbObject{"value": "host"}, "state": wbObject{"current": "FAILED"}}, wbObject{"id": "two", "loopRun": wbObject{"value": "host"}, "state": wbObject{"current": "RUNNING"}}}
	rows, unit := batchRows(wbObject{}, children, nil, wbObject{})
	if len(rows) != 2 || unit != "iteration" {
		t.Fatal(rows, unit)
	}
}

func TestBatchDoesNotUseInheritedLoopDateAsScriptStart(t *testing.T) {
	child := wbObject{"id": "child", "loopRun": wbObject{"value": "server"}, "state": wbObject{"current": "RUNNING", "startDate": "2026-11-17T01:00:00Z"}, "taskRunList": []any{wbObject{"state": wbObject{"current": "SUBMITTED", "histories": []any{wbObject{"state": "SUBMITTED", "date": "2026-11-17T01:00:00Z"}}}}}}
	rows, _ := batchRows(wbObject{}, []any{child}, nil, wbObject{})
	if v := wbMap(rows[0]); v["started_at"] != nil || v["status"] != "pending" {
		t.Fatal(v)
	}
	wbMap(wbArray(child["taskRunList"])[0])["state"] = wbObject{"current": "RUNNING", "histories": []any{wbObject{"state": "RUNNING", "date": "2026-11-17T01:00:10Z"}}}
	rows, _ = batchRows(wbObject{}, []any{child}, nil, wbObject{})
	if v := wbMap(rows[0]); v["started_at"] != "2026-11-17T01:00:10Z" || v["status"] != "running" {
		t.Fatal(v)
	}
}
