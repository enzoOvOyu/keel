package lifecycle

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

func TestParsePageWithEndpointSpecificLimit(t *testing.T) {
	principal := &iam.Principal{UserID: uuid.New(), SessionID: uuid.New()}
	filters := []any{"test-id", "io_errors", "count"}
	request := func(rawQuery string) *http.Request {
		r := httptest.NewRequest("GET", "/api/v1/validation/professional-tests/test-id/measurements?"+rawQuery, nil)
		return r
	}

	if _, err := parsePage(request("limit=240"), principal, filters); err != iam.Invalid {
		t.Fatalf("generic page parser should retain its 200-row ceiling, got %v", err)
	}

	page, err := parsePageWithLimits(request("limit=240"), principal, filters, 250, 1000)
	if err != nil || page.limit != 240 {
		t.Fatalf("measurement page should accept limit 240, got page=%+v err=%v", page, err)
	}
	if page, err = parsePageWithLimits(request(""), principal, filters, 250, 1000); err != nil || page.limit != 250 {
		t.Fatalf("measurement page default should be 250, got page=%+v err=%v", page, err)
	}
	if page, err = parsePageWithLimits(request("limit=1000"), principal, filters, 250, 1000); err != nil || page.limit != 1000 {
		t.Fatalf("measurement page should accept contract maximum, got page=%+v err=%v", page, err)
	}
	if _, err = parsePageWithLimits(request("limit=1001"), principal, filters, 250, 1000); err != iam.Invalid {
		t.Fatalf("measurement page should reject limits above 1000, got %v", err)
	}

	// Cursors remain bound to the same scope and filters regardless of page size.
	cursor := page.token("next-row")
	continued, err := parsePageWithLimits(request("limit=240&cursor="+*cursor), principal, filters, 250, 1000)
	if err != nil || continued.cursor != "next-row" {
		t.Fatalf("same-filter cursor should survive page-size changes, got page=%+v err=%v", continued, err)
	}
	_, err = parsePageWithLimits(request("limit=240&cursor="+*cursor), principal, []any{"test-id", "gpu_busy", "count"}, 250, 1000)
	var failure *iam.Failure
	if !errors.As(err, &failure) || failure.Code != "CURSOR_SCOPE_MISMATCH" {
		t.Fatalf("cursor should remain bound to measurement filters, got %v", err)
	}
}
