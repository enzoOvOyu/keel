package aigateway

import "testing"

func TestBaseURL(t *testing.T) {
	for _, suffix := range []string{"", "/", "/chat/completions", "/chat/completions/", "/responses", "/models"} {
		if got := BaseURL("https://example.test/v1" + suffix); got != "https://example.test/v1" {
			t.Fatal(got)
		}
	}
}
