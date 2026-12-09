package emr

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

type pendingProcedure struct {
	ID             string    `json:"id"`
	EncounterID    string    `json:"encounter_id"`
	Code           string    `json:"code"`
	Quantity       string    `json:"quantity"`
	OccurredAt     time.Time `json:"occurred_at"`
	PatientID      string    `json:"patient_id"`
	PatientVersion int64     `json:"patient_version"`
	PatientName    string    `json:"patient_name"`
	MRN            string    `json:"mrn"`
	BirthDate      *string   `json:"birth_date"`
}

func (s *Service) pendingProcedure(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string) (OutpatientProcedure, error) {
	var row OutpatientProcedure
	if !emrUUID.MatchString(id) {
		return row, emrInvalid("Bukti tindakan tidak sah.")
	}
	err := tx.WithContext(ctx).Select("id,encounter_id,original_patient_id,code,quantity,occurred_at").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&row).Error
	return row, err
}
func (s *Service) registerPendingProcedureBilling(mux *http.ServeMux, access identityapi.Access, ports ProcedurePorts) {
	mux.Handle("GET /api/v1/revenue/billing/pending-procedures", access.Require("billing.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		limit, offset, err := emrPage(r)
		if err != nil {
			emrFailure(w, err)
			return
		}
		rows := []OutpatientProcedure{}
		items := []pendingProcedure{}
		err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if s.ports.MPIIdentitySnapshots == nil {
				return emrInvalid("Identitas pasien belum tersedia.")
			}
			if err := tx.Model(&OutpatientProcedure{}).Select("id,encounter_id,original_patient_id,code,quantity,occurred_at").Where("facility_id=? AND NOT EXISTS (SELECT 1 FROM emr.outpatient_procedure_charges c WHERE c.facility_id=emr.outpatient_procedures.facility_id AND c.procedure_id=emr.outpatient_procedures.id)", p.FacilityID).Order("occurred_at,id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				patient, err := s.ports.MPIIdentitySnapshots.SnapshotReference(r.Context(), tx, p.FacilityID, row.OriginalPatientID)
				if err != nil {
					return err
				}
				items = append(items, pendingProcedure{ID: row.ID, EncounterID: row.EncounterID, Code: row.Code, Quantity: row.Quantity, OccurredAt: row.OccurredAt, PatientID: patient.Canonical.ID, PatientVersion: patient.Canonical.Version, PatientName: patient.Canonical.Name, MRN: patient.Canonical.MRN, BirthDate: patient.Canonical.BirthDate})
			}
			return s.event(r.Context(), tx, p, "emr.pending_procedures.read", "emr_procedure", "", httpserver.RequestID(r.Context()))
		})
		if err != nil {
			emrFailure(w, err)
			return
		}
		emrRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": len(rows) == limit})
	})))
	mux.Handle("GET /api/v1/revenue/billing/procedures/{id}/tariffs", access.Require("billing.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var items any
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			row, e := s.pendingProcedure(r.Context(), tx, p, r.PathValue("id"))
			if e != nil {
				return e
			}
			var receipt procedureCharge
			if e = tx.Where("facility_id=? AND procedure_id=?", p.FacilityID, row.ID).Take(&receipt).Error; e == nil {
				return emrConflict("Biaya untuk tindakan ini sudah tercatat.")
			} else if !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
			coverage, e := procedureCoverage(r.Context(), tx, p, ports, row.EncounterID)
			if e != nil {
				return e
			}
			if ports.Tariffs == nil {
				return emrInvalid("Referensi tarif belum tersedia.")
			}
			items, e = ports.Tariffs(r.Context(), tx, p.FacilityID, row.Code, row.OccurredAt, coverage.ContractID, coverage.ServiceClassID)
			if e != nil {
				return procedurePricingError(e)
			}
			return s.event(r.Context(), tx, p, "emr.procedure.billing_tariffs_read", "emr_procedure", row.ID, httpserver.RequestID(r.Context()))
		})
		if err != nil {
			emrFailure(w, err)
			return
		}
		emrRespond(w, 200, map[string]any{"items": items})
	})))
	mux.Handle("POST /api/v1/revenue/billing/procedures/{id}/charge", access.Require("billing.write")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var in procedureChargeInput
		if !emrDecode(w, r, &in) {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		if !emrUUID.MatchString(id) || !emrUUID.MatchString(in.PatientID) || !emrUUID.MatchString(in.TariffID) || in.PatientVersion < 1 || !in.IdentityConfirmed {
			emrFailure(w, emrInvalid("Konfirmasi pasien dan tarif diperlukan."))
			return
		}
		s.mutationHTTP(w, r, p, "procedure."+id+".charge", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) {
			row, err := s.pendingProcedure(r.Context(), tx, p, id)
			if err != nil {
				return nil, err
			}
			if s.ports.MPIIdentitySnapshots == nil {
				return nil, emrInvalid("Identitas pasien belum tersedia.")
			}
			patient, err := s.ports.MPIIdentitySnapshots.SnapshotReference(r.Context(), tx, p.FacilityID, row.OriginalPatientID)
			if err != nil {
				return nil, err
			}
			if patient.Canonical.Version != in.PatientVersion || (!strings.EqualFold(in.PatientID, patient.Canonical.ID) && !strings.EqualFold(in.PatientID, patient.Original.ID)) {
				return nil, emrConflict("Identitas pasien berubah atau berbeda. Muat ulang dan cocokkan kembali.")
			}
			return s.captureOutpatientProcedure(r.Context(), tx, p, ports, row, in.TariffID, httpserver.RequestID(r.Context()))
		})
	})))
}
