package aigateway

import "strings"

// BaseURL accepts a base address or a full API endpoint. The chosen protocol
// still determines the endpoint; entering a URL never changes that choice.
func BaseURL(raw string) string {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	for _, suffix := range []string{"/chat/completions", "/responses", "/models"} {
		if strings.HasSuffix(base, suffix) {
			return strings.TrimSuffix(base, suffix)
		}
	}
	return base
}
