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

type VisitJourneyReader func(context.Context, *gorm.DB, identityapi.Principal, string, bool) (*frontdeskapi.VisitJourney, error)

type VisitIntegrations struct {
	VClaim     string `json:"vclaim"`
	AntreanJKN string `json:"antrean_jkn"`
	SATUSEHAT  string `json:"satusehat"`
}

type visitSummary struct {
	Journey        *frontdeskapi.VisitJourney `json:"journey,omitempty"`
	Integrations   VisitIntegrations          `json:"integrations"`
	ID             string                     `json:"id"`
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
			err := tx.Select("id", "registered_at", "updated_at", "administrative_status", "patient_snapshot", "schedule_snapshot").
				Where("facility_id = ? AND id = ? AND encounter_kind = 'outpatient'", p.FacilityID, id).Take(&encounter).Error
			if err != nil {
				return err
			}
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
				if result.Clinical, err = readClinical(ctx, tx, p, id); err != nil {
					return err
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
			// received a non-nil EMR projection for this encounter above.
			if result.Journey, err = readJourney(ctx, tx, p, id, result.EMR != nil); err != nil {
				return err
			}
			var patient mpiapi.IdentitySnapshot
			var session struct {
				Unit   UnitRef   `json:"unit_snapshot"`
				Doctor DoctorRef `json:"doctor_snapshot"`
			}
			if err = json.Unmarshal(encounter.PatientSnapshot, &patient); err != nil {
				return err
			}
			if err = json.Unmarshal(encounter.ScheduleSnapshot, &session); err != nil {
				return err
			}
			result.ID, result.RegisteredAt = encounter.ID, encounter.RegisteredAt
			result.Name, result.MRN, result.BirthDate = patient.Canonical.Name, patient.Canonical.MRN, patient.Canonical.BirthDate
			result.Unit, result.Doctor = session.Unit.Name, session.Doctor.Name
			result.Administrative = frontdeskapi.VisitStatus{Status: encounter.AdministrativeStatus, UpdatedAt: &encounter.UpdatedAt}
			return s.event(ctx, tx, p, "frontdesk.visit_summary.read", "encounter", id, httpserver.RequestID(ctx))
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if err != nil {
			fdFailure(w, err)
			return
		}
		fdRespond(w, 200, result)
	})))
}
