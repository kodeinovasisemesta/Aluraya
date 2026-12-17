package people

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	s.registerAttendance(mux, access)
	s.registerPayroll(mux, access)
	for _, kind := range []string{"staff", "assignments", "credentials", "privileges"} {
		mux.Handle("GET /api/v1/people/"+kind, access.Require("people.read")(http.HandlerFunc(s.list(kind))))
		mux.Handle("POST /api/v1/people/"+kind, access.Require("people.write")(http.HandlerFunc(s.create(kind))))
		mux.Handle("PATCH /api/v1/people/"+kind+"/{id}", access.Require("people.write")(http.HandlerFunc(s.patch(kind))))
	}
	for _, kind := range []string{"credentials", "privileges"} {
		for _, action := range []string{"submit", "approve", "revoke"} {
			permission := "people.write"
			if action == "approve" || action == "revoke" {
				permission = "people.review"
			}
			mux.Handle("POST /api/v1/people/"+kind+"/{id}/"+action, access.Require(permission)(http.HandlerFunc(s.transition(kind, action))))
		}
	}
	mux.Handle("GET /api/v1/people/privilege-check", access.Require("clinical.privilege.check")(http.HandlerFunc(s.handleCheck)))
}

func response(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, err error) {
	var p *problem
	if errors.As(err, &p) {
		response(w, p.status, map[string]any{"error": map[string]string{"code": p.code, "message": p.message}})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response(w, 404, map[string]any{"error": map[string]string{"code": "PEOPLE_NOT_FOUND", "message": "Data staf tidak ditemukan pada fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "23505" || state.SQLState() == "23503" || state.SQLState() == "23514") {
		response(w, 409, map[string]any{"error": map[string]string{"code": "PEOPLE_CONSTRAINT", "message": "Data duplikat atau referensi tidak sesuai."}})
		return
	}
	response(w, 503, map[string]any{"error": map[string]string{"code": "PEOPLE_UNAVAILABLE", "message": "Layanan staf belum tersedia. Coba lagi."}})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeLimit(w, r, v, 32<<10)
}
func decodeLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		failure(w, &problem{415, "JSON_REQUIRED", "Gunakan data JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		failure(w, invalid("Isi permintaan tidak valid."))
		return false
	}
	return true
}
func principal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		failure(w, &problem{401, "UNAUTHENTICATED", "Silakan masuk."})
	}
	return p, ok
}
func table(kind string) string {
	switch kind {
	case "staff":
		return "people.staff"
	case "assignments":
		return "people.assignments"
	case "credentials":
		return "people.credentials"
	case "privileges":
		return "people.privileges"
	}
	panic("unsupported people kind")
}
func (s *Service) list(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		limit, offset := 50, 0
		if value := r.URL.Query().Get("limit"); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 100 {
				failure(w, invalid("Limit harus 1–100."))
				return
			}
			limit = n
		}
		if value := r.URL.Query().Get("offset"); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || n > 1000000 {
				failure(w, invalid("Offset tidak valid."))
				return
			}
			offset = n
		}
		q := s.db.WithContext(r.Context()).Table(table(kind)).Where("facility_id = ?", p.FacilityID).Order("created_at DESC,id").Limit(limit).Offset(offset)
		if staff := r.URL.Query().Get("staff_id"); staff != "" {
			if !uuid.MatchString(staff) || kind == "staff" {
				failure(w, invalid("Filter staf tidak valid."))
				return
			}
			q = q.Where("staff_id = ?", staff)
		}
		if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
			if len(search) > 120 {
				failure(w, invalid("Pencarian terlalu panjang."))
				return
			}
			if kind == "staff" {
				q = q.Where("name ILIKE ? OR employee_code ILIKE ?", "%"+search+"%", "%"+search+"%")
			}
		}
		var items any
		switch kind {
		case "staff":
			v := []Staff{}
			if err := q.Find(&v).Error; err != nil {
				failure(w, err)
				return
			}
			items = v
		case "assignments":
			v := []Assignment{}
			if err := q.Find(&v).Error; err != nil {
				failure(w, err)
				return
			}
			items = v
		case "credentials":
			v := []Credential{}
			if err := q.Find(&v).Error; err != nil {
				failure(w, err)
				return
			}
			items = v
		case "privileges":
			v := []Privilege{}
			if err := q.Find(&v).Error; err != nil {
				failure(w, err)
				return
			}
			items = v
		}
		response(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
	}
}

