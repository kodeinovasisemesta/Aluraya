package care

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Nurse procedures and BHP recorded without a charge (no tariff yet, or the
// payer was not settled) wait for Billing. Billing picks the tariff valid at
// the service time; the clinical row receives the charge once and nothing else.

type pendingCareItem struct {
	Kind           string    `json:"kind"`
	ID             string    `json:"id"`
	EncounterID    string    `json:"encounter_id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Quantity       string    `json:"quantity"`
	OccurredAt     time.Time `json:"occurred_at"`
	PatientID      string    `json:"patient_id"`
	PatientVersion int64     `json:"patient_version"`
	PatientName    string    `json:"patient_name"`
	MRN            string    `json:"mrn"`
	BirthDate      *string   `json:"birth_date"`
}

type careChargeInput struct {
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
	TariffID          string `json:"tariff_id"`
	IdempotencyKey    string `json:"idempotency_key"`
}

// careChargeable is the part of a nurse procedure or BHP row Billing needs.
type careChargeable struct {
	ID, EncounterID, OriginalPatientID, Code, Quantity, Status string
	OccurredAt                                                 time.Time
	TariffID, ChargeID, ChargedBy                              *string
	Version                                                    int64
}

func careItemTable(kind string) (table, code string, ok bool) {
	switch kind {
	case "nursing_procedure":
		return "care.nursing_procedures", "code", true
	case "consumable":
		return "care.consumable_uses", "item_code", true
	}
	return "", "", false
}

const pendingCareSQL = `SELECT 'nursing_procedure' AS kind, id::text AS id, encounter_id::text AS encounter_id, code, name, quantity::text AS quantity, occurred_at, original_patient_id::text AS original_patient_id, created_at
	FROM care.nursing_procedures WHERE facility_id=? AND status='recorded' AND charge_id IS NULL
	UNION ALL
	SELECT 'consumable', id::text, encounter_id::text, item_code, item_name, quantity::text, occurred_at, original_patient_id::text, created_at
	FROM care.consumable_uses WHERE facility_id=? AND status='recorded' AND charge_id IS NULL`

// CareTariffTasks tells Billing how many nurse procedures/BHP still need a tariff.
func CareTariffTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	if !p.HasPermission("billing.read") || !p.HasPermission("billing.procedure.charge") {
		return nil
	}
	return list.Collect(tx, `SELECT 'care_missing_tariff' AS key, created_at AS updated_at, '' AS target_id FROM (`+pendingCareSQL+`) items`, p.FacilityID, p.FacilityID)
}

func (s *Service) registerCareBilling(mux *http.ServeMux, auth identityapi.Access) {
	mux.Handle("GET /api/v1/revenue/billing/pending-care-items", auth.Require("billing.read")(http.HandlerFunc(s.pendingCareHTTP)))
	mux.Handle("GET /api/v1/revenue/billing/care-items/{kind}/{id}/tariffs", auth.Require("billing.read")(http.HandlerFunc(s.careTariffsHTTP)))
	mux.Handle("POST /api/v1/revenue/billing/care-items/{kind}/{id}/charge", auth.Require("billing.procedure.charge")(http.HandlerFunc(s.careChargeHTTP)))
}

func (s *Service) pendingCareHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset := 100, 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 || n > 100 {
			failure(w, invalid("Limit harus 1–100."))
			return
		}
		limit = n
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 0 || n > 100000 {
			failure(w, invalid("Offset tidak sah."))
			return
		}
		offset = n
	}
	items := []pendingCareItem{}
	var count int
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			Kind, ID, EncounterID, Code, Name, Quantity, OriginalPatientID string
			OccurredAt                                                     time.Time
		}
		if e := tx.Raw(`SELECT * FROM (`+pendingCareSQL+`) items ORDER BY created_at, id LIMIT ? OFFSET ?`, p.FacilityID, p.FacilityID, limit, offset).Scan(&rows).Error; e != nil {
			return e
		}
		count = len(rows)
		for _, row := range rows {
			patient, e := s.ports.MPIIdentitySnapshots.SnapshotReference(r.Context(), tx, p.FacilityID, row.OriginalPatientID)
			if e != nil {
				return e
			}
			items = append(items, pendingCareItem{Kind: row.Kind, ID: row.ID, EncounterID: row.EncounterID, Code: row.Code, Name: row.Name, Quantity: row.Quantity, OccurredAt: row.OccurredAt,
				PatientID: patient.Canonical.ID, PatientVersion: patient.Canonical.Version, PatientName: patient.Canonical.Name, MRN: patient.Canonical.MRN, BirthDate: patient.Canonical.BirthDate})
		}
		return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "care.pending_charges.read", ObjectType: "care_billing", Outcome: "success", RequestID: httpserver.RequestID(r.Context()), Details: raw(map[string]any{"count": count})})
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": count == limit})
}

func (s *Service) careChargeable(ctx context.Context, tx *gorm.DB, facility, kind, id string, lock bool) (careChargeable, error) {
	var row careChargeable
	table, code, ok := careItemTable(kind)
	if !ok || !validID(id) {
		return row, invalid("Jenis atau ID item keperawatan tidak sah.")
	}
	q := tx.WithContext(ctx).Table(table).Select("id,encounter_id,original_patient_id,"+code+" AS code,quantity::text AS quantity,status,occurred_at,tariff_id,charge_id,charged_by,version").Where("facility_id=? AND id=?", facility, strings.ToLower(id))
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if e := q.Take(&row).Error; e != nil {
		return row, e
	}
	if row.Status != "recorded" {
		return row, conflict("Item sudah dibatalkan; tidak ada biaya yang perlu dilengkapi.")
	}
	return row, nil
}

func (s *Service) careTariffs(kind string) tariffLister {
	if kind == "consumable" {
		return s.procedures.ConsumableTariffs
	}
	return s.procedures.Tariffs
}

func (s *Service) careTariffsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var items []json.RawMessage
	var coverage frontdeskapi.ProcedureCoverage
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.consumablesConfigured(); e != nil {
			return e
		}
		row, e := s.careChargeable(r.Context(), tx, p.FacilityID, r.PathValue("kind"), r.PathValue("id"), false)
		if e != nil {
			return e
		}
		if row.ChargeID != nil {
			return conflict("Biaya untuk item ini sudah tercatat.")
		}
		if coverage, e = s.procedures.Coverage(r.Context(), tx, p.FacilityID, row.EncounterID, row.OccurredAt); e != nil {
			return e
		}
		items = []json.RawMessage{}
		if coverage.Priced() {
			if items, e = s.careTariffs(r.PathValue("kind"))(r.Context(), tx, p.FacilityID, row.Code, row.OccurredAt, coverage.ContractID, coverage.ServiceClassID); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": items, "coverage": coverage})
}

func (s *Service) careChargeHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var in careChargeInput
	if !decode(w, r, &in) {
		return
	}
	out, e := s.ChargeCareItem(r.Context(), p, r.PathValue("kind"), strings.ToLower(r.PathValue("id")), in)
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 201, out)
}

// ChargeCareItem attaches a charge, once, to a nurse procedure or BHP use that
// was recorded without one. The tariff must be valid at the service time.
func (s *Service) ChargeCareItem(ctx context.Context, p identityapi.Principal, kind, id string, in careChargeInput) (any, error) {
	if !validID(in.PatientID) || in.PatientVersion < 1 || !in.IdentityConfirmed || !validID(in.TariffID) {
		return nil, invalid("Konfirmasi pasien dan tarif diperlukan.")
	}
	var out any
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.consumablesConfigured(); e != nil {
			return e
		}
		row, e := s.careChargeable(ctx, tx, p.FacilityID, kind, id, true)
		if e != nil {
			return e
		}
		if row.ChargeID != nil {
			// A repeated click by the same officer with the same tariff is a replay.
			if row.ChargedBy != nil && *row.ChargedBy == p.ID && row.TariffID != nil && strings.EqualFold(*row.TariffID, in.TariffID) {
				out = map[string]any{"item": row, "replayed": true}
				return nil
			}
			return conflict("Biaya untuk item ini sudah tercatat.")
		}
		patient, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, row.OriginalPatientID)
		if e != nil {
			return e
		}
		if patient.Canonical.Version != in.PatientVersion || (!strings.EqualFold(in.PatientID, patient.Canonical.ID) && !strings.EqualFold(in.PatientID, patient.Original.ID)) {
			return conflict("Identitas pasien berubah atau berbeda. Muat ulang dan cocokkan kembali.")
		}
		coverage, e := s.procedures.Coverage(ctx, tx, p.FacilityID, row.EncounterID, row.OccurredAt)
		if e != nil {
			return e
		}
		tariff, e := tariffChoice(ctx, tx, s.careTariffs(kind), p.FacilityID, row.Code, row.OccurredAt, coverage, &in.TariffID)
		if e != nil {
			return e
		}
		charge := nursingCharge(row.EncounterID, row.ID, row.Code, row.Quantity, row.OccurredAt, tariff, coverage)
		if kind == "consumable" {
			charge.SourceDomain = consumableDomain
		}
		charge.PatientID = row.OriginalPatientID
		result, e := s.procedures.Capture(ctx, tx, p.FacilityID, charge, p.ID, httpserver.RequestID(ctx))
		if e != nil {
			return e
		}
		table, _, _ := careItemTable(kind)
		update := tx.Table(table).Where("facility_id=? AND id=? AND version=?", p.FacilityID, row.ID, row.Version).
			Updates(map[string]any{"tariff_id": tariff, "charge_id": result.ChargeID, "charged_by": p.ID, "version": row.Version + 1})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return conflict("Item berubah saat biaya dicatat; muat ulang.")
		}
		row.TariffID, row.ChargeID, row.ChargedBy, row.Version = &tariff, &result.ChargeID, &p.ID, row.Version+1
		object := "nursing_procedure"
		if kind == "consumable" {
			object = "consumable_use"
		}
		if e = s.record(ctx, tx, p, object, row.ID, strings.ReplaceAll(object, "_", "-")+"-charged", row.Version, row, Action{Reason: "Biaya susulan dari tarif yang berlaku saat layanan", EvidenceRef: "billing:" + result.ChargeID}, row.OriginalPatientID); e != nil {
			return e
		}
		out = map[string]any{"item": row, "charge_id": result.ChargeID}
		return nil
	})
	return out, e
}
