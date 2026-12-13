package emr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	emrapi "aluraya/backend/internal/modules/emr/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ProcedurePorts struct {
	Coverage func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	Tariffs  func(context.Context, *gorm.DB, string, string, time.Time, *string, *string) ([]json.RawMessage, error)
	Capture  func(context.Context, *gorm.DB, string, revenueapi.ProcedureCharge, string, string) (revenueapi.ChargeResult, error)
}
type OutpatientProcedure struct {
	ID                   string          `json:"id"`
	FacilityID           string          `json:"-"`
	EncounterID          string          `json:"encounter_id"`
	OrderID              string          `json:"order_id"`
	TaskID               string          `json:"task_id"`
	OriginalPatientID    string          `json:"original_patient_id"`
	Code                 string          `json:"code"`
	Quantity             string          `json:"quantity" gorm:"type:numeric(20,4)"`
	OccurredAt           time.Time       `json:"occurred_at"`
	Evidence             string          `json:"evidence"`
	PractitionerID       string          `json:"practitioner_id"`
	PractitionerSnapshot json.RawMessage `json:"practitioner_snapshot" gorm:"type:jsonb"`
	CreatedAt            time.Time       `json:"created_at"`
}

func (OutpatientProcedure) TableName() string { return "emr.outpatient_procedures" }

type procedureCharge struct {
	ProcedureID string    `json:"procedure_id"`
	FacilityID  string    `json:"-"`
	TariffID    string    `json:"tariff_id"`
	ChargeID    string    `json:"charge_id"`
	CreatedAt   time.Time `json:"created_at"`
}

func (procedureCharge) TableName() string { return "emr.outpatient_procedure_charges" }

type procedureInput struct {
	ContextInput
	IdempotencyKey string    `json:"idempotency_key"`
	OrderVersion   int64     `json:"order_version"`
	TaskVersion    int64     `json:"task_version"`
	TariffID       *string   `json:"tariff_id"`
	OccurredAt     time.Time `json:"occurred_at"`
	Evidence       string    `json:"evidence"`
}
type procedureChargeInput struct {
	IdempotencyKey    string `json:"idempotency_key"`
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
	TariffID          string `json:"tariff_id"`
}
type visitCoverage struct {
	GuarantorID    *string `json:"guarantor_id"`
	ContractID     *string `json:"contract_id"`
	ServiceClassID *string `json:"service_class_id"`
	PricingStatus  string  `json:"pricing_status"`
}

