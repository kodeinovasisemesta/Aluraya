package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/modules/people"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ValidateCareNurse(ctx context.Context, tx *gorm.DB, facility, actor, staffID, unit, action string, at time.Time) (json.RawMessage, error) {
	if tx == nil || tx.Statement == nil {
		return nil, errors.New("nursing authority requires transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, errors.New("nursing authority requires transaction")
	}
	if at.IsZero() {
		return nil, gorm.ErrInvalidData
	}
	user, err := identityapi.LookupUser(ctx, tx, facility, actor)
	if err != nil {
		return nil, err
	}
	if !user.Active || (user.Role != "admin" && user.Role != "clinician") {
		return nil, errors.New("inactive nursing account")
	}
	if _, err = masterapi.LookupSchedulingUnit(ctx, tx, facility, unit); err != nil {
		return nil, err
	}
	if _, err = masterapi.LookupSchedulingAction(ctx, tx, facility, action, at, at.Add(time.Nanosecond)); err != nil {
		return nil, err
	}
	var staff people.Staff
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND profession IN ('nurse','midwife') AND active=true", facility, staffID).Take(&staff).Error; err != nil {
		return nil, err
	}
	if staff.UserID == nil || !strings.EqualFold(*staff.UserID, actor) {
		return nil, errors.New("nursing account binding differs")
	}
	var assignment people.Assignment
	if err = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND staff_id=? AND unit_id=? AND active=true AND effective_from<=? AND (effective_until IS NULL OR effective_until>?)", facility, staff.ID, unit, at, at).Order("id").Take(&assignment).Error; err != nil {
		return nil, err
	}
	var grants []people.Privilege
	if err = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND staff_id=? AND unit_id=? AND lower(action_code)=lower(?) AND status='approved' AND effective_from<=? AND effective_until>?", facility, staff.ID, unit, action, at, at).Order("id").Find(&grants).Error; err != nil {
		return nil, err
	}
	for _, grant := range grants {
		var credential people.Credential
		err = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND staff_id=? AND id=? AND status='approved' AND valid_from<=? AND valid_until>?", facility, staff.ID, grant.CredentialID, at, at).Take(&credential).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"id": staff.ID, "user_id": actor, "name": staff.Name, "profession": staff.Profession, "version": staff.Version, "unit_id": unit, "action_code": grant.ActionCode, "assignment_id": assignment.ID, "assignment_version": assignment.Version, "credential_id": credential.ID, "credential_version": credential.Version, "privilege_id": grant.ID, "privilege_version": grant.Version, "checked_at": at})
	}
	return nil, gorm.ErrRecordNotFound
}
func ListCareStaff(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	if tx == nil || tx.Statement == nil {
		return nil, gorm.ErrInvalidData
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, gorm.ErrInvalidData
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	var staff []people.Staff
	if err := tx.WithContext(ctx).Where("facility_id=? AND profession IN ('nurse','midwife') AND active=true AND user_id IS NOT NULL", facility).Order("name,id").Limit(limit).Offset(offset).Find(&staff).Error; err != nil {
		return nil, err
	}
	items := []json.RawMessage{}
	for _, s := range staff {
		user, err := identityapi.LookupUser(ctx, tx, facility, *s.UserID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !user.Active {
			continue
		}
		authorities, err := careAuthorities(ctx, tx, facility, s.ID, time.Now().UTC())
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(map[string]any{"id": s.ID, "name": s.Name, "user_id": user.ID, "version": s.Version, "profession": s.Profession, "authorities": authorities})
		if err != nil {
			return nil, err
		}
		items = append(items, raw)
	}
	return items, nil
}

// CareAuthority is one unit and action a nurse may be put on shift for right
// now: an approved privilege backed by an approved credential and an active
// People assignment on that unit, the same checks ValidateCareNurse applies.
type CareAuthority struct {
	UnitID     string    `json:"unit_id"`
	ActionCode string    `json:"action_code"`
	Until      time.Time `json:"until"`
}

func careAuthorities(ctx context.Context, tx *gorm.DB, facility, staffID string, at time.Time) ([]CareAuthority, error) {
	items := []CareAuthority{}
	err := tx.WithContext(ctx).Raw(`SELECT p.unit_id::text AS unit_id, p.action_code, min(LEAST(p.effective_until, c.valid_until)) AS until
		FROM people.privileges p
		JOIN people.credentials c ON c.facility_id=p.facility_id AND c.staff_id=p.staff_id AND c.id=p.credential_id AND c.status='approved' AND c.valid_from<=? AND c.valid_until>?
		WHERE p.facility_id=? AND p.staff_id=? AND p.status='approved' AND p.effective_from<=? AND p.effective_until>?
		AND EXISTS (SELECT 1 FROM people.assignments a WHERE a.facility_id=p.facility_id AND a.staff_id=p.staff_id AND a.unit_id=p.unit_id AND a.active=true AND a.effective_from<=? AND (a.effective_until IS NULL OR a.effective_until>?))
		GROUP BY p.unit_id, p.action_code ORDER BY p.unit_id, p.action_code`, at, at, facility, staffID, at, at, at, at).Scan(&items).Error
	return items, err
}

// NurseProcedureCodes lists the actions a nurse holds on one unit right now,
// with the same credential, privilege and assignment checks as ValidateCareNurse.
func NurseProcedureCodes(ctx context.Context, tx *gorm.DB, facility, staffID, unitID string, at time.Time) ([]string, error) {
	authorities, err := careAuthorities(ctx, tx, facility, staffID, at)
	if err != nil {
		return nil, err
	}
	codes := []string{}
	for _, a := range authorities {
		if strings.EqualFold(a.UnitID, unitID) {
			codes = append(codes, a.ActionCode)
		}
	}
	return codes, nil
}
