package evidence

import (
	"time"

	"github.com/google/uuid"
)

type DeliveryNetworkGroup struct {
	ID       uuid.UUID
	Label    string
	AssetIDs []uuid.UUID
}

type DeliveryNetworkInterface struct {
	AssetID uuid.UUID
	ID      uuid.UUID
	Name    string
	Label   string
}

type DeliveryNetworkPlane struct {
	ID          uuid.UUID
	Label       string
	Transport   string
	Switches    []uuid.UUID
	PortToPlane map[uuid.UUID]uuid.UUID
}

type DeliveryNetworkPath struct {
	PlaneID       uuid.UUID `json:"plane_id"`
	PlaneName     string    `json:"plane_name"`
	Transport     string    `json:"transport"`
	LocalPortID   uuid.UUID `json:"local_port_id"`
	RemoteAssetID uuid.UUID `json:"remote_asset_id"`
	RemotePortID  uuid.UUID `json:"remote_port_id"`
	Observed      bool      `json:"observed"`
}

type DeliveryRackComponent struct {
	RackID            uuid.UUID
	SystemID          uuid.UUID
	Kind              string
	ModelRevisionID   *uuid.UUID
	Expected          *int
	Planned           int
	Recorded          int
	Complete          bool
	Label             string
	References        []Reference
	PlannedReferences []Reference
}

type FacilityMeasurement struct {
	AssetID      uuid.UUID
	Metric, Unit string
	Value        float64
	ObservedAt   time.Time
	Reference    string
}
