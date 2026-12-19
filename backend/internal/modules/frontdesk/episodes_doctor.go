package frontdesk

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// G5: the doctor on duty in an IGD unit sees the unit's active patients on the
// board, may take over a patient, and the responsible doctor may delegate a
// patient to another doctor. Every new doctor must hold a current assignment,
// credential and privilege for the episode's unit and action, exactly as at
// registration. The registration doctor on the encounter stays unchanged; the
// episode row carries the current responsible doctor that EMR and Care follow.

// unitDoctor reports whether p sees v on the IGD board as a doctor of that unit
// without being its responsible doctor. It does not open the episode record.
func (s *EpisodeService) unitDoctor(p identityapi.Principal, v Episode) bool {
	return v.Kind == "emergency" && v.Status == "active" && p.Role == "clinician" &&
		p.HasPermission("episodes.clinical") && strings.EqualFold(v.UnitID, p.UnitID)
}

func (s *EpisodeService) registerDoctorRoutes(add func(method, path, permission string, h http.HandlerFunc)) {
	add("GET", "/{id}/doctor-candidates", "episodes.clinical", s.doctorCandidatesHTTP)
	add("POST", "/{id}/take-over", "episodes.clinical", s.takeOverHTTP)
	add("POST", "/{id}/delegate", "episodes.clinical", s.delegateHTTP)
}

// openForDoctorChange: only an active IGD episode without a clinical outcome
// changes its responsible doctor here. Inpatient DPJP changes belong to F3.
func openForDoctorChange(v Episode) error {
	if v.Kind != "emergency" || v.Status != "active" || v.ClinicalOutcome != "pending" {
		return fdConflict("Dokter penanggung jawab hanya dapat diganti pada episode IGD aktif yang belum memiliki hasil akhir.")
	}
	return nil
}

func (s *EpisodeService) eligibleDoctor(ctx context.Context, tx *gorm.DB, facility, staffID string, v Episode) (DoctorRef, error) {
	d, e := s.core.ports.ResolveDoctor(ctx, tx, facility, staffID, v.UnitID, v.ActionCode, s.now(), s.now().Add(time.Microsecond))
	if e != nil || !fdUUID.MatchString(d.UserID) {
		return d, fdConflict("Dokter tujuan tidak memiliki penugasan, STR/SIP atau kewenangan yang berlaku untuk unit dan tindakan episode ini.")
	}
	return d, nil
}

func (s *EpisodeService) assignDoctor(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in EpisodeAction, doctor DoctorRef, action, request string) (Episode, error) {
	v, e := s.episode(ctx, tx, p.FacilityID, id, true)
	if e != nil {
		return v, e
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return v, e
	}
	if e = openForDoctorChange(v); e != nil {
		return v, e
	}
	if strings.EqualFold(v.DoctorUserID, doctor.UserID) {
		return v, fdConflict("Dokter tersebut sudah menjadi dokter penanggung jawab episode ini.")
	}
	e = s.save(ctx, tx, p, &v, map[string]any{"doctor_staff_id": doctor.ID, "doctor_user_id": doctor.UserID, "doctor_snapshot": epJSON(doctor)}, action, in.Reason, in.EvidenceRef, request)
	return v, e
}

// takeOverHTTP: a doctor of the unit becomes the responsible doctor.
func (s *EpisodeService) takeOverHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in EpisodeAction
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in)
	data, replay, e := s.takeOver(r.Context(), p, strings.ToLower(r.PathValue("id")), in, requestID(r))
	s.answer(w, data, replay, e)
}

// delegateHTTP: the responsible doctor (or an administrator) hands the patient
// to another doctor who is eligible for the unit and action.
func (s *EpisodeService) delegateHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		EpisodeAction
		DoctorStaffID string `json:"doctor_staff_id"`
	}
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in.EpisodeAction)
	in.DoctorStaffID = strings.ToLower(in.DoctorStaffID)
	if !fdUUID.MatchString(in.DoctorStaffID) {
		fdFailure(w, fdInvalid("Pilih dokter tujuan."))
		return
	}
	data, replay, e := s.delegate(r.Context(), p, strings.ToLower(r.PathValue("id")), in.EpisodeAction, in.DoctorStaffID, requestID(r))
	s.answer(w, data, replay, e)
}

type doctorCandidate struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	EmployeeCode string `json:"employee_code"`
}

