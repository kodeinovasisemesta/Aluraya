package frontdesk

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

type VisitStatusReader func(context.Context, *gorm.DB, identityapi.Principal, string) (*frontdeskapi.VisitStatus, error)

// VisitJourneyReader receives whether the reader is the assigned doctor and
// whether Care granted the reader access to this encounter.
type VisitJourneyReader func(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, doctor, care bool) (*frontdeskapi.VisitJourney, error)

type VisitIntegrations struct {
	VClaim     string `json:"vclaim"`
	AntreanJKN string `json:"antrean_jkn"`
	SATUSEHAT  string `json:"satusehat"`
}

type visitSummary struct {
	Journey        *frontdeskapi.VisitJourney `json:"journey,omitempty"`
	Timeline       *VisitTimeline             `json:"timeline,omitempty"`
	Integrations   VisitIntegrations          `json:"integrations"`
	ID             string                     `json:"id"`
	Kind           string                     `json:"kind"`
	Name           string                     `json:"name"`
	MRN            string                     `json:"mrn"`
	BirthDate      *string                    `json:"birth_date"`
	Unit           string                     `json:"unit"`
	Doctor         string                     `json:"doctor"`
	RegisteredAt   time.Time                  `json:"registered_at"`
	Administrative frontdeskapi.VisitStatus   `json:"administrative"`
	Care           *frontdeskapi.VisitStatus  `json:"care,omitempty"`
	Clinical       *frontdeskapi.VisitStatus  `json:"clinical,omitempty"`
	EMR            *frontdeskapi.VisitStatus  `json:"emr,omitempty"`
	Invoice        *frontdeskapi.VisitStatus  `json:"invoice,omitempty"`
}

func (s *Service) RegisterVisitSummary(mux *http.ServeMux, access identityapi.Access, readCare, readEMR, readClinical, readInvoice VisitStatusReader, partners func(facilityID string) VisitIntegrations, readJourney VisitJourneyReader) {
	mux.Handle("GET /api/v1/frontdesk/encounters/{id}/summary", access.Require("scope.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		desk := p.HasPermission("frontdesk.read")
		if !desk && !p.HasPermission("care.read") && !p.HasPermission("emr.read") {
			fdFailure(w, fdForbidden("Akses ringkasan kunjungan tidak tersedia."))
			return
		}
		id := r.PathValue("id")
		if !fdUUID.MatchString(id) {
			fdFailure(w, fdInvalid("Referensi kunjungan harus UUID."))
			return
		}
		ctx := r.Context()
		result := visitSummary{Integrations: partners(p.FacilityID)}
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var encounter Encounter
			err := tx.Select("id", "encounter_kind", "registered_at", "updated_at", "administrative_status", "service_date", "patient_snapshot", "schedule_snapshot").
				Where("facility_id = ? AND id = ? AND encounter_kind IN ('outpatient','emergency','inpatient')", p.FacilityID, id).Take(&encounter).Error
			if err != nil {
				return err
			}
			outpatient := encounter.EncounterKind == "outpatient"
			// Care acquires its facility lock before resolving the encounter.
			if p.HasPermission("care.read") {
				if result.Care, err = readCare(ctx, tx, p, id); err != nil {
					return err
				}
			}
			if p.HasPermission("emr.read") {
				if result.EMR, err = readEMR(ctx, tx, p, id); err != nil {
					return err
				}
				if outpatient {
					if result.Clinical, err = readClinical(ctx, tx, p, id); err != nil {
						return err
					}
				}
			}
			if !desk && result.Care == nil && result.EMR == nil {
				return gorm.ErrRecordNotFound
			}
			if p.HasPermission("billing.read") {
				if result.Invoice, err = readInvoice(ctx, tx, p, id); err != nil {
					return err
				}
			}
			// A role with emr.read is insufficient. Only the assigned doctor
			// received a non-nil EMR projection for this encounter above. Likewise
			// care.read alone is insufficient: Care resolved the nurse's shift.
			if result.Journey, err = readJourney(ctx, tx, p, id, result.EMR != nil, result.Care != nil); err != nil {
				return err
			}
			var patient mpiapi.IdentitySnapshot
			if err = json.Unmarshal(encounter.PatientSnapshot, &patient); err != nil {
				return err
			}
			result.ID, result.Kind, result.RegisteredAt = encounter.ID, encounter.EncounterKind, encounter.RegisteredAt
			result.Name, result.MRN, result.BirthDate = patient.Canonical.Name, patient.Canonical.MRN, patient.Canonical.BirthDate
			if outpatient {
				var session struct {
					Unit   UnitRef   `json:"unit_snapshot"`
					Doctor DoctorRef `json:"doctor_snapshot"`
				}
				if err = json.Unmarshal(encounter.ScheduleSnapshot, &session); err != nil {
					return err
				}
				times, err := s.readVisitTimes(ctx, tx, p.FacilityID, []string{id})
				if err != nil {
					return err
				}
				if t := times[id]; t != nil {
					timeline := visitTimeline(*t, encounter.ServiceDate, wfDate(s.now()), encounter.AdministrativeStatus)
					result.Timeline = &timeline
				}
				result.Unit, result.Doctor = session.Unit.Name, session.Doctor.Name
				result.Administrative = frontdeskapi.VisitStatus{Status: encounter.AdministrativeStatus, UpdatedAt: &encounter.UpdatedAt}
			} else if err = s.episodeSummary(ctx, tx, p, id, &result); err != nil {
				return err
			}
			return s.event(ctx, tx, p, "frontdesk.visit_summary.read", "encounter", id, httpserver.RequestID(ctx))
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if err != nil {
			fdFailure(w, err)
			return
		}
		fdRespond(w, 200, result)
	})))
}

// IGD and inpatient episodes keep their own unit, doctor and status. The clinical
// outcome is shown only to the doctor who already received the EMR projection.
func (s *Service) episodeSummary(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, result *visitSummary) error {
	var episode Episode
	if err := tx.WithContext(ctx).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&episode).Error; err != nil {
		return err
	}
	var doctor DoctorRef
	if len(episode.DoctorSnapshot) > 0 {
		if err := json.Unmarshal(episode.DoctorSnapshot, &doctor); err != nil {
			return err
		}
	}
	result.Doctor, result.Unit = doctor.Name, episode.UnitID
	if s.ports.ResolveUnit != nil {
		if unit, err := s.ports.ResolveUnit(ctx, tx, p.FacilityID, episode.UnitID); err == nil && unit.Name != "" {
			result.Unit = unit.Name
		}
	}
	result.Administrative = frontdeskapi.VisitStatus{Status: episode.AdministrativeStatus, UpdatedAt: &episode.UpdatedAt}
	if result.EMR != nil {
		result.Clinical = &frontdeskapi.VisitStatus{Status: episode.ClinicalOutcome, UpdatedAt: episode.OutcomeAt}
	}
	return nil
}

// PayerCovered reports, per encounter, whether a payer other than the patient
// (BPJS, insurance or corporate) is recorded in the coverage snapshot (D1).
func PayerCovered(ctx context.Context, tx *gorm.DB, facility string, encounters []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(encounters) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   string
		Kind string
	}
	err := tx.WithContext(ctx).Raw(`SELECT id, COALESCE(coverage_snapshot #>> '{guarantor,kind}', '') AS kind
		FROM frontdesk.encounters WHERE facility_id=? AND id IN ?`, facility, encounters).Scan(&rows).Error
	for _, r := range rows {
		out[r.ID] = r.Kind != "" && r.Kind != "self_pay"
	}
	return out, err
}
