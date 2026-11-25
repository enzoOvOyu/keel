package evidence

import "github.com/google/uuid"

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
