package people

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UserLookup func(context.Context, *gorm.DB, string, string) error
type Service struct {
	db     *gorm.DB
	master masterapi.Resolver
	users  UserLookup
	now    func() time.Time
}

func New(db *gorm.DB, master masterapi.Resolver, users UserLookup) *Service {
	return &Service{db: db, master: master, users: users, now: func() time.Time { return time.Now().UTC() }}
}
func auditID() (string, error) { return audit.NewID() }

type problem struct {
	status        int
	code, message string
}

func (e *problem) Error() string    { return e.code }
func invalid(message string) error  { return &problem{422, "INVALID_PEOPLE_DATA", message} }
func conflict(message string) error { return &problem{409, "PEOPLE_CONFLICT", message} }

var uuid = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var codePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)

func text(value string, min, max int) bool {
	n := len(strings.TrimSpace(value))
	return n >= min && n <= max
}
func professionValid(value string) bool {
	switch value {
	case "doctor", "nurse", "midwife", "pharmacist", "allied_health", "administrative":
		return true
	}
	return false
}
func period(from time.Time, until *time.Time) bool {
	return !from.IsZero() && (until == nil || (!until.IsZero() && until.After(from)))
}
func covers(from time.Time, until *time.Time, at time.Time) bool {
	return !at.Before(from) && (until == nil || at.Before(*until))
}
func activePeriod(from, until, at time.Time) bool {
	return !from.IsZero() && !until.IsZero() && !at.Before(from) && at.Before(until)
}
func checkVersion(current, input int64) error {
	if input <= 0 {
		return invalid("Versi data wajib diisi.")
	}
	if current != input {
		return conflict("Data berubah. Muat ulang sebelum menyimpan.")
	}
	return nil
}

func (s *Service) lockStaff(ctx context.Context, tx *gorm.DB, facility, id string) (Staff, error) {
	var item Staff
	if !uuid.MatchString(id) {
		return item, invalid("ID staf harus UUID yang valid.")
	}
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id = ? AND id = ?", facility, id).Take(&item).Error
	return item, err
}
func (s *Service) event(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, kind, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) requireUnit(ctx context.Context, tx *gorm.DB, facility, id string) error {
	if !uuid.MatchString(id) || s.master == nil {
		return invalid("Unit aktif yang sesuai fasilitas wajib dipilih.")
	}
	if err := s.master.ValidateUnit(ctx, tx, facility, id); err != nil {
		return invalid("Unit tidak aktif atau di luar fasilitas.")
	}
	return nil
}
func (s *Service) requireAction(ctx context.Context, tx *gorm.DB, facility, code string) error {
	if !codePattern.MatchString(code) || s.master == nil {
		return invalid("Kode tindakan aktif wajib dipilih.")
	}
	if err := s.master.ValidateAction(ctx, tx, facility, code); err != nil {
		return invalid("Kode tindakan belum aktif pada katalog fasilitas.")
	}
	return nil
}
func (s *Service) linkedUser(ctx context.Context, tx *gorm.DB, facility string, id *string) error {
	if id == nil {
		return nil
	}
	if !uuid.MatchString(*id) || s.users == nil {
		return invalid("Akun staf tidak valid.")
	}
	if err := s.users(ctx, tx, facility, *id); err != nil {
		return invalid("Akun harus aktif dan berada pada fasilitas yang sama.")
	}
	return nil
}
func (s *Service) validateGrant(ctx context.Context, tx *gorm.DB, p Privilege, now time.Time) error {
	staff, err := s.lockStaff(ctx, tx, p.FacilityID, p.StaffID)
	if err != nil {
		return err
	}
	if !staff.Active {
		return conflict("Staf tidak aktif.")
	}
	if err = s.requireUnit(ctx, tx, p.FacilityID, p.UnitID); err != nil {
		return err
	}
	if err = s.requireAction(ctx, tx, p.FacilityID, p.ActionCode); err != nil {
		return err
	}
	var c Credential
	if err = tx.WithContext(ctx).Where("id = ? AND facility_id = ? AND staff_id = ?", p.CredentialID, p.FacilityID, p.StaffID).Take(&c).Error; err != nil {
		return invalid("Credential tidak sesuai staf/fasilitas.")
	}
	if c.Status != "approved" || !activePeriod(c.ValidFrom, c.ValidUntil, now) {
		return conflict("Credential harus disetujui dan masih berlaku.")
	}
	if p.EffectiveFrom.Before(c.ValidFrom) || p.EffectiveUntil.After(c.ValidUntil) || !p.EffectiveUntil.After(now) {
		return invalid("Masa privilege harus berada dalam masa credential yang berlaku.")
	}
	var count int64
	err = tx.WithContext(ctx).Model(&Assignment{}).Where("facility_id = ? AND staff_id = ? AND unit_id = ? AND active = true AND effective_from <= ? AND (effective_until IS NULL OR effective_until >= ?)", p.FacilityID, p.StaffID, p.UnitID, p.EffectiveFrom, p.EffectiveUntil).Count(&count).Error
	if err != nil {
		return err
	}
	if count == 0 {
		return conflict("Penugasan aktif harus mencakup unit dan masa privilege.")
	}
	return nil
}

