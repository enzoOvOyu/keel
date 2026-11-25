// Package evidence defines the read boundary between Lifecycle and fact owners.
package evidence

import (
	"time"

	"github.com/google/uuid"
)

type Baseline struct {
	Kind    string
	ID      uuid.UUID
	Layer   string
	ValidAt *time.Time
	KnownAt *time.Time
}

type Scope struct {
	AssetIDs     []uuid.UUID
	ComponentIDs []uuid.UUID
	AssetTypes   []string
	RackID       *uuid.UUID
	GroupID      *uuid.UUID
}

type Request struct {
	ComparisonType  string
	ComparisonLayer string
	Side            string
	Baseline        Baseline
	Scope           Scope
	Domains         []string
}

type Snapshot struct {
	AssetIDs []uuid.UUID
	Source   Source
	Records  []Record
	Coverage map[string]Coverage
}

// DeliveryTestExecution contains only the persisted result selected by its
// owning Flows adapter and the scope frozen at execution submission.
type DeliveryTestExecution struct {
	Report      []byte
	AssetIDs    []uuid.UUID
	StartedAt   *time.Time
	CompletedAt time.Time
}

type DeliveryTarget struct {
	ID               uuid.UUID
	Label            string
	AssetType        string
	Role             string
	ModelRevisionID  *uuid.UUID
	ModelLabel       string
	ModelFamily      string
	Group            string
	ExpectedGPUCount *int
	RackID           *uuid.UUID
	RackLabel        string
	ParentID         *uuid.UUID
	ParentLabel      string
	PlaneID          *uuid.UUID
	PlaneLabel       string
	NetworkGroups    []DeliveryNetworkGroup
	NetworkPaths     []DeliveryNetworkPath
}

type Source struct {
	Kind            string
	ID              uuid.UUID
	Label           string
	RevisionID      *uuid.UUID
	ReleaseID       *uuid.UUID
	IPAMRevisionID  *uuid.UUID
	InputRevisionID *uuid.UUID
	CapturedAt      time.Time
	ValidAt         *time.Time
	KnownAt         *time.Time
	Hash            string
}

type Coverage struct {
	State    string
	Complete bool
	Reason   string
}

type Subject struct {
	AssetID        uuid.UUID
	ComponentID    *uuid.UUID
	RelationshipID *uuid.UUID
	InterfaceID    *uuid.UUID
	Label          string
}

type Value struct {
	Text    *string
	Number  *float64
	Unit    string
	Boolean *bool
	IDs     []uuid.UUID
	Items   []string
}

type Reference struct {
	System         string
	Kind           string
	ID             uuid.UUID
	EvidenceRef    string
	SourceRevision string
	Hash           string
	Provider       string
	ObservedAt     *time.Time
	ReceivedAt     *time.Time
}

type Record struct {
	Key          string
	Rule         string
	Domain       string
	Subject      Subject
	Value        Value
	State        string
	Evidence     []Reference
	AssetMembers []uuid.UUID
	PortMembers  []uuid.UUID
	Explanation  string
	// Outcome carries a determination from a semantic comparator owned by the source.
	Outcome string
}

func (r Request) Includes(domain string) bool {
	for _, selected := range r.Domains {
		if selected == domain {
			return true
		}
	}
	return false
}
