package ports

import "github.com/google/uuid"

// EndpointScope preserves qualifiers explicitly provided in separate source columns.
type EndpointScope struct{ Slot, Channel string }

// Reviewed source endpoint identity. Specifications can remain unknown.
type SourceEndpoint struct {
	AssetID uuid.UUID  `json:"asset_id"`
	Name    string     `json:"name"`
	PortID  *uuid.UUID `json:"port_id,omitempty"`
}
