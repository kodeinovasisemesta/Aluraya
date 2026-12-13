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
	// Role is the base role (admin/clinician/...) so module actor checks treat
	// hospital roles (pendaftaran, apoteker, perawat, ...) consistently with sessions.
	err := tx.WithContext(ctx).Table("iam.users AS u").Joins("LEFT JOIN iam.roles r ON r.code = u.role").
		Select("u.id, u.facility_id, u.unit_id, u.name, COALESCE(r.base_role, u.role) AS role, u.active").
		Where("u.id = ? AND u.facility_id = ?", userID, facilityID).Take(&user).Error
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
