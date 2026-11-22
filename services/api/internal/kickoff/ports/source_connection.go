package ports

import (
	"strings"

	"github.com/google/uuid"
)

// EndpointScope preserves qualifiers explicitly provided in separate source columns.
type EndpointScope struct{ Slot, Channel string }

// Reviewed source endpoint identity. Specifications can remain unknown.
type SourceEndpoint struct {
	AssetID          uuid.UUID  `json:"asset_id"`
	Name             string     `json:"name"`
	PortID           *uuid.UUID `json:"port_id,omitempty"`
	AssetCandidateID *uuid.UUID `json:"asset_candidate_id,omitempty"`
	OwnerLabel       string     `json:"owner_label,omitempty"`
}

// SplitEndpoint keeps explicit owner/port columns authoritative, including names containing '/'.
func SplitEndpoint(reference, owner string) (string, string, bool) {
	if owner != "" {
		if port, ok := strings.CutPrefix(reference, owner+"/"); ok {
			return owner, strings.TrimSpace(port), true
		}
	}
	return strings.Cut(reference, "/")
}
