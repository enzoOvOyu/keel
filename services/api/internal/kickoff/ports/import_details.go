package ports

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
)

// ReviewedImportDetails carries source-backed planning data independently of
// optional catalog publication. It never represents discovered hardware.
type ReviewedImportDetails struct {
	EntityType   string            `json:"entity_type"`
	ModelName    string            `json:"model_name,omitempty"`
	Manufacturer string            `json:"manufacturer,omitempty"`
	DeviceRole   string            `json:"device_role,omitempty"`
	RackID       *uuid.UUID        `json:"rack_id,omitempty"`
	RackName     string            `json:"rack_name,omitempty"`
	UStart       float64           `json:"u_start,omitempty"`
	UHeight      float64           `json:"u_height,omitempty"`
	MountingFace string            `json:"mounting_face,omitempty"`
	Engineering  map[string]string `json:"engineering,omitempty"`
	Units        map[string]string `json:"units,omitempty"`

	GeneratedPlanning bool `json:"-"`
}

type CMDBImportDetails interface {
	ApplyImportDetails(context.Context, pgx.Tx, iam.Principal, ImportEvidence, uuid.UUID, *uuid.UUID, ImportResult, ReviewedImportDetails) (ImportResult, error)
}