// doctorCandidatesHTTP lists doctors who may receive this episode now, for the
// responsible doctor or an administrator. Names and codes only.
func (s *EpisodeService) doctorCandidatesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	items, e := s.doctorCandidates(r.Context(), p, r.PathValue("id"))
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items})
}

func (s *EpisodeService) takeOver(ctx context.Context, p identityapi.Principal, id string, in EpisodeAction, request string) (json.RawMessage, bool, error) {
	validate := func(tx *gorm.DB) error {
		v, e := s.episode(ctx, tx, p.FacilityID, id, false)
		if e != nil {
			return e
		}
		if !s.unitDoctor(p, v) {
			return fdForbidden("Hanya dokter yang bertugas di unit IGD pasien dapat mengambil alih.")
		}
		_, e = s.patient(ctx, tx, p.FacilityID, v.OriginalPatientID, in.EpisodePatientContext)
		return e
	}
	return s.operation(ctx, p, "episode."+id+".take-over", in, in, true, validate, func(tx *gorm.DB) (any, error) {
		if s.ports.DoctorStaffForUser == nil {
			return nil, fdConflict("Kontrak data dokter belum dikonfigurasi.")
		}
		staff, e := s.ports.DoctorStaffForUser(ctx, tx, p.FacilityID, p.ID)
		if e != nil {
			return nil, fdForbidden("Akun ini belum tertaut ke data dokter aktif.")
		}
		current, e := s.episode(ctx, tx, p.FacilityID, id, false)
		if e != nil {
			return nil, e
		}
		doctor, e := s.eligibleDoctor(ctx, tx, p.FacilityID, staff, current)
		if e != nil {
			return nil, e
		}
		if doctor.UserID != p.ID {
			return nil, fdForbidden("Data dokter tidak tertaut ke akun ini.")
		}
		v, e := s.assignDoctor(ctx, tx, p, id, in, doctor, "doctor_taken_over", request)
		return map[string]any{"item": v}, e
	})
}

func (s *EpisodeService) delegate(ctx context.Context, p identityapi.Principal, id string, in EpisodeAction, staffID, request string) (json.RawMessage, bool, error) {
	validate := func(tx *gorm.DB) error {
		v, e := s.episode(ctx, tx, p.FacilityID, id, false)
		if e != nil {
			return e
		}
		if p.Role != "admin" {
			if e = s.doctor(ctx, tx, p, v); e != nil {
				return e
			}
		}
		_, e = s.patient(ctx, tx, p.FacilityID, v.OriginalPatientID, in.EpisodePatientContext)
		return e
	}
	payload := struct {
		EpisodeAction
		DoctorStaffID string `json:"doctor_staff_id"`
	}{in, staffID}
	return s.operation(ctx, p, "episode."+id+".delegate", in, payload, true, validate, func(tx *gorm.DB) (any, error) {
		current, e := s.episode(ctx, tx, p.FacilityID, id, false)
		if e != nil {
			return nil, e
		}
		doctor, e := s.eligibleDoctor(ctx, tx, p.FacilityID, staffID, current)
		if e != nil {
			return nil, e
		}
		v, e := s.assignDoctor(ctx, tx, p, id, in, doctor, "doctor_delegated", request)
		return map[string]any{"item": v}, e
	})
}

func (s *EpisodeService) doctorCandidates(ctx context.Context, p identityapi.Principal, id string) ([]doctorCandidate, error) {
	items := []doctorCandidate{}
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		if s.ports.ListReferences == nil {
			return fdConflict("Referensi dokter belum dikonfigurasi.")
		}
		v, e := s.episode(ctx, tx, p.FacilityID, id, false)
		if e != nil {
			return e
		}
		if p.Role != "admin" {
			if e = s.doctor(ctx, tx, p, v); e != nil {
				return e
			}
		}
		if e = openForDoctorChange(v); e != nil {
			return e
		}
		rows, e := s.ports.ListReferences(ctx, tx, p.FacilityID, "doctor", 100, 0)
		if e != nil {
			return e
		}
		for _, raw := range rows {
			var row doctorCandidate
			if json.Unmarshal(raw, &row) != nil || strings.EqualFold(row.ID, v.DoctorStaffID) {
				continue
			}
			if _, e := s.eligibleDoctor(ctx, tx, p.FacilityID, row.ID, v); e == nil {
				items = append(items, row)
			}
		}
		return nil
	})
	return items, e
}
