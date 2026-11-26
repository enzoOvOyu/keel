package ports

import "github.com/google/uuid"

type ProvisionBootPath struct {
	TargetID, TargetPortID, SwitchID, SwitchPortID uuid.UUID
	Group, Plane                                   string
	Purposes                                       []string
	ObservedMACs                                   []string
}
