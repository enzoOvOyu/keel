package aigateway

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestConfiguredContextWindow(t *testing.T) {
	req := Request{Prompt: "Engineering source evidence", Schema: json.RawMessage(`{}`), Context: json.RawMessage(`{"source":"` + strings.Repeat("a", 40000) + `"}`)}
	model := route{Tokens: 8192, Timeout: 120, ContextLimit: 65536, Budget: 500000}
	if _, err := requestReservation(model, req); err != nil {
		t.Fatal("64K window must accept complete source context above the old byte ceiling", err)
	}
	model.ContextLimit = 8192
	if _, err := requestReservation(model, req); !errors.Is(err, ErrContext) {
		t.Fatal("context exhaustion mislabeled", err)
	}
	model.ContextLimit = 65536
	model.Budget = 100
	if _, err := requestReservation(model, req); !errors.Is(err, ErrBudget) {
		t.Fatal("budget exhaustion mislabeled", err)
	}
}