type staffInput struct {
	Version      int64   `json:"version"`
	EmployeeCode string  `json:"employee_code"`
	Name         string  `json:"name"`
	Profession   string  `json:"profession"`
	UserID       *string `json:"user_id"`
	Active       *bool   `json:"active"`
}
type assignmentInput struct {
	Version        int64      `json:"version"`
	StaffID        string     `json:"staff_id"`
	UnitID         string     `json:"unit_id"`
	EffectiveFrom  time.Time  `json:"effective_from"`
	EffectiveUntil *time.Time `json:"effective_until"`
	Active         *bool      `json:"active"`
}
type credentialInput struct {
	Version      int64     `json:"version"`
	StaffID      string    `json:"staff_id"`
	DocumentType string    `json:"document_type"`
	Number       string    `json:"number"`
	Issuer       string    `json:"issuer"`
	ValidFrom    time.Time `json:"valid_from"`
	ValidUntil   time.Time `json:"valid_until"`
	SupersedesID *string   `json:"supersedes_id"`
}
type privilegeInput struct {
	Version        int64     `json:"version"`
	StaffID        string    `json:"staff_id"`
	CredentialID   string    `json:"credential_id"`
	UnitID         string    `json:"unit_id"`
	ActionCode     string    `json:"action_code"`
	EffectiveFrom  time.Time `json:"effective_from"`
	EffectiveUntil time.Time `json:"effective_until"`
	SupersedesID   *string   `json:"supersedes_id"`
}