// Check evaluates the caller's own linked staff and all active domain evidence.
// Callers still need patient/encounter authorization when clinical modules exist.
func (s *Service) Check(ctx context.Context, userID, facilityID, unitID, actionCode string) (CheckResult, error) {
	now := s.now()
	result := CheckResult{Reasons: []string{}, CheckedAt: now, PatientRelationshipVerified: false}
	if !uuid.MatchString(unitID) || !codePattern.MatchString(actionCode) {
		return result, invalid("Unit UUID dan kode tindakan wajib diisi.")
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var staff Staff
		err := tx.Where("facility_id = ? AND user_id = ?", facilityID, userID).Take(&staff).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			result.Reasons = append(result.Reasons, "staff_not_linked")
			return nil
		}
		if err != nil {
			return err
		}
		result.StaffID = staff.ID
		if !staff.Active {
			result.Reasons = append(result.Reasons, "staff_inactive")
			return nil
		}
		if err = s.linkedUser(ctx, tx, facilityID, &userID); err != nil {
			result.Reasons = append(result.Reasons, "account_inactive")
			return nil
		}
		if err = s.requireUnit(ctx, tx, facilityID, unitID); err != nil {
			result.Reasons = append(result.Reasons, "unit_inactive_or_outside_scope")
			return nil
		}
		if err = s.requireAction(ctx, tx, facilityID, actionCode); err != nil {
			result.Reasons = append(result.Reasons, "action_not_active")
			return nil
		}
		var assignments int64
		if err = tx.Model(&Assignment{}).Where("facility_id = ? AND staff_id = ? AND unit_id = ? AND active = true AND effective_from <= ? AND (effective_until IS NULL OR effective_until > ?)", facilityID, staff.ID, unitID, now, now).Count(&assignments).Error; err != nil {
			return err
		}
		if assignments == 0 {
			result.Reasons = append(result.Reasons, "active_assignment_required")
			return nil
		}
		var grants []Privilege
		if err = tx.Where("facility_id = ? AND staff_id = ? AND unit_id = ? AND lower(action_code) = lower(?) AND status = 'approved' AND effective_from <= ? AND effective_until > ?", facilityID, staff.ID, unitID, actionCode, now, now).Find(&grants).Error; err != nil {
			return err
		}
		for _, grant := range grants {
			var credential Credential
			err = tx.Where("id = ? AND facility_id = ? AND staff_id = ? AND status = 'approved' AND valid_from <= ? AND valid_until > ?", grant.CredentialID, facilityID, staff.ID, now, now).Take(&credential).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			result.Allowed = true
			result.ClinicalPrivilegeVerified = true
			result.PrivilegeID = grant.ID
			return nil
		}
		result.Reasons = append(result.Reasons, "active_privilege_and_credential_required")
		return nil
	})
	return result, err
}

type CheckResult struct {
	Allowed                     bool      `json:"allowed"`
	Reasons                     []string  `json:"reasons"`
	ClinicalPrivilegeVerified   bool      `json:"clinical_privilege_verified"`
	PatientRelationshipVerified bool      `json:"patient_relationship_verified"`
	StaffID                     string    `json:"staff_id,omitempty"`
	PrivilegeID                 string    `json:"privilege_id,omitempty"`
	CheckedAt                   time.Time `json:"checked_at"`
}
