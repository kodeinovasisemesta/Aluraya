package care

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	careapi "aluraya/backend/internal/modules/care/api"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const nursingProcedureDomain = "care.nursing_procedure"

// NursingProcedurePorts connect nurse-recorded procedures to People privileges,
// the procedure catalog, the episode payer and Revenue. All are owner contracts.
type NursingProcedurePorts struct {
	// ValidateEncounter refuses closed, waiting or exited episodes.
	ValidateEncounter func(context.Context, *gorm.DB, string, string) error
	// Authorities lists the procedure codes the nurse holds on the unit now.
	Authorities func(ctx context.Context, tx *gorm.DB, facility, staffID, unitID string, at time.Time) ([]string, error)
	Catalog     func(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time) (json.RawMessage, error)
	Coverage    func(context.Context, *gorm.DB, string, string, time.Time) (frontdeskapi.ProcedureCoverage, error)
	Tariffs     func(context.Context, *gorm.DB, string, string, time.Time, *string, *string) ([]json.RawMessage, error)
	Preview     func(context.Context, *gorm.DB, string, revenueapi.ProcedureCharge) (*revenueapi.ProcedureTariffPreview, error)
	Capture     func(context.Context, *gorm.DB, string, revenueapi.ProcedureCharge, string, string) (revenueapi.ChargeResult, error)
	Reverse     func(ctx context.Context, tx *gorm.DB, facility, chargeID, key, reason, actor, request string) error
	// BHP/alkes from the unit's own stock (G6b). Supply keeps the stock ledger.
	UnitStock         func(ctx context.Context, tx *gorm.DB, facility, unitID string) ([]supplyapi.DispensingStock, error)
	LookupStock       func(ctx context.Context, tx *gorm.DB, facility, batchID, locationID string) (supplyapi.DispensingStock, error)
	Inventory         supplyapi.Recorder
	ConsumableTariffs func(context.Context, *gorm.DB, string, string, time.Time, *string, *string) ([]json.RawMessage, error)
}

