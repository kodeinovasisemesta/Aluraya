package emr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	masterapi "aluraya/backend/internal/modules/master/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// F1 Visite dokter rawat inap. The clinical note is an EMR document of kind
// "visit" (SOAP). Finalizing it records one DoctorVisit with a visit code from
// the procedure catalog (codes starting with VISITE or RI-VISITE, the
// inpatient prefix the tariff master already uses) and, when one tariff
// applies, a charge from the tariff master. Without a tariff the visit is kept
// and Billing sets the tariff later. Only the responsible doctor records a
// visit (deferred decision 9); co-care doctors follow in F3.

const visitDomain = "emr.visit"
const visitCodePrefix = "VISITE / RI-VISITE"

var wib = time.FixedZone("WIB", 7*3600)

type VisitDetail struct {
	Code     string  `json:"code"`
	TariffID *string `json:"tariff_id,omitempty"`
}

type DoctorVisit struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"-"`
	EncounterID       string          `json:"encounter_id"`
	OriginalPatientID string          `json:"original_patient_id"`
	DocumentID        string          `json:"document_id"`
	Code              string          `json:"code"`
	Name              string          `json:"name"`
	OccurredAt        time.Time       `json:"occurred_at"`
	DoctorUserID      string          `json:"doctor_user_id"`
	DoctorStaffID     string          `json:"doctor_staff_id"`
	DoctorSnapshot    json.RawMessage `json:"doctor_snapshot" gorm:"type:jsonb"`
	CatalogSnapshot   json.RawMessage `json:"-" gorm:"type:jsonb"`
	CoverageSnapshot  json.RawMessage `json:"coverage_snapshot" gorm:"type:jsonb"`
	TariffID          *string         `json:"tariff_id"`
	ChargeID          *string         `json:"charge_id"`
	ChargedBy         *string         `json:"charged_by,omitempty"`
	ChargedAt         *time.Time      `json:"charged_at,omitempty"`
	Status            string          `json:"status"`
	CancelReason      string          `json:"cancel_reason,omitempty"`
	CancelledBy       *string         `json:"cancelled_by,omitempty"`
	CancelledAt       *time.Time      `json:"cancelled_at,omitempty"`
	Version           int64           `json:"version"`
	CreatedAt         time.Time       `json:"created_at"`
}

func (DoctorVisit) TableName() string { return "emr.doctor_visits" }

type visitOption struct {
	Code       string                             `json:"code"`
	Name       string                             `json:"name"`
	Tariffs    []json.RawMessage                  `json:"tariffs"`
	AutoTariff *revenueapi.ProcedureTariffPreview `json:"auto_tariff,omitempty"`
}

// visitDay is the WIB calendar day of t, the unit of the same-day warning.
func visitDay(t time.Time) string { return t.In(wib).Format("2006-01-02") }

func visitCode(code string) bool {
	upper := strings.ToUpper(code)
	return emrCode.MatchString(code) && (strings.HasPrefix(upper, "VISITE") || strings.HasPrefix(upper, "RI-VISITE"))
}

func (s *Service) visitConfigured() error {
	v := s.visits
	if v.Coverage == nil || v.Tariffs == nil || v.Preview == nil || v.Capture == nil || v.Reverse == nil {
		return emrConflict("Kontrak biaya visite belum dikonfigurasi.")
	}
	return nil
}

func visitCharge(v DoctorVisit, tariff string, coverage frontdeskapi.ProcedureCoverage) revenueapi.ProcedureCharge {
	return revenueapi.ProcedureCharge{OrderID: v.EncounterID, PatientID: v.OriginalPatientID, SourceID: v.ID, ServiceCode: v.Code, Quantity: "1",
		OccurredAt: v.OccurredAt, TariffID: tariff, ContractID: coverage.ContractID, GuarantorID: coverage.GuarantorID,
		ServiceClassID: coverage.ServiceClassID, SourceDomain: visitDomain}
}

// visitCatalog returns the active catalog procedure for a visit code.
func visitCatalog(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time) (string, json.RawMessage, error) {
	if !visitCode(code) {
		return "", nil, emrInvalid("Kode visite harus kode tindakan berawalan VISITE atau RI-VISITE.")
	}
	raw, e := masterapi.LookupClinicalReference(ctx, tx, facility, "procedure", code, at)
	if e != nil {
		return "", nil, emrConflict("Kode visite tidak ada di katalog tindakan aktif.")
	}
	var entry struct{ Code, Name string }
	if json.Unmarshal(raw, &entry) != nil || !strings.EqualFold(entry.Code, code) || strings.TrimSpace(entry.Name) == "" {
		return "", nil, emrConflict("Katalog visite tidak dapat dibaca.")
	}
	return entry.Name, raw, nil
}

// visitTariffs lists the tariffs for code under the coverage, with a preview
// when exactly one applies. A missing tariff is not an error: the visit stays
// recorded and Billing sets the tariff later.
func (s *Service) visitTariffs(ctx context.Context, tx *gorm.DB, facility string, v DoctorVisit, coverage frontdeskapi.ProcedureCoverage) ([]json.RawMessage, *revenueapi.ProcedureTariffPreview) {
	if !coverage.Priced() {
		return []json.RawMessage{}, nil
	}
	items, e := s.visits.Tariffs(ctx, tx, facility, v.Code, v.OccurredAt, coverage.ContractID, coverage.ServiceClassID)
	if e != nil || items == nil {
		return []json.RawMessage{}, nil
	}
	if len(items) != 1 {
		return items, nil
	}
	var candidate struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(items[0], &candidate) != nil || !emrUUID.MatchString(candidate.ID) {
		return items, nil
	}
	preview, e := s.visits.Preview(ctx, tx, facility, visitCharge(v, candidate.ID, coverage))
	if e != nil {
		return items, nil
	}
	return items, preview
}

func tariffListed(items []json.RawMessage, id string) bool {
	for _, raw := range items {
		var t struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &t) == nil && strings.EqualFold(t.ID, id) {
			return true
		}
	}
	return false
}

// chargeVisit captures the charge for v with tariff and stores the reference.
func (s *Service) chargeVisit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v *DoctorVisit, coverage frontdeskapi.ProcedureCoverage, tariff, request string) error {
	charge, e := s.visits.Capture(ctx, tx, p.FacilityID, visitCharge(*v, tariff, coverage), p.ID, request)
	if e != nil {
		return procedurePricingError(e)
	}
	now := s.now()
	v.TariffID, v.ChargeID, v.ChargedBy, v.ChargedAt = &tariff, &charge.ChargeID, &p.ID, &now
	return nil
}

// recordVisit runs inside the finalize transaction of a visit document.
func (s *Service) recordVisit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, doc Document, bound ClinicalContext, request string) (DoctorVisit, error) {
	var v DoctorVisit
	if e := s.visitConfigured(); e != nil {
		return v, e
	}
	if bound.Encounter.EncounterKind != "inpatient" {
		return v, emrInvalid("Visite hanya untuk pasien rawat inap.")
	}
	detail := doc.Content.Visit
	if detail == nil {
		return v, emrInvalid("Pilih kode visite sebelum finalisasi.")
	}
	name, catalog, e := visitCatalog(ctx, tx, p.FacilityID, detail.Code, doc.OccurredAt)
	if e != nil {
		return v, e
	}
	coverage, e := s.visits.Coverage(ctx, tx, p.FacilityID, doc.EncounterID, doc.OccurredAt)
	if e != nil {
		return v, e
	}
	coverageRaw, _ := json.Marshal(coverage)
	staff := bound.StaffID
	if staff == "" {
		staff = bound.Encounter.DoctorStaffID
	}
	doctor := bound.Doctor
	if len(doctor) == 0 || doctor[0] != '{' {
		doctor = json.RawMessage(`{}`)
	}
	v = DoctorVisit{ID: emrID(), FacilityID: p.FacilityID, EncounterID: doc.EncounterID, OriginalPatientID: doc.OriginalPatientID, DocumentID: doc.ID,
		Code: strings.ToUpper(detail.Code), Name: name, OccurredAt: doc.OccurredAt, DoctorUserID: p.ID, DoctorStaffID: staff,
		DoctorSnapshot: doctor, CatalogSnapshot: catalog, CoverageSnapshot: coverageRaw, Status: "recorded", Version: 1, CreatedAt: s.now()}
	items, preview := s.visitTariffs(ctx, tx, p.FacilityID, v, coverage)
	tariff := ""
	switch {
	case detail.TariffID != nil && *detail.TariffID != "":
		if !tariffListed(items, *detail.TariffID) {
			return v, emrConflict("Tarif visite yang dipilih tidak berlaku untuk penjamin dan kelas pasien.")
		}
		tariff = strings.ToLower(*detail.TariffID)
	case preview != nil:
		tariff = preview.TariffID
	case len(items) > 1:
		return v, emrInvalid("Ada beberapa tarif visite yang berlaku; pilih salah satu.")
	}
	if e = tx.Create(&v).Error; e != nil {
		return v, e
	}
	if tariff != "" {
		if e = s.chargeVisit(ctx, tx, p, &v, coverage, tariff, request); e != nil {
			return v, e
		}
		v.Version = 2
		if e = tx.Save(&v).Error; e != nil {
			return v, e
		}
	}
	return v, s.event(ctx, tx, p, "emr.visit.recorded", "emr_visit", v.ID, request)
}

func (s *Service) registerVisits(mux *http.ServeMux, access identityapi.Access) {
	mux.Handle("GET /api/v1/emr/encounters/{id}/visit-options", access.Require("emr.read")(http.HandlerFunc(s.visitOptionsHTTP)))
	mux.Handle("GET /api/v1/emr/encounters/{id}/visits", access.Require("emr.read")(http.HandlerFunc(s.visitsHTTP)))
	mux.Handle("POST /api/v1/emr/visits/{id}/cancel", access.Require("emr.write")(http.HandlerFunc(s.cancelVisitHTTP)))
	mux.Handle("POST /api/v1/emr/visits/{id}/charge", access.Require("billing.procedure.charge")(http.HandlerFunc(s.chargeVisitHTTP)))
	mux.Handle("GET /api/v1/emr/visits/pending", access.Require("billing.procedure.charge")(http.HandlerFunc(s.pendingVisitsHTTP)))
}

type visitCodeEntry struct{ Code, Name string }

// visitCodes reads the whole procedure catalog, one master page (at most 100
// entries) at a time, and keeps the visit codes.
func visitCodes(ctx context.Context, tx *gorm.DB, facility string, at time.Time) ([]visitCodeEntry, error) {
	const page = 100
	codes := []visitCodeEntry{}
	for offset := 0; ; offset += page {
		entries, e := masterapi.ListClinicalReferences(ctx, tx, facility, "procedure", at, page, offset)
		if e != nil {
			return nil, e
		}
		for _, raw := range entries {
			var entry visitCodeEntry
			if json.Unmarshal(raw, &entry) == nil && visitCode(entry.Code) {
				codes = append(codes, entry)
			}
		}
		if len(entries) < page {
			return codes, nil
		}
	}
}

// visitOptionsHTTP lists the visit codes with their tariffs for the patient's
// payer and class now, and how many visits this doctor already recorded today.
func (s *Service) visitOptionsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	options := []visitOption{}
	today := 0
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		bound, e := s.authorize(teamRead(r.Context()), tx, p, strings.ToLower(r.PathValue("id")), nil, "")
		if e != nil {
			return e
		}
		if bound.Encounter.EncounterKind != "inpatient" {
			return emrInvalid("Visite hanya untuk pasien rawat inap.")
		}
		if e = s.visitConfigured(); e != nil {
			return e
		}
		now := s.now()
		coverage, e := s.visits.Coverage(r.Context(), tx, p.FacilityID, bound.Encounter.ID, now)
		if e != nil {
			return e
		}
		entries, e := visitCodes(r.Context(), tx, p.FacilityID, now)
		if e != nil {
			return e
		}
		for _, entry := range entries {
			probe := DoctorVisit{EncounterID: bound.Encounter.ID, OriginalPatientID: bound.Encounter.OriginalPatientID, Code: entry.Code, OccurredAt: now}
			items, preview := s.visitTariffs(r.Context(), tx, p.FacilityID, probe, coverage)
			options = append(options, visitOption{Code: entry.Code, Name: entry.Name, Tariffs: items, AutoTariff: preview})
		}
		var rows []DoctorVisit
		if e = tx.Where("facility_id=? AND encounter_id=? AND doctor_user_id=? AND status='recorded' AND occurred_at>=?", p.FacilityID, bound.Encounter.ID, p.ID, now.Add(-48*time.Hour)).Find(&rows).Error; e != nil {
			return e
		}
		for _, row := range rows {
			if visitDay(row.OccurredAt) == visitDay(now) {
				today++
			}
		}
		return nil
	})
	if err != nil {
		emrFailure(w, err)
		return
	}
	emrRespond(w, 200, map[string]any{"items": options, "today_count": today, "code_prefix": visitCodePrefix})
}

func (s *Service) visitsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var rows []DoctorVisit
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		bound, e := s.authorize(teamRead(r.Context()), tx, p, strings.ToLower(r.PathValue("id")), nil, "")
		if e != nil {
			return e
		}
		return tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, bound.Encounter.ID).Order("occurred_at DESC, id").Limit(200).Find(&rows).Error
	})
	if err != nil {
		emrFailure(w, err)
		return
	}
	if rows == nil {
		rows = []DoctorVisit{}
	}
	emrRespond(w, 200, map[string]any{"items": rows})
}

func (s *Service) lockVisit(ctx context.Context, tx *gorm.DB, facility, id string) (DoctorVisit, error) {
	var v DoctorVisit
	if !emrUUID.MatchString(id) {
		return v, emrInvalid("ID visite tidak sah.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, strings.ToLower(id)).Take(&v).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return v, &problem{404, "EMR_NOT_FOUND", "Visite tidak ditemukan."}
	}
	return v, e
}

type visitAction struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
	TariffID       string `json:"tariff_id"`
}

// cancelVisitHTTP: the doctor who recorded the visit cancels it with a reason;
// its charge, if any, is reversed. The clinical document stays as written.
func (s *Service) cancelVisitHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in visitAction
	if !emrDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.mutationHTTP(w, r, p, "visit."+id+".cancel", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		v, e := s.lockVisit(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if e = emrVersion(v.Version, in.Version); e != nil {
			return nil, e
		}
		if v.DoctorUserID != p.ID && p.Role != "admin" {
			return nil, emrForbidden("Hanya dokter yang mencatat visite dapat membatalkannya.")
		}
		if v.Status != "recorded" {
			return nil, emrConflict("Visite sudah dibatalkan.")
		}
		reason := strings.TrimSpace(in.Reason)
		if !emrText(reason, 10, 1000) {
			return nil, emrInvalid("Alasan pembatalan 10–1000 karakter.")
		}
		if e = s.visitConfigured(); e != nil {
			return nil, e
		}
		request := httpserver.RequestID(r.Context())
		if v.ChargeID != nil {
			if e = s.visits.Reverse(r.Context(), tx, p.FacilityID, *v.ChargeID, "visit-cancel:"+v.ID, reason, p.ID, request); e != nil {
				var bound interface{ HTTPStatus() int }
				if errors.As(e, &bound) && bound.HTTPStatus() == 409 {
					return nil, emrConflict("Biaya visite sudah masuk invoice atau paket; minta koreksi melalui kasir.")
				}
				return nil, procedurePricingError(e)
			}
		}
		now := s.now()
		v.Status, v.CancelReason, v.CancelledBy, v.CancelledAt, v.Version = "cancelled", reason, &p.ID, &now, v.Version+1
		if e = tx.Save(&v).Error; e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, "emr.visit.cancelled", "emr_visit", v.ID, request); e != nil {
			return nil, e
		}
		return v, nil
	})
}

// chargeVisitHTTP: Billing sets the tariff of a visit that had none when it
// was recorded. The visit's frozen class and payer are kept.
func (s *Service) chargeVisitHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in visitAction
	if !emrDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.mutationHTTP(w, r, p, "visit."+id+".charge", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		return s.chargePendingVisit(r.Context(), tx, p, id, in, httpserver.RequestID(r.Context()))
	})
}

// chargePendingVisit sets the tariff of a visit recorded without one, once.
func (s *Service) chargePendingVisit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in visitAction, request string) (DoctorVisit, error) {
	v, e := s.lockVisit(ctx, tx, p.FacilityID, id)
	if e != nil {
		return v, e
	}
	if e = emrVersion(v.Version, in.Version); e != nil {
		return v, e
	}
	if v.Status != "recorded" || v.ChargeID != nil {
		return v, emrConflict("Visite sudah bertarif atau dibatalkan.")
	}
	if !emrUUID.MatchString(in.TariffID) {
		return v, emrInvalid("Pilih tarif visite.")
	}
	if e = s.visitConfigured(); e != nil {
		return v, e
	}
	var coverage frontdeskapi.ProcedureCoverage
	if e = json.Unmarshal(v.CoverageSnapshot, &coverage); e != nil {
		return v, e
	}
	if !coverage.Priced() {
		current, e := s.visits.Coverage(ctx, tx, p.FacilityID, v.EncounterID, v.OccurredAt)
		if e != nil {
			return v, e
		}
		if coverage.ServiceClassID != nil {
			current.ServiceClassID, current.ServiceClassName = coverage.ServiceClassID, coverage.ServiceClassName
		}
		coverage = current
	}
	if !coverage.Priced() {
		return v, emrConflict("Lengkapi penjamin dan kontrak sebelum menetapkan biaya visite.")
	}
	items, _ := s.visitTariffs(ctx, tx, p.FacilityID, v, coverage)
	if !tariffListed(items, in.TariffID) {
		return v, emrConflict("Tarif tidak berlaku untuk visite, penjamin dan kelas ini.")
	}
	if e = s.chargeVisit(ctx, tx, p, &v, coverage, strings.ToLower(in.TariffID), request); e != nil {
		return v, e
	}
	v.Version++
	if e = tx.Save(&v).Error; e != nil {
		return v, e
	}
	if e = s.event(ctx, tx, p, "emr.visit.charged", "emr_visit", v.ID, request); e != nil {
		return v, e
	}
	return v, nil
}

// LookupVisitBillingSource is the owner proof Billing checks before an invoice.
func (s *Service) LookupVisitBillingSource(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if !emrTx(tx) || !emrUUID.MatchString(facility) || !emrUUID.MatchString(id) {
		return nil, emrInvalid("Referensi visite tidak sah.")
	}
	var v DoctorVisit
	if e := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, id).Take(&v).Error; e != nil {
		return nil, e
	}
	status := "performed"
	if v.Status != "recorded" {
		status = "cancelled"
	}
	return json.Marshal(map[string]any{"id": v.ID, "encounter_id": v.EncounterID, "original_patient_id": v.OriginalPatientID, "status": status,
		"version": v.Version, "charge_id": v.ChargeID, "code": v.Code, "quantity": "1.0000", "occurred_at": v.OccurredAt})
}

// pendingVisitsHTTP lists the visits of an encounter that still have no
// tariff, with the tariffs valid for the patient's payer and class (F5). It
// shows billing data only: code, doctor name, time and prices.
func (s *Service) pendingVisitsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	encounter := strings.ToLower(r.URL.Query().Get("encounter_id"))
	if !emrUUID.MatchString(encounter) {
		emrFailure(w, emrInvalid("Kunjungan wajib UUID."))
		return
	}
	var items []pendingVisit
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) (e error) {
		items, e = s.pendingVisits(r.Context(), tx, p.FacilityID, encounter)
		return e
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, http.StatusOK, map[string]any{"items": items})
}

type pendingVisit struct {
	ID         string            `json:"id"`
	Code       string            `json:"code"`
	Name       string            `json:"name"`
	OccurredAt time.Time         `json:"occurred_at"`
	Doctor     json.RawMessage   `json:"doctor"`
	Version    int64             `json:"version"`
	Tariffs    []json.RawMessage `json:"tariffs"`
	Problem    string            `json:"problem,omitempty"`
}

// pendingVisits lists recorded visits without a charge and the tariffs that
// apply to them now, or why none does.
func (s *Service) pendingVisits(ctx context.Context, tx *gorm.DB, facility, encounter string) ([]pendingVisit, error) {
	items := []pendingVisit{}
	if e := s.visitConfigured(); e != nil {
		return nil, e
	}
	var rows []DoctorVisit
	if e := tx.Where("facility_id=? AND encounter_id=? AND status='recorded' AND charge_id IS NULL", facility, encounter).Order("occurred_at").Limit(100).Find(&rows).Error; e != nil {
		return nil, e
	}
	for _, v := range rows {
		item := pendingVisit{ID: v.ID, Code: v.Code, Name: v.Name, OccurredAt: v.OccurredAt, Doctor: v.DoctorSnapshot, Version: v.Version, Tariffs: []json.RawMessage{}}
		var coverage frontdeskapi.ProcedureCoverage
		if json.Unmarshal(v.CoverageSnapshot, &coverage) == nil && !coverage.Priced() {
			if current, e := s.visits.Coverage(ctx, tx, facility, v.EncounterID, v.OccurredAt); e == nil {
				if coverage.ServiceClassID != nil {
					current.ServiceClassID, current.ServiceClassName = coverage.ServiceClassID, coverage.ServiceClassName
				}
				coverage = current
			}
		}
		if coverage.Priced() {
			item.Tariffs, _ = s.visitTariffs(ctx, tx, facility, v, coverage)
		}
		if !coverage.Priced() {
			item.Problem = "Penjamin atau kontrak pasien belum lengkap."
		} else if len(item.Tariffs) == 0 {
			item.Problem = "Belum ada tarif untuk kode visite ini pada penjamin dan kelas pasien."
		}
		items = append(items, item)
	}
	return items, nil
}
