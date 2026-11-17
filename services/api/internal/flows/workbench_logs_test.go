package flows

import (
	"net/http/httptest"
	"testing"
)

func TestLogSelectionUsesNativeLevelAndExecutionKind(t *testing.T) {
	execution := wbObject{"id": "run", "kind": "LOOP"}
	q, err := wbLogFilters(httptest.NewRequest("GET", "/?level=ERROR&task_run_id=task&attempt=0&q=hello", nil), execution)
	if err != nil {
		t.Fatal(err)
	}
	if q.Get("filters[level][IN]") != "ERROR" || q.Get("filters[level][EQUALS]") != "" || q.Get("filters[kind][IN]") != "LOOP" || q.Get("filters[attemptNumber][EQUALS]") != "0" || q.Get("filters[taskRunId][EQUALS]") != "task" || q.Get("filters[q][EQUALS]") != "hello" {
		t.Fatal("native log selection lost", q)
	}
	min, err := wbLogFilters(httptest.NewRequest("GET", "/?min_level=INFO", nil), execution)
	if err != nil || min.Get("filters[level][GREATER_THAN_OR_EQUAL_TO]") != "INFO" {
		t.Fatal("minimum level lost", min, err)
	}
	for _, query := range []string{"level=NOPE", "level=INFO&min_level=INFO", "attempt=-1", "attempt=bad", "after=bad"} {
		if _, err = wbLogFilters(httptest.NewRequest("GET", "/?"+query, nil), execution); err == nil {
			t.Fatal("invalid selection accepted", query)
		}
	}
}
func TestStreamProjectionDoesNotExposeNativeManagementContext(t *testing.T) {
	projected := wbLogEntry(wbObject{"message": "actual output", "timestamp": "2026-11-17T00:00:00Z", "level": "INFO", "tenantId": "internal", "namespace": "private", "taskRunId": "task", "attemptNumber": 0})
	if projected["tenantId"] != nil || projected["namespace"] != nil || projected["message"] != "actual output" || projected["attempt"] != 0 {
		t.Fatal("invalid public log projection", projected)
	}
}

func TestRestartedExecutionIsNotReplayable(t *testing.T) {
	summary := wbExecutionSummary(wbObject{"state": wbObject{"current": "RESTARTED"}})
	for _, item := range wbArray(summary["capabilities"]) {
		capability := wbMap(item)
		if capability["name"] == "replay" && capability["available"] == true {
			t.Fatal("an active restarted execution must not be replayed")
		}
	}
}