type NursingProcedure struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"-"`
	EncounterID       string          `json:"encounter_id"`
	OriginalPatientID string          `json:"original_patient_id"`
	Code              string          `json:"code"`
	Name              string          `json:"name"`
	Quantity          string          `json:"quantity"`
	OccurredAt        time.Time       `json:"occurred_at"`
	LateReason        string          `json:"late_reason,omitempty"`
	Note              string          `json:"note,omitempty"`
	StaffID           string          `json:"staff_id"`
	AssignmentID      *string         `json:"assignment_id,omitempty"`
	Qualification     json.RawMessage `json:"-" gorm:"type:jsonb"`
	CatalogSnapshot   json.RawMessage `json:"catalog_snapshot" gorm:"type:jsonb"`
	CoverageSnapshot  json.RawMessage `json:"coverage_snapshot" gorm:"type:jsonb"`
	TariffID          *string         `json:"tariff_id"`
	ChargeID          *string         `json:"charge_id"`
	Status            string          `json:"status"`
	CancelReason      string          `json:"cancel_reason,omitempty"`
	CancelEvidence    string          `json:"cancel_evidence,omitempty"`
	CancelledBy       *string         `json:"cancelled_by,omitempty"`
	CancelledAt       *time.Time      `json:"cancelled_at,omitempty"`
	Version           int64           `json:"version"`
	CreatedBy         string          `json:"created_by"`
	CreatedAt         time.Time       `json:"created_at"`
}

func (NursingProcedure) TableName() string { return "care.nursing_procedures" }

type NursingProcedureInput struct {
	Action
	Code       string    `json:"code"`
	Quantity   string    `json:"quantity"`
	OccurredAt time.Time `json:"occurred_at"`
	LateReason string    `json:"late_reason"`
	Note       string    `json:"note"`
	// Needed only when several tariffs apply; a single applicable tariff is
	// chosen by the server at save time, never the first or cheapest of many.
	TariffID *string `json:"tariff_id"`
}

type nursingOption struct {
	Code       string                             `json:"code"`
	Name       string                             `json:"name"`
	Tariffs    []json.RawMessage                  `json:"tariffs"`
	AutoTariff *revenueapi.ProcedureTariffPreview `json:"auto_tariff,omitempty"`
}

type catalogEntry struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	ConsentRequired bool   `json:"consent_required"`
}

var (
	nursingQuantity = regexp.MustCompile(`^\d{1,3}(?:\.\d{1,4})?$`)
	nursingCode     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)
)

// Quantity is a decimal above zero and at most 100, with up to four decimals.
func validNursingQuantity(v string) bool {
	if !nursingQuantity.MatchString(v) {
		return false
	}
	n, e := strconv.ParseFloat(v, 64)
	return e == nil && n > 0 && n <= 100
}

func acuteKind(kind string) bool { return kind == "emergency" || kind == "inpatient" }

func (s *Service) nursingConfigured() error {
	n := s.procedures
	if n.ValidateEncounter == nil || n.Authorities == nil || n.Catalog == nil || n.Coverage == nil || n.Tariffs == nil || n.Preview == nil || n.Capture == nil || n.Reverse == nil {
		return conflict("Kontrak tindakan perawat belum dikonfigurasi.")
	}
	return nil
}

// A nurse on shift records only the procedures People lists for the unit. The
// catalog entry must be active and must not need a signed consent; those stay
// with the doctor's order.
func (s *Service) nursingCatalog(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time) (catalogEntry, json.RawMessage, error) {
	var entry catalogEntry
	raw, e := s.procedures.Catalog(ctx, tx, facility, code, at)
	if e != nil {
		return entry, nil, conflict("Tindakan tidak ada di katalog aktif RS pada waktu pelaksanaan.")
	}
	if json.Unmarshal(raw, &entry) != nil || !strings.EqualFold(entry.Code, code) || entry.Name == "" {
		return entry, nil, conflict("Katalog tindakan tidak dapat dibaca.")
	}
	if entry.ConsentRequired {
		return entry, nil, conflict("Tindakan ini memerlukan persetujuan khusus dan order dokter.")
	}
	return entry, raw, nil
}

func (s *Service) nursingTariffs(ctx context.Context, tx *gorm.DB, facility, encounter, code string, at time.Time) (frontdeskapi.ProcedureCoverage, []json.RawMessage, *revenueapi.ProcedureTariffPreview, error) {
	coverage, e := s.procedures.Coverage(ctx, tx, facility, encounter, at)
	if e != nil {
		return coverage, nil, nil, e
	}
	if !coverage.Priced() {
		return coverage, []json.RawMessage{}, nil, nil
	}
	items, e := s.procedures.Tariffs(ctx, tx, facility, code, at, coverage.ContractID, coverage.ServiceClassID)
	if e != nil {
		return coverage, []json.RawMessage{}, nil, nil
	}
	if len(items) != 1 {
		return coverage, items, nil, nil
	}
	var candidate struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(items[0], &candidate) != nil || !validID(candidate.ID) {
		return coverage, items, nil, nil
	}
	preview, e := s.procedures.Preview(ctx, tx, facility, nursingCharge(encounter, "", code, "1", at, candidate.ID, coverage))
	if e != nil {
		return coverage, items, nil, nil
	}
	return coverage, items, preview, nil
}

// The encounter takes the place of the doctor's order in the price token, so
// the token confirms the price for this episode only.
func nursingCharge(encounter, source, code, quantity string, at time.Time, tariff string, coverage frontdeskapi.ProcedureCoverage) revenueapi.ProcedureCharge {
	return revenueapi.ProcedureCharge{OrderID: encounter, SourceID: source, ServiceCode: code, Quantity: quantity, OccurredAt: at,
		TariffID: tariff, ContractID: coverage.ContractID, GuarantorID: coverage.GuarantorID, ServiceClassID: coverage.ServiceClassID, SourceDomain: nursingProcedureDomain}
}

func (s *Service) RegisterNursingProcedures(mux *http.ServeMux, auth identityapi.Access, ports NursingProcedurePorts) {
	s.procedures = ports
	mux.Handle("GET /api/v1/care/encounters/{id}/nursing-procedures", auth.Require("care.read")(http.HandlerFunc(s.nursingProceduresHTTP)))
	mux.Handle("POST /api/v1/care/encounters/{id}/nursing-procedures", auth.Require("care.write")(mutation(s, s.RecordNursingProcedure)))
	mux.Handle("POST /api/v1/care/nursing-procedures/{id}/cancel", auth.Require("care.write")(mutation(s, s.CancelNursingProcedure)))
	mux.Handle("GET /api/v1/care/encounters/{id}/consumables", auth.Require("care.read")(http.HandlerFunc(s.consumablesHTTP)))
	mux.Handle("POST /api/v1/care/encounters/{id}/consumables", auth.Require("care.write")(mutation(s, s.RecordConsumable)))
	mux.Handle("POST /api/v1/care/consumables/{id}/cancel", auth.Require("care.write")(mutation(s, s.CancelConsumable)))
	s.registerCareBilling(mux, auth)
}

func (s *Service) nursingProceduresHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	at := s.now()
	if v := r.URL.Query().Get("occurred_at"); v != "" {
		parsed, e := time.Parse(time.RFC3339Nano, v)
		if e != nil || parsed.After(s.now().Add(time.Second)) {
			failure(w, invalid("Waktu tindakan wajib RFC3339 dan tidak di masa depan."))
			return
		}
		at = parsed.UTC().Truncate(time.Microsecond)
	}
	result := map[string]any{"items": []NursingProcedure{}, "options": []nursingOption{}, "can_record": false}
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.nursingConfigured(); e != nil {
			return e
		}
		c, e := s.ResolveContext(r.Context(), tx, p, r.PathValue("id"))
		if e != nil {
			return e
		}
		if !acuteKind(c.Encounter.EncounterKind) {
			return invalid("Tindakan perawat dicatat pada episode IGD atau rawat inap.")
		}
		items := []NursingProcedure{}
		if e = tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, c.Encounter.ID).Order("occurred_at DESC,id").Limit(100).Find(&items).Error; e != nil {
			return e
		}
		result["items"] = items
		if c.Profession == "doctor" || !p.HasPermission("care.write") || s.procedures.ValidateEncounter(r.Context(), tx, p.FacilityID, c.Encounter.ID) != nil {
			return nil
		}
		codes, e := s.procedures.Authorities(r.Context(), tx, p.FacilityID, c.StaffID, c.Encounter.UnitID, s.now())
		if e != nil {
			return e
		}
		options := []nursingOption{}
		var coverage frontdeskapi.ProcedureCoverage
		for _, code := range codes {
			entry, _, e := s.nursingCatalog(r.Context(), tx, p.FacilityID, code, at)
			if e != nil {
				continue
			}
			cov, tariffs, preview, e := s.nursingTariffs(r.Context(), tx, p.FacilityID, c.Encounter.ID, entry.Code, at)
			if e != nil {
				return e
			}
			coverage = cov
			options = append(options, nursingOption{Code: entry.Code, Name: entry.Name, Tariffs: tariffs, AutoTariff: preview})
		}
		result["options"], result["coverage"], result["can_record"], result["occurred_at"] = options, coverage, true, at
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}

func (s *Service) RecordNursingProcedure(ctx context.Context, p identityapi.Principal, encounter string, in NursingProcedureInput) (json.RawMessage, bool, error) {
	if e := s.nursingConfigured(); e != nil {
		return nil, false, e
	}
	in.Code, in.Note, in.LateReason = strings.TrimSpace(in.Code), strings.TrimSpace(in.Note), strings.TrimSpace(in.LateReason)
	if !nursingCode.MatchString(in.Code) || !validNursingQuantity(in.Quantity) || len(in.Note) > 1000 || len(in.LateReason) > 1000 {
		return nil, false, invalid("Kode tindakan, jumlah 0–100 (maksimal 4 desimal) dan catatan hingga 1000 karakter wajib sah.")
	}
	in.OccurredAt = in.OccurredAt.UTC().Truncate(time.Microsecond)
	if e := s.event(in.OccurredAt, in.LateReason); e != nil {
		return nil, false, e
	}
	return s.operation(ctx, p, "nursing-procedure.record", encounter, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if c.Profession == "doctor" {
			return nil, forbidden("Tindakan perawat dicatat oleh perawat/bidan yang sedang bertugas.")
		}
		if !acuteKind(c.Encounter.EncounterKind) {
			return nil, invalid("Tindakan perawat dicatat pada episode IGD atau rawat inap.")
		}
		if e := s.procedures.ValidateEncounter(ctx, tx, p.FacilityID, c.Encounter.ID); e != nil {
			return nil, e
		}
		if in.OccurredAt.Before(c.Encounter.RegisteredAt) {
			return nil, invalid("Waktu tindakan tidak boleh sebelum pasien terdaftar.")
		}
		qualification, e := s.ports.AuthorizeNurse(ctx, tx, p.FacilityID, p.ID, c.StaffID, c.Encounter.UnitID, in.Code, s.now())
		if e != nil {
			return nil, forbidden("Tindakan ini belum menjadi kewenangan Anda di unit pasien.")
		}
		entry, catalog, e := s.nursingCatalog(ctx, tx, p.FacilityID, in.Code, in.OccurredAt)
		if e != nil {
			return nil, e
		}
		coverage, e := s.procedures.Coverage(ctx, tx, p.FacilityID, c.Encounter.ID, in.OccurredAt)
		if e != nil {
			return nil, e
		}
		row := NursingProcedure{ID: newID(), FacilityID: p.FacilityID, EncounterID: c.Encounter.ID, OriginalPatientID: c.Encounter.OriginalPatientID,
			Code: entry.Code, Name: entry.Name, Quantity: in.Quantity, OccurredAt: in.OccurredAt, LateReason: in.LateReason, Note: in.Note,
			StaffID: c.StaffID, Qualification: qualification, CatalogSnapshot: catalog, CoverageSnapshot: raw(coverage),
			Status: "recorded", Version: 1, CreatedBy: p.ID, CreatedAt: s.now()}
		if c.AssignmentID != "" {
			row.AssignmentID = &c.AssignmentID
		}
		tariff, e := s.nursingTariffChoice(ctx, tx, p.FacilityID, entry.Code, in.OccurredAt, coverage, in.TariffID)
		if e != nil {
			return nil, e
		}
		if tariff != "" {
			charge := nursingCharge(c.Encounter.ID, row.ID, entry.Code, in.Quantity, in.OccurredAt, tariff, coverage)
			charge.PatientID = c.Encounter.OriginalPatientID
			result, e := s.procedures.Capture(ctx, tx, p.FacilityID, charge, p.ID, httpserver.RequestID(ctx))
			if e != nil {
				return nil, e
			}
			row.TariffID, row.ChargeID = &tariff, &result.ChargeID
		}
		if e = tx.Create(&row).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "nursing_procedure", row.ID, "nursing-procedure-recorded", 1, row, in.Action, c.Encounter.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": row}, nil
	})
}

// nursingTariffChoice returns the tariff to charge, or "" to record the
// procedure without a charge: no payer decision yet or no tariff in the master.
// Billing then sees the procedure without a charge and follows it up.
func (s *Service) nursingTariffChoice(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time, coverage frontdeskapi.ProcedureCoverage, chosen *string) (string, error) {
	return tariffChoice(ctx, tx, s.procedures.Tariffs, facility, code, at, coverage, chosen)
}

type tariffLister func(context.Context, *gorm.DB, string, string, time.Time, *string, *string) ([]json.RawMessage, error)

func tariffChoice(ctx context.Context, tx *gorm.DB, list tariffLister, facility, code string, at time.Time, coverage frontdeskapi.ProcedureCoverage, chosen *string) (string, error) {
	if !coverage.Priced() {
		if chosen != nil {
			return "", conflict("Lengkapi penjamin episode sebelum memilih tarif tindakan.")
		}
		return "", nil
	}
	tariffs, e := list(ctx, tx, facility, code, at, coverage.ContractID, coverage.ServiceClassID)
	if e != nil {
		return "", e
	}
	if chosen != nil {
		if !validID(*chosen) || !containsTariff(tariffs, *chosen) {
			return "", conflict("Tarif tidak berlaku untuk tindakan, penjamin dan kelas ini.")
		}
		return strings.ToLower(*chosen), nil
	}
	switch len(tariffs) {
	case 0:
		return "", nil
	case 1:
		var only struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(tariffs[0], &only) != nil || !validID(only.ID) {
			return "", conflict("Tarif tindakan tidak dapat dibaca.")
		}
		return only.ID, nil
	}
	return "", conflict("Ada lebih dari satu tarif untuk tindakan ini; pilih tarif yang berlaku.")
}

func containsTariff(items []json.RawMessage, id string) bool {
	for _, item := range items {
		var v struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(item, &v) == nil && strings.EqualFold(v.ID, id) {
			return true
		}
	}
	return false
}

func (s *Service) CancelNursingProcedure(ctx context.Context, p identityapi.Principal, id string, in Action) (json.RawMessage, bool, error) {
	if e := s.nursingConfigured(); e != nil {
		return nil, false, e
	}
	if !validID(id) {
		return nil, false, invalid("Tindakan wajib UUID.")
	}
	var encounter string
	if e := s.db.WithContext(ctx).Model(&NursingProcedure{}).Select("encounter_id").Where("facility_id=? AND id=?", p.FacilityID, id).Scan(&encounter).Error; e != nil {
		return nil, false, e
	}
	if encounter == "" {
		return nil, false, gorm.ErrRecordNotFound
	}
	return s.operation(ctx, p, "nursing-procedure.cancel:"+id, encounter, in, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if c.Profession == "doctor" {
			return nil, forbidden("Pembatalan tindakan perawat dilakukan oleh perawat/bidan yang bertugas.")
		}
		var row NursingProcedure
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=? AND encounter_id=?", p.FacilityID, id, c.Encounter.ID).Take(&row).Error; e != nil {
			return nil, e
		}
		if row.Status != "recorded" || row.Version != in.Version {
			return nil, conflict("Tindakan sudah dibatalkan atau versinya berubah; muat ulang.")
		}
		if row.ChargeID != nil {
			if e := s.procedures.Reverse(ctx, tx, p.FacilityID, *row.ChargeID, "care-nursing-procedure:"+row.ID, in.Reason, p.ID, httpserver.RequestID(ctx)); e != nil {
				var bound interface{ HTTPStatus() int }
				if errors.As(e, &bound) && bound.HTTPStatus() == 409 {
					return nil, conflict("Biaya tindakan sudah masuk invoice atau paket; minta koreksi melalui billing.")
				}
				return nil, e
			}
		}
		now := s.now()
		row.Status, row.CancelReason, row.CancelEvidence, row.CancelledBy, row.CancelledAt, row.Version = "cancelled", strings.TrimSpace(in.Reason), strings.TrimSpace(in.EvidenceRef), &p.ID, &now, row.Version+1
		if e := tx.Model(&NursingProcedure{}).Where("facility_id=? AND id=? AND version=?", p.FacilityID, row.ID, in.Version).
			Updates(map[string]any{"status": row.Status, "cancel_reason": row.CancelReason, "cancel_evidence": row.CancelEvidence, "cancelled_by": p.ID, "cancelled_at": now, "version": row.Version}).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "nursing_procedure", row.ID, "nursing-procedure-cancelled", row.Version, row, in, c.Encounter.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": row}, nil
	})
}

// LookupNursingProcedureBillingSource is the owner proof Billing checks before
// an invoice: the same episode, patient, code, quantity and time as the charge.
func (s *Service) LookupNursingProcedureBillingSource(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if !validID(facility) || !validID(id) {
		return nil, invalid("Referensi tindakan perawat tidak sah.")
	}
	var row NursingProcedure
	if e := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, id).Take(&row).Error; e != nil {
		return nil, e
	}
	status := "performed"
	if row.Status != "recorded" {
		status = "cancelled"
	}
	return json.Marshal(map[string]any{"id": row.ID, "encounter_id": row.EncounterID, "original_patient_id": row.OriginalPatientID, "status": status,
		"version": row.Version, "charge_id": row.ChargeID, "code": row.Code, "quantity": row.Quantity, "occurred_at": row.OccurredAt})
}
