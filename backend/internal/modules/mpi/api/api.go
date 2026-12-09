// Package api exposes identity references only. Resolution and reference-use
// recording do not establish consent, patient relationship or clinical access.
package api

import (
	"context"
	"errors"
	"gorm.io/gorm"
)

type Resolution struct {
	RequestedPatientID string   `json:"requested_patient_id"`
	CanonicalPatientID string   `json:"canonical_patient_id"`
	MRN                string   `json:"mrn"`
	Version            int64    `json:"version"`
	AliasChain         []string `json:"alias_chain"`
}
type Resolver interface {
	ResolveReference(context.Context, *gorm.DB, string, string) (Resolution, error)
}

// ErrAmbiguousMRN means more than one stored MRN matched without regard to case.
// Callers must not choose one automatically.
var ErrAmbiguousMRN = errors.New("ambiguous medical record number")

// ExactMRNResolver is a narrow, facility-scoped lookup for authorized callers.
// It resolves an old MRN through MPI's canonical alias chain.
type ExactMRNResolver interface {
	ResolveExactMRN(context.Context, *gorm.DB, string, string) (Resolution, error)
}

// ReferenceGroupResolver supports authorized domain searches across current MPI
// aliases without exposing identity tables or rewriting historical source IDs.
type ReferenceGroupResolver interface {
	ResolveReferenceIDs(context.Context, *gorm.DB, string, string) ([]string, error)
}
type ReferenceRecorder interface {
	RecordReferenceUse(context.Context, *gorm.DB, string, string, string, string) error
}

// IdentityReference intentionally excludes national identifiers, contact data
// and family/evidence details from financial identity snapshots.
type IdentityReference struct {
	ID             string  `json:"id"`
	MRN            string  `json:"mrn"`
	Name           string  `json:"name"`
	BirthDate      *string `json:"birth_date"`
	Sex            string  `json:"sex"`
	IdentityStatus string  `json:"identity_status"`
	Version        int64   `json:"version"`
}
type IdentitySnapshot struct {
	Original   IdentityReference `json:"original"`
	Canonical  IdentityReference `json:"canonical"`
	Resolution Resolution        `json:"resolution"`
}
type Snapshotter interface {
	SnapshotReference(context.Context, *gorm.DB, string, string) (IdentitySnapshot, error)
}
