package flows

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"keel/services/api/internal/iam"
)

func wbLogEntry(v wbObject) wbObject {
	return wbObject{"timestamp": v["timestamp"], "level": v["level"], "message": v["message"], "task_id": v["taskId"], "task_run_id": v["taskRunId"], "attempt": v["attemptNumber"], "thread": v["thread"]}
}

// The same native selection is used by history, follow and download. LOOP logs
// must explicitly carry their kind; Kestra otherwise searches NORMAL only.
func wbLogFilters(r *http.Request, execution wbObject) (url.Values, error) {
	q := url.Values{"filters[executionId][EQUALS]": {wbString(execution["id"])}}
	if kind := wbString(execution["kind"]); kind != "" && kind != "NORMAL" {
		q.Set("filters[kind][IN]", kind)
	}
	input := r.URL.Query()
	for in, out := range map[string]string{"task_run_id": "taskRunId", "attempt": "attemptNumber", "q": "q"} {
		if value := input.Get(in); value != "" {
			if in == "attempt" {
				n, err := strconv.Atoi(value)
				if err != nil || n < 0 {
					return nil, iam.Invalid
				}
			}
			q.Set("filters["+out+"][EQUALS]", value)
		}
	}
	exact, minimum := input.Get("level"), input.Get("min_level")
	if exact != "" && minimum != "" {
		return nil, iam.Invalid
	}
	for _, level := range []string{exact, minimum} {
		switch level {
		case "", "TRACE", "DEBUG", "INFO", "WARN", "ERROR":
		default:
			return nil, iam.Invalid
		}
	}
	if exact != "" {
		q.Set("filters[level][IN]", exact)
	}
	if minimum != "" {
		q.Set("filters[level][GREATER_THAN_OR_EQUAL_TO]", minimum)
	}
	if after := input.Get("after"); after != "" {
		if _, err := time.Parse(time.RFC3339Nano, after); err != nil {
			return nil, iam.Invalid
		}
		q.Set("filters[startDate][GREATER_THAN]", after)
	}
	return q, nil
}

func (s *Service) wbLogFollow(w http.ResponseWriter, r *http.Request) error {
	_, execution, err := s.wbScopedExecution(r)
	if err != nil {
		return err
	}
	q, err := wbLogFilters(r, execution)
	if err != nil {
		return err
	}
	if err = s.Adapter.authenticate(r.Context()); err != nil {
		return dependency(err)
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", strings.TrimRight(s.Adapter.BaseURL, "/")+"/api/v1/main/logs/"+wbPath(wbString(execution["id"]))+"/follow?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	client := *s.Adapter.client
	client.Timeout = 0 // Request cancellation closes this one native stream.
	response, err := client.Do(req)
	if err != nil {
		return dependency(err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 8192))
		return dependency(&RuntimeError{StatusCode: response.StatusCode, Message: safeProblem(body)})
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	if _, err = io.WriteString(w, ": connected\n\n"); err != nil {
		return nil
	}
	_ = controller.Flush()
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var native wbObject
		if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &native) != nil || native["timestamp"] == nil || native["message"] == nil {
			continue
		}
		data, err := json.Marshal(wbLogEntry(native))
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return nil
		}
		if err = controller.Flush(); err != nil {
			return nil
		}
	}
	if r.Context().Err() == nil && scanner.Err() != nil {
		_, _ = io.WriteString(w, "event: error\ndata: {\"code\":\"LOG_STREAM_INTERRUPTED\"}\n\n")
		_ = controller.Flush()
	}
	return nil
}
