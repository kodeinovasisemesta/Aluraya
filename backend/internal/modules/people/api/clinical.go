package api

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/people"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

// ValidateClinicalDoctor checks the current account-to-staff binding and valid
// privilege. The calling EMR separately proves encounter/patient relationship.
func ValidateClinicalDoctor(ctx context.Context, tx *gorm.DB, facility, actorID, staffID, unitID, actionCode string, at time.Time) (json.RawMessage, error) {
	if tx == nil || tx.Statement == nil {
		return nil, errors.New("clinical authority requires transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, errors.New("clinical authority requires transaction")
	}
	if at.IsZero() {
		return nil, errors.New("clinical authority time required")
	}
	user, err := identityapi.LookupUser(ctx, tx, facility, actorID)
	if err != nil {
		return nil, err
	}
	if !user.Active || (user.Role != "clinician" && user.Role != "admin") {
		return nil, errors.New("active clinical account required")
	}
	var staff people.Staff
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND active=true AND profession='doctor'", facility, staffID).Take(&staff).Error; err != nil {
		return nil, err
	}
	if staff.UserID == nil || !strings.EqualFold(*staff.UserID, actorID) {
		return nil, errors.New("doctor account binding differs from encounter actor")
	}
	ref, err := LookupSchedulingDoctor(ctx, tx, facility, staffID, unitID, actionCode, at, at.Add(time.Nanosecond))
	if err != nil {
		return nil, err
	}
	return ref.Snapshot, nil
}
