// Package api is the supported identity boundary for other application modules.
package api

import (
	"context"
	"errors"
	"net/http"

	"aluraya/backend/internal/modules/identity"
	"gorm.io/gorm"
)

type Principal = identity.Principal

type Access interface {
	Require(permission string) func(http.Handler) http.Handler
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	return identity.PrincipalFromContext(ctx)
}

type UserRef struct {
	ID         string
	FacilityID string
	UnitID     string
	Name       string
	Role       string
	Active     bool
}

// LookupUser returns only the minimum staff linkage information in the caller's
// facility. The supplied handle may be a transaction owned by the use case.
func LookupUser(ctx context.Context, tx *gorm.DB, facilityID, userID string) (UserRef, error) {
	var user UserRef
	err := tx.WithContext(ctx).Model(&identity.User{}).
		Select("id, facility_id, unit_id, name, role, active").
		Where("id = ? AND facility_id = ?", userID, facilityID).Take(&user).Error
	return user, err
}

func ValidateUser(ctx context.Context, tx *gorm.DB, facilityID, userID string) error {
	user, err := LookupUser(ctx, tx, facilityID, userID)
	if err != nil {
		return err
	}
	if !user.Active {
		return errors.New("linked user is inactive")
	}
	return nil
}
