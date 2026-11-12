package ports

import "github.com/google/uuid"

// Reviewed source endpoint identity. Specifications can remain unknown.
type SourceEndpoint struct {
	AssetID uuid.UUID `json:"asset_id"`
	Name    string    `json:"name"`
}