func (s *Service) create(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id, err := auditID()
		if err != nil {
			failure(w, err)
			return
		}
		now := s.now()
		var item any
		switch kind {
		case "staff":
			var in staffInput
			if !decode(w, r, &in) {
				return
			}
			if !codePattern.MatchString(strings.TrimSpace(in.EmployeeCode)) || !text(in.Name, 2, 160) || !professionValid(in.Profession) {
				failure(w, invalid("Kode, nama dan profesi staf wajib diisi dengan benar."))
				return
			}
			v := Staff{ID: id, FacilityID: p.FacilityID, EmployeeCode: strings.ToUpper(strings.TrimSpace(in.EmployeeCode)), Name: strings.TrimSpace(in.Name), Profession: in.Profession, UserID: in.UserID, Active: true, Version: 1, CreatedBy: p.ID, UpdatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
			if in.Active != nil {
				v.Active = *in.Active
			}
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				if e := s.linkedUser(r.Context(), tx, p.FacilityID, v.UserID); e != nil {
					return e
				}
				if e := tx.Create(&v).Error; e != nil {
					return e
				}
				return s.event(r, tx, p, "people.staff.created", "staff", id)
			})
			item = v
		case "assignments":
			var in assignmentInput
			if !decode(w, r, &in) {
				return
			}
			if !period(in.EffectiveFrom, in.EffectiveUntil) {
				failure(w, invalid("Masa penugasan tidak valid."))
				return
			}
			v := Assignment{ID: id, FacilityID: p.FacilityID, StaffID: in.StaffID, UnitID: in.UnitID, EffectiveFrom: in.EffectiveFrom, EffectiveUntil: in.EffectiveUntil, Active: true, Version: 1, CreatedBy: p.ID, UpdatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
			if in.Active != nil {
				v.Active = *in.Active
			}
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				staff, e := s.lockStaff(r.Context(), tx, p.FacilityID, v.StaffID)
				if e != nil {
					return e
				}
				if !staff.Active {
					return conflict("Staf tidak aktif.")
				}
				if e = s.requireUnit(r.Context(), tx, p.FacilityID, v.UnitID); e != nil {
					return e
				}
				if e = tx.Create(&v).Error; e != nil {
					return e
				}
				return s.event(r, tx, p, "people.assignment.created", "assignment", id)
			})
			item = v
		case "credentials":
			var in credentialInput
			if !decode(w, r, &in) {
				return
			}
			if !text(in.DocumentType, 2, 80) || !text(in.Number, 2, 120) || !text(in.Issuer, 2, 160) || !period(in.ValidFrom, &in.ValidUntil) {
				failure(w, invalid("Dokumen, nomor, penerbit dan masa credential wajib diisi."))
				return
			}
			v := Credential{Review: Review{ID: id, FacilityID: p.FacilityID, StaffID: in.StaffID, Status: "draft", SupersedesID: in.SupersedesID, Version: 1, CreatedBy: p.ID, PreparedBy: p.ID, CreatedAt: now, UpdatedAt: now}, DocumentType: strings.TrimSpace(in.DocumentType), Number: strings.TrimSpace(in.Number), Issuer: strings.TrimSpace(in.Issuer), ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil}
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				if _, e := s.lockStaff(r.Context(), tx, p.FacilityID, v.StaffID); e != nil {
					return e
				}
				if e := s.supersedes(tx, "credentials", v.SupersedesID, p.FacilityID, v.StaffID); e != nil {
					return e
				}
				if e := tx.Create(&v).Error; e != nil {
					return e
				}
				return s.event(r, tx, p, "people.credential.created", "credential", id)
			})
			item = v
		case "privileges":
			var in privilegeInput
			if !decode(w, r, &in) {
				return
			}
			if !period(in.EffectiveFrom, &in.EffectiveUntil) || !uuid.MatchString(in.CredentialID) || !codePattern.MatchString(in.ActionCode) {
				failure(w, invalid("Credential, kode dan masa privilege tidak valid."))
				return
			}
			v := Privilege{Review: Review{ID: id, FacilityID: p.FacilityID, StaffID: in.StaffID, Status: "draft", SupersedesID: in.SupersedesID, Version: 1, CreatedBy: p.ID, PreparedBy: p.ID, CreatedAt: now, UpdatedAt: now}, CredentialID: in.CredentialID, UnitID: in.UnitID, ActionCode: strings.TrimSpace(in.ActionCode), EffectiveFrom: in.EffectiveFrom, EffectiveUntil: in.EffectiveUntil}
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				if _, e := s.lockStaff(r.Context(), tx, p.FacilityID, v.StaffID); e != nil {
					return e
				}
				if e := s.requireUnit(r.Context(), tx, p.FacilityID, v.UnitID); e != nil {
					return e
				}
				if e := s.requireAction(r.Context(), tx, p.FacilityID, v.ActionCode); e != nil {
					return e
				}
				var count int64
				if e := tx.Model(&Credential{}).Where("id = ? AND facility_id = ? AND staff_id = ?", v.CredentialID, p.FacilityID, v.StaffID).Count(&count).Error; e != nil {
					return e
				}
				if count != 1 {
					return invalid("Credential tidak sesuai staf.")
				}
				if e := s.supersedes(tx, "privileges", v.SupersedesID, p.FacilityID, v.StaffID); e != nil {
					return e
				}
				if e := tx.Create(&v).Error; e != nil {
					return e
				}
				return s.event(r, tx, p, "people.privilege.created", "privilege", id)
			})
			item = v
		}
		if err != nil {
			failure(w, err)
			return
		}
		response(w, 201, map[string]any{"item": item})
	}
}

func (s *Service) supersedes(tx *gorm.DB, kind string, id *string, facility, staff string) error {
	if id == nil {
		return nil
	}
	if !uuid.MatchString(*id) {
		return invalid("Referensi versi terdahulu tidak valid.")
	}
	var previous struct{ Status string }
	if e := tx.Table(table(kind)).Select("status").Where("id = ? AND facility_id = ? AND staff_id = ?", *id, facility, staff).Take(&previous).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return invalid("Referensi versi terdahulu tidak sesuai staf.")
		}
		return e
	}
	if previous.Status != "revoked" {
		return conflict("Cabut versi terdahulu sebelum membuat koreksi penggantinya.")
	}
	return nil
}
