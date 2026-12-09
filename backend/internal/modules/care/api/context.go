// Package api exposes Care owner references to trusted transactional consumers.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"gorm.io/gorm"
)

type Context struct {
	Encounter         frontdeskapi.EncounterReference `json:"encounter"`
	Patient           mpiapi.IdentitySnapshot         `json:"patient"`
	StaffID           string                          `json:"staff_id"`
	Profession        string                          `json:"profession"`
	AssignmentID      string                          `json:"assignment_id,omitempty"`
	AssignmentVersion int64                           `json:"assignment_version,omitempty"`
	Snapshot          json.RawMessage                 `json:"snapshot"`
}

type ContextResolver interface {
	ResolveContext(context.Context, *gorm.DB, identityapi.Principal, string) (Context, error)
}

// LockFacility is acquired before MPI/owner rows by every Care and eMAR path.
func LockFacility(ctx context.Context, tx *gorm.DB, facility string) error {
	if tx == nil || tx.Statement == nil {
		return errors.New("Care requires an actual transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return errors.New("Care requires an actual transaction")
	}
	if len(facility) != 36 {
		return errors.New("Care facility must be UUID")
	}
	for _, prefix := range []string{"emr:", "pharmacy-dispensing:", "supply:", "diagnostics:", "revenue-billing:", "revenue-claims:", "frontdesk:", "adt:", "care:"} {
		if err := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", prefix+strings.ToLower(facility)).Error; err != nil {
			return err
		}
	}
	return nil
}