func procedurePricingError(err error) error {
	var boundary interface{ HTTPStatus() int }
	if errors.As(err, &boundary) {
		switch boundary.HTTPStatus() {
		case 403:
			return emrForbidden("Akses tarif atau sumber biaya tidak tersedia.")
		case 409:
			return emrConflict("Tarif atau penjamin tidak sesuai keadaan terbaru.")
		case 422:
			return emrInvalid("Tarif, kelas atau penjamin tidak sesuai tindakan dan waktu pelaksanaan.")
		}
	}
	return err
}
func (s *Service) authorizePerformedProcedure(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in *ContextInput) (Order, ClinicalContext, json.RawMessage, error) {
	var order Order
	var bound ClinicalContext
	if !emrUUID.MatchString(id) {
		return order, bound, nil, emrInvalid("ID order tidak sah.")
	}
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&order).Error; err != nil {
		return order, bound, nil, err
	}
	bound, err := s.authorize(ctx, tx, p, order.EncounterID, in, "")
	if err != nil {
		return order, bound, nil, err
	}
	// Procedures are billable on outpatient visits and on IGD/inpatient episodes.
	if k := bound.Encounter.EncounterKind; (k != "outpatient" && k != "emergency" && k != "inpatient") || order.Kind != "procedure" {
		return order, bound, nil, emrInvalid("Sumber harus order tindakan pada kunjungan rawat jalan, IGD atau rawat inap.")
	}
	if order.Status != "submitted" {
		return order, bound, nil, emrConflict("Tindakan harus berasal dari order yang sudah dikirim.")
	}
	credential, err := s.ports.AuthorizeDoctor(ctx, tx, p.FacilityID, p.ID, bound.Encounter.DoctorStaffID, bound.Encounter.UnitID, order.Code, s.now())
	if err != nil {
		return order, bound, nil, emrForbidden("Kewenangan pelaksana tindakan tidak lagi berlaku.")
	}
	consent := ""
	if order.ConsentID != nil {
		consent = *order.ConsentID
	}
	if err = s.requireOrderConsent(ctx, tx, p.FacilityID, order.EncounterID, order.Code, consent); err != nil {
		return order, bound, nil, err
	}
	return order, bound, credential, nil
}
func procedureCoverage(ctx context.Context, tx *gorm.DB, p identityapi.Principal, ports ProcedurePorts, encounter string) (visitCoverage, error) {
	var v visitCoverage
	if ports.Coverage == nil {
		return v, emrInvalid("Referensi penjamin belum tersedia.")
	}
	raw, err := ports.Coverage(ctx, tx, p.FacilityID, encounter)
	if err != nil {
		return v, err
	}
	if err = json.Unmarshal(raw, &v); err != nil {
		return v, err
	}
	if v.PricingStatus == "pending_contract" {
		return v, emrConflict("Kontrak penjamin belum tersedia untuk penetapan tarif.")
	}
	return v, nil
}
func (s *Service) captureOutpatientProcedure(ctx context.Context, tx *gorm.DB, p identityapi.Principal, ports ProcedurePorts, v OutpatientProcedure, tariff, request string) (procedureCharge, error) {
	var receipt procedureCharge
	if ports.Capture == nil {
		return receipt, emrInvalid("Kontrak tarif tindakan belum tersedia.")
	}
	err := tx.Where("facility_id=? AND procedure_id=?", p.FacilityID, v.ID).Take(&receipt).Error
	if err == nil {
		return receipt, emrConflict("Biaya untuk tindakan ini sudah tercatat.")
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return receipt, err
	}
	coverage, err := procedureCoverage(ctx, tx, p, ports, v.EncounterID)
	if err != nil {
		return receipt, err
	}
	charge, err := ports.Capture(ctx, tx, p.FacilityID, revenueapi.ProcedureCharge{PatientID: v.OriginalPatientID, SourceID: v.ID, ServiceCode: v.Code, Quantity: v.Quantity, TariffID: tariff, GuarantorID: coverage.GuarantorID, ContractID: coverage.ContractID, ServiceClassID: coverage.ServiceClassID, OccurredAt: v.OccurredAt}, p.ID, request)
	if err != nil {
		return receipt, procedurePricingError(err)
	}
	receipt = procedureCharge{ProcedureID: v.ID, FacilityID: p.FacilityID, TariffID: tariff, ChargeID: charge.ChargeID, CreatedAt: s.now()}
	if err = tx.Create(&receipt).Error; err != nil {
		return receipt, err
	}
	if err = s.event(ctx, tx, p, "emr.outpatient_procedure.charged", "emr_procedure", v.ID, request); err != nil {
		return receipt, err
	}
	return receipt, nil
}
func (s *Service) RegisterPerformedProcedures(mux *http.ServeMux, access identityapi.Access, ports ProcedurePorts) {
	mux.Handle("GET /api/v1/emr/orders/{id}/procedure-tariffs", access.Require("emr.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var items []json.RawMessage
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			o, _, _, err := s.authorizePerformedProcedure(r.Context(), tx, p, r.PathValue("id"), nil)
			if err != nil {
				return err
			}
			at, err := time.Parse(time.RFC3339Nano, r.URL.Query().Get("occurred_at"))
			if err != nil || at.After(s.now()) || o.SubmittedAt == nil || at.Before(*o.SubmittedAt) {
				return emrInvalid("Waktu tarif harus berada sesudah order dan tidak di masa depan.")
			}
			coverage, err := procedureCoverage(r.Context(), tx, p, ports, o.EncounterID)
			if err != nil {
				return err
			}
			if ports.Tariffs == nil {
				return emrInvalid("Referensi tarif belum tersedia.")
			}
			items, err = ports.Tariffs(r.Context(), tx, p.FacilityID, o.Code, at, coverage.ContractID, coverage.ServiceClassID)
			if err != nil {
				return procedurePricingError(err)
			}
			return s.event(r.Context(), tx, p, "emr.procedure.tariffs_read", "emr_order", o.ID, httpserver.RequestID(r.Context()))
		})
		if err != nil {
			emrFailure(w, err)
			return
		}
		emrRespond(w, 200, map[string]any{"items": items})
	})))
	mux.Handle("POST /api/v1/emr/orders/{id}/performed", access.Require("emr.order")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var in procedureInput
		if !emrDecode(w, r, &in) {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		if (in.TariffID != nil && !emrUUID.MatchString(*in.TariffID)) || !emrText(in.Evidence, 10, 2000) || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now().Add(time.Second)) {
			emrFailure(w, emrInvalid("Waktu dan bukti pelaksanaan wajib sah."))
			return
		}
		var encounter string
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			o, _, _, e := s.authorizePerformedProcedure(r.Context(), tx, p, id, nil)
			encounter = o.EncounterID
			return e
		})
		if err != nil {
			emrFailure(w, err)
			return
		}
		if !strings.EqualFold(encounter, in.EncounterID) {
			emrFailure(w, emrConflict("Order dan kunjungan berbeda."))
			return
		}
		s.mutationHTTP(w, r, p, "procedure."+id+".performed", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) {
			ctx := r.Context()
			req := httpserver.RequestID(ctx)
			o, bound, credential, e := s.authorizePerformedProcedure(ctx, tx, p, id, &in.ContextInput)
			if e != nil {
				return nil, e
			}
			if e = emrVersion(o.Version, in.OrderVersion); e != nil {
				return nil, e
			}
			if bound.Encounter.AdministrativeStatus == "cancelled" || o.SubmittedAt == nil || in.OccurredAt.Before(*o.SubmittedAt) {
				return nil, emrConflict("Waktu pelaksanaan harus setelah pengiriman order yang aktif.")
			}
			var task Task
			if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND order_id=? AND encounter_id=?", p.FacilityID, o.ID, o.EncounterID).Take(&task).Error; e != nil {
				return nil, e
			}
			if e = emrVersion(task.Version, in.TaskVersion); e != nil {
				return nil, e
			}
			if task.Status != "pending" {
				return nil, emrConflict("Tugas tindakan telah diterima atau diselesaikan.")
			}
			if !json.Valid(credential) {
				return nil, emrInvalid("Bukti kewenangan pelaksana tidak valid.")
			}
			v := OutpatientProcedure{ID: emrID(), FacilityID: p.FacilityID, EncounterID: o.EncounterID, OrderID: o.ID, TaskID: task.ID, OriginalPatientID: o.OriginalPatientID, Code: o.Code, Quantity: o.Quantity, OccurredAt: in.OccurredAt.UTC(), Evidence: strings.TrimSpace(in.Evidence), PractitionerID: p.ID, PractitionerSnapshot: credential, CreatedAt: s.now()}
			if e = tx.Create(&v).Error; e != nil {
				return nil, e
			}
			var chargeID *string
			if in.TariffID != nil {
				receipt, err := s.captureOutpatientProcedure(ctx, tx, p, ports, v, *in.TariffID, req)
				if err != nil {
					return nil, err
				}
				chargeID = &receipt.ChargeID
			}
			for i, status := range []string{"accepted", "started", "completed"} {
				result, err := s.RecordTaskTransition(ctx, tx, p.FacilityID, emrapi.TaskTransition{TaskID: task.ID, ExpectedVersion: task.Version + int64(i), Status: status, SourceDomain: "care.procedure", SourceKey: v.ID, SourceRevision: int64(i + 1)}, p.ID, req)
				if err != nil {
					return nil, err
				}
				if result.TaskID != task.ID {
					return nil, emrConflict("Tugas tindakan berbeda dari sumber.")
				}
			}
			if e = s.event(ctx, tx, p, "emr.outpatient_procedure.performed", "emr_order", o.ID, req); e != nil {
				return nil, e
			}
			return struct {
				OutpatientProcedure
				ChargeID *string `json:"charge_id"`
			}{v, chargeID}, nil
		})
	})))
	s.registerPendingProcedureBilling(mux, access, ports)
}

// LookupProcedureBillingSource returns only evidence needed to validate an invoice.
func (s *Service) LookupProcedureBillingSource(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if !emrTx(tx) || !emrUUID.MatchString(facility) || !emrUUID.MatchString(id) {
		return nil, emrInvalid("Referensi pelaksanaan tidak sah.")
	}
	var row OutpatientProcedure
	if err := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, id).Take(&row).Error; err != nil {
		return nil, err
	}
	var receipt procedureCharge
	if err := tx.Where("facility_id=? AND procedure_id=?", facility, id).Take(&receipt).Error; err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"id": row.ID, "encounter_id": row.EncounterID, "original_patient_id": row.OriginalPatientID, "status": "performed", "version": 1, "charge_id": receipt.ChargeID, "code": row.Code, "quantity": row.Quantity, "occurred_at": row.OccurredAt})
}
