// Package api exposes owner-validated staff references for other domains.
package api

import (
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/modules/people"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type SchedulingDoctor struct {
	ID, UserID, Name, Profession, UnitID, ActionCode string
	Version                                          int64
	Snapshot                                         json.RawMessage
}

// LookupDoctorIdentity is used for leave intake, independently of whether an
// assignment or privilege currently permits scheduling a patient session.
func LookupDoctorIdentity(ctx context.Context, tx *gorm.DB, facilityID, staffID string) (SchedulingDoctor, error) {
	var result SchedulingDoctor
	if tx == nil || tx.Statement == nil {
		return result, errors.New("doctor lookup requires transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return result, errors.New("doctor lookup requires transaction")
	}
	var staff people.Staff
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND active=true AND profession='doctor'", facilityID, staffID).Take(&staff).Error; err != nil {
		return result, err
	}
	result = SchedulingDoctor{ID: staff.ID, Name: staff.Name, Profession: staff.Profession, Version: staff.Version}
	if staff.UserID != nil {
		result.UserID = *staff.UserID
	}
	var err error
	result.Snapshot, err = json.Marshal(map[string]any{"id": staff.ID, "name": staff.Name, "profession": staff.Profession, "version": staff.Version})
	return result, err
}

// LookupSchedulingDoctor validates the entire half-open session interval. This
// reference proves staffing eligibility, never a patient relationship or consent.
func LookupSchedulingDoctor(ctx context.Context, tx *gorm.DB, facilityID, staffID, unitID, actionCode string, start, end time.Time) (SchedulingDoctor, error) {
	var result SchedulingDoctor
	if tx == nil || tx.Statement == nil {
		return result, errors.New("doctor lookup requires transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return result, errors.New("doctor lookup requires transaction")
	}
	if start.IsZero() || !end.After(start) {
		return result, errors.New("valid session interval required")
	}
	if _, err := masterapi.LookupSchedulingUnit(ctx, tx, facilityID, unitID); err != nil {
		return result, err
	}
	if _, err := masterapi.LookupSchedulingAction(ctx, tx, facilityID, actionCode, start, end); err != nil {
		return result, err
	}
	var staff people.Staff
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND active=true AND profession='doctor'", facilityID, staffID).Take(&staff).Error; err != nil {
		return result, err
	}
	var assignment people.Assignment
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND staff_id=? AND unit_id=? AND active=true AND effective_from<=? AND (effective_until IS NULL OR effective_until>=?)", facilityID, staff.ID, unitID, start, end).Order("id").Take(&assignment).Error; err != nil {
		return result, err
	}
	var grants []people.Privilege
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND staff_id=? AND unit_id=? AND lower(action_code)=lower(?) AND status='approved' AND effective_from<=? AND effective_until>=?", facilityID, staff.ID, unitID, actionCode, start, end).Order("id").Find(&grants).Error; err != nil {
		return result, err
	}
	for _, grant := range grants {
		var credential people.Credential
		err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND staff_id=? AND status='approved' AND valid_from<=? AND valid_until>=?", facilityID, grant.CredentialID, staff.ID, start, end).Take(&credential).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return result, err
		}
		userID := ""
		if staff.UserID != nil {
			userID = *staff.UserID
		}
		snapshot, err := json.Marshal(map[string]any{"id": staff.ID, "name": staff.Name, "profession": staff.Profession, "version": staff.Version, "unit_id": unitID, "action_code": grant.ActionCode, "assignment_id": assignment.ID, "assignment_version": assignment.Version, "credential_id": credential.ID, "credential_version": credential.Version, "privilege_id": grant.ID, "privilege_version": grant.Version, "checked_start": start, "checked_end": end})
		return SchedulingDoctor{ID: staff.ID, UserID: userID, Name: staff.Name, Profession: staff.Profession, UnitID: unitID, ActionCode: grant.ActionCode, Version: staff.Version, Snapshot: snapshot}, err
	}
	return result, gorm.ErrRecordNotFound
}

// ListEpisodeDoctors gives admitting staff only the selection fields. Unit,
// linked account and clinical credentials are checked again on registration.
func ListEpisodeDoctors(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	if tx == nil || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	var rows []struct{ Snapshot json.RawMessage }
	err := tx.WithContext(ctx).Model(&people.Staff{}).
		Select("jsonb_build_object('id',id,'name',name,'employee_code',employee_code,'profession',profession) AS snapshot").
		Where("facility_id=? AND active AND profession='doctor' AND user_id IS NOT NULL", facility).
		Order("name,id").Limit(limit).Offset(offset).Find(&rows).Error
	items := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.Snapshot)
	}
	return items, err
}

// DoctorStaffForUser returns the active doctor staff record linked to an
// account. It proves identity only; assignment and privilege are checked by
// LookupSchedulingDoctor for the specific unit and action.
func DoctorStaffForUser(ctx context.Context, tx *gorm.DB, facility, userID string) (string, error) {
	var staff people.Staff
	err := tx.WithContext(ctx).Where("facility_id=? AND user_id=? AND active AND profession='doctor'", facility, userID).Order("id").Take(&staff).Error
	return staff.ID, err
}

// LookupDoctorAccount returns an active doctor staff record with its linked
// account, for consultation and co-care requests (F3). It proves identity
// only: no unit assignment or privilege is implied.
func LookupDoctorAccount(ctx context.Context, tx *gorm.DB, facility, staffID string) (SchedulingDoctor, error) {
	var result SchedulingDoctor
	if tx == nil {
		return result, errors.New("doctor lookup requires transaction")
	}
	var staff people.Staff
	if err := tx.WithContext(ctx).Where("facility_id=? AND id=? AND active AND profession='doctor' AND user_id IS NOT NULL", facility, staffID).Take(&staff).Error; err != nil {
		return result, err
	}
	snapshot, err := json.Marshal(map[string]any{"id": staff.ID, "name": staff.Name, "employee_code": staff.EmployeeCode, "profession": staff.Profession})
	if err != nil {
		return result, err
	}
	return SchedulingDoctor{ID: staff.ID, UserID: *staff.UserID, Name: staff.Name, Profession: staff.Profession, Version: staff.Version, Snapshot: snapshot}, nil
}
