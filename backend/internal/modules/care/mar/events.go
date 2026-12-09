package mar

import (
	careapi "aluraya/backend/internal/modules/care/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"strings"
)

func (s *Service) nursingAuth(encounterID string) authfn {
	return func(ctx context.Context, tx *gorm.DB, p identityapi.Principal) (careapi.Context, error) {
		return s.assertNurseContext(ctx, tx, p, encounterID)
	}
}
func (s *Service) Verify(ctx context.Context, p identityapi.Principal, scheduleID string, in Action) (json.RawMessage, bool, error) {
	return s.run(ctx, p, "schedule.verify:"+scheduleID, in, in, s.nursingAuth(in.EncounterID), func(tx *gorm.DB, c careapi.Context) (any, error) {
		if e := s.routineEncounter(ctx, tx, c); e != nil {
			return nil, e
		}
		v, e := s.schedule(tx, p.FacilityID, scheduleID, true)
		if e != nil {
			return nil, e
		}
		if v.EncounterID != c.Encounter.ID || v.Version != in.Version || (v.Status != "pending" && v.Status != "held") {
			return nil, conflict("Jadwal berubah atau sudah ditutup.")
		}
		if _, _, e = s.source(ctx, tx, c, v.OrderID, v.PreparationID); e != nil {
			return nil, e
		}
		newID, e := id()
		if e != nil {
			return nil, e
		}
		check := Verification{ID: newID, FacilityID: p.FacilityID, ScheduleID: v.ID, ScheduleVersion: v.Version, SourceHash: sourceHash(v), VerifiedBy: p.ID, StaffID: c.StaffID, EvidenceRef: in.EvidenceRef, CreatedAt: s.now(), Snapshot: raw(c)}
		if e = tx.Create(&check).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "mar_verification", check.ID, "verified"); e != nil {
			return nil, e
		}
		return map[string]any{"item": check, "administration_recorded": false}, nil
	})
}
func (s *Service) Record(ctx context.Context, p identityapi.Principal, scheduleID string, in EventInput) (json.RawMessage, bool, error) {
	return s.run(ctx, p, "event.record:"+scheduleID, in.Action, in, s.nursingAuth(in.EncounterID), func(tx *gorm.DB, c careapi.Context) (any, error) {
		if !text(in.SourceKey, 8, 200) || !in.PatientVerified || !in.DrugVerified || !in.InstructionVerified || !in.PolicyChecksConfirmed || len(in.Notes) > 8000 {
			return nil, invalid("Sumber kejadian serta pemeriksaan pasien/obat/instruksi/checks kebijakan RS wajib dicatat.")
		}
		valid := in.Status == "administered" || in.Status == "held" || in.Status == "refused" || in.Status == "not_given" || in.Status == "unavailable"
		if !valid {
			return nil, invalid("Status pelaksanaan eMAR tidak sah.")
		}
		if e := s.assertEventTime(c, in.ActualAt, in.LateReason); e != nil {
			return nil, e
		}
		v, e := s.schedule(tx, p.FacilityID, scheduleID, true)
		if e != nil {
			return nil, e
		}
		if v.EncounterID != c.Encounter.ID || v.Version != in.Version || (v.Status != "pending" && v.Status != "held") {
			return nil, conflict("Jadwal sudah berubah/terminal; catatan terdahulu tidak ditulis ulang.")
		}
		if in.Status == "administered" {
			if e = s.routineEncounter(ctx, tx, c); e != nil {
				return nil, e
			}
			order, current, e := s.source(ctx, tx, c, v.OrderID, v.PreparationID)
			if e != nil {
				return nil, e
			}
			var oldOrder struct {
				Version            int64 `json:"version"`
				InstructionVersion int64 `json:"instruction_version"`
			}
			var oldDispense DispenseSource
			_ = json.Unmarshal(v.PrescriptionSnapshot, &oldOrder)
			_ = json.Unmarshal(v.DispenseSnapshot, &oldDispense)
			var nowOrder struct {
				Version            int64 `json:"version"`
				InstructionVersion int64 `json:"instruction_version"`
			}
			_ = json.Unmarshal(raw(order), &nowOrder)
			if oldOrder.Version != nowOrder.Version || oldOrder.InstructionVersion != nowOrder.InstructionVersion || oldDispense.Version != current.Version {
				return nil, conflict("Instruksi/dispensing berubah sejak penjadwalan; hentikan tugas lama dan telaah sumber baru.")
			}
			if in.ActualAt.Before(current.HandedAt) {
				return nil, conflict("Alur rutin tidak dapat mengklaim obat diberikan sebelum penyerahan farmasi.")
			}
			used, e := s.UsedDispensedQuantity(ctx, tx, p.FacilityID, v.PreparationID)
			if e != nil {
				return nil, e
			}
			usedQty, e := decimal.Parse(used)
			if e != nil {
				return nil, e
			}
			q, e := positive(v.Quantity)
			if e != nil {
				return nil, e
			}
			total, e := usedQty.Add(q)
			if e != nil {
				return nil, e
			}
			available, e := positive(current.UsableQuantity)
			if e != nil || total.Cmp(available) > 0 {
				return nil, conflict("Akumulasi pemberian melebihi output dispensing bersih; rekonsiliasi sumber diperlukan.")
			}
			if v.DoubleCheckRequired {
				if !uuid.MatchString(in.VerificationID) {
					return nil, conflict("Kebijakan RS memerlukan pemeriksaan petugas kedua sebelum pelaksanaan.")
				}
				var check Verification
				if e = tx.Where("facility_id=? AND id=? AND schedule_id=?", p.FacilityID, in.VerificationID, v.ID).Take(&check).Error; e != nil {
					return nil, e
				}
				if check.VerifiedBy == p.ID || check.ScheduleVersion != v.Version || check.SourceHash != sourceHash(v) || check.CreatedAt.After(in.ActualAt) {
					return nil, conflict("Pemeriksa harus berbeda dan memeriksa sumber yang sama sebelum pemberian aktual.")
				}
				u, e := identityapi.LookupUser(ctx, tx, p.FacilityID, check.VerifiedBy)
				if e != nil || !u.Active {
					return nil, forbidden("Akun pemeriksa tidak lagi aktif.")
				}
				checker := identityapi.Principal{ID: u.ID, FacilityID: u.FacilityID, Role: u.Role, UnitID: u.UnitID}
				cc, e := s.assertNurseContext(ctx, tx, checker, c.Encounter.ID)
				if e != nil || cc.StaffID != check.StaffID {
					return nil, forbidden("Penugasan/kewenangan pemeriksa tidak lagi berlaku.")
				}
			} else if in.VerificationID != "" {
				return nil, invalid("Pemeriksaan kedua hanya ditautkan bila kebijakan sumber mewajibkannya.")
			}
		}
		newID, e := id()
		if e != nil {
			return nil, e
		}
		event := Event{ID: newID, FacilityID: p.FacilityID, EncounterID: c.Encounter.ID, OriginalPatientID: c.Encounter.OriginalPatientID, ScheduleID: &v.ID, SourceKey: in.SourceKey, Kind: "routine", Status: in.Status, DrugCode: v.DrugCode, Dose: v.Dose, DoseUnit: v.DoseUnit, Route: v.Route, Quantity: v.Quantity, QuantityUnit: v.QuantityUnit, ActualAt: in.ActualAt.UTC(), RecordedAt: s.now(), LateReason: in.LateReason, Notes: in.Notes, Reason: in.Reason, EvidenceRef: in.EvidenceRef, PerformedBy: p.ID, StaffID: c.StaffID, VerificationID: opt(in.VerificationID), StockKind: "patient_dispensed", SourceSnapshot: raw(map[string]any{"schedule": v, "patient_verified": in.PatientVerified, "drug_verified": in.DrugVerified, "instruction_verified": in.InstructionVerified, "policy_checks_confirmed": in.PolicyChecksConfirmed}), ContextSnapshot: raw(c)}
		if e = s.saveEvent(ctx, tx, p, c, &event); e != nil {
			return nil, e
		}
		v.Status = in.Status
		v.Version++
		v.UpdatedAt = s.now()
		if e = tx.Save(&v).Error; e != nil {
			return nil, e
		}
		return map[string]any{"item": event, "schedule": v, "stock_issued_again": false}, nil
	})
}
func (s *Service) Emergency(ctx context.Context, p identityapi.Principal, in EmergencyInput) (json.RawMessage, bool, error) {
	return s.run(ctx, p, "emergency.record", in.Action, in, s.nursingAuth(in.EncounterID), func(tx *gorm.DB, c careapi.Context) (any, error) {
		if !text(in.SourceKey, 8, 200) || !text(in.AvailableInstructionRef, 8, 1000) || !in.PatientVerified || !in.DrugVerified || !text(in.DrugCode, 1, 100) || !text(in.DoseUnit, 1, 60) || !text(in.Route, 1, 100) || !text(in.QuantityUnit, 1, 60) || len(in.Notes) > 8000 {
			return nil, invalid("Dokumentasi darurat memerlukan sumber kejadian/instruksi tersedia, identitas, obat, dosis/rute/satuan dan bukti aktual.")
		}
		if e := s.assertEventTime(c, in.ActualAt, in.LateReason); e != nil {
			return nil, e
		}
		dose, e := positive(in.Dose)
		if e != nil {
			return nil, e
		}
		qty, e := positive(in.Quantity)
		if e != nil {
			return nil, e
		}
		policy, policyRaw, e := s.policy(ctx, tx, p.FacilityID, in.PolicyDocumentID, in.PolicyHash)
		if e != nil {
			return nil, e
		}
		if !policy.EmergencyRecordingEnabled {
			return nil, forbidden("Kebijakan published yang dipilih tidak mengaktifkan dokumentasi darurat/late order.")
		}
		if s.ports.ResolveDrug == nil {
			return nil, conflict("Owner formularium belum dikonfigurasi.")
		}
		drug, e := s.ports.ResolveDrug(ctx, tx, p.FacilityID, in.DrugCode, in.ActualAt)
		if e != nil {
			return nil, e
		}
		if in.StockKind != "floor_stock" && in.StockKind != "unreconciled" {
			return nil, invalid("Sumber darurat harus floor_stock atau unreconciled yang tetap memerlukan rekonsiliasi.")
		}
		newID, e := id()
		if e != nil {
			return nil, e
		}
		event := Event{ID: newID, FacilityID: p.FacilityID, EncounterID: c.Encounter.ID, OriginalPatientID: c.Encounter.OriginalPatientID, SourceKey: in.SourceKey, Kind: "emergency", Status: "emergency_recorded", DrugCode: in.DrugCode, Dose: dose.String(), DoseUnit: in.DoseUnit, Route: in.Route, Quantity: qty.String(), QuantityUnit: in.QuantityUnit, ActualAt: in.ActualAt.UTC(), RecordedAt: s.now(), LateReason: in.LateReason, Notes: in.Notes, Reason: in.Reason, EvidenceRef: in.EvidenceRef, PerformedBy: p.ID, StaffID: c.StaffID, StockKind: in.StockKind, AvailableInstructionRef: in.AvailableInstructionRef, ContextSnapshot: raw(c)}
		source := map[string]any{"policy": json.RawMessage(policyRaw), "drug": json.RawMessage(drug), "patient_verified": in.PatientVerified, "drug_verified": in.DrugVerified, "policy_checks_confirmed": in.PolicyChecksConfirmed, "review_status_at_recording": "pending", "prescription_verified_before_event": false, "pharmacy_verified_before_event": false, "double_check_required_by_policy": policy.DoubleCheckRequired, "verification_exception": "emergency_retrospective_review"}
		if in.StockKind == "floor_stock" {
			stock, receipt, e := s.issueStock(ctx, tx, p, event.ID, event.DrugCode, StockInput{Action: in.Action, BatchID: in.BatchID, LocationID: in.LocationID, BaseQuantity: in.BaseQuantity, BalanceVersion: in.BalanceVersion})
			if e != nil {
				return nil, e
			}
			event.MovementID = opt(receipt.MovementID)
			source["stock"] = stock
			source["stock_receipt"] = receipt
		} else if in.BatchID != "" || in.LocationID != "" || in.BaseQuantity != "" {
			return nil, invalid("Sumber unreconciled tidak boleh mengklaim ledger stok sebelum rekonsiliasi aktual.")
		}
		event.SourceSnapshot = raw(source)
		if e = s.saveEvent(ctx, tx, p, c, &event); e != nil {
			return nil, e
		}
		return map[string]any{"item": event, "review_status": "pending", "stock_reconciliation_required": event.MovementID == nil}, nil
	})
}
func (s *Service) issueStock(ctx context.Context, tx *gorm.DB, p identityapi.Principal, eventID, drugCode string, in StockInput) (supplyapi.DispensingStock, supplyapi.Result, error) {
	var empty supplyapi.DispensingStock
	var result supplyapi.Result
	if s.ports.LookupStock == nil || s.ports.Inventory == nil {
		return empty, result, conflict("Kontrak owner stok belum dikonfigurasi.")
	}
	if !uuid.MatchString(in.BatchID) || !uuid.MatchString(in.LocationID) || in.BalanceVersion < 1 {
		return empty, result, invalid("Batch/lokasi dan versi saldo floor stock wajib sah.")
	}
	qty, e := positive(in.BaseQuantity)
	if e != nil {
		return empty, result, e
	}
	stock, e := s.ports.LookupStock(ctx, tx, p.FacilityID, in.BatchID, in.LocationID)
	if e != nil {
		return empty, result, e
	}
	var drug struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(stock.SourceSnapshot, &drug) != nil {
		return empty, result, conflict("Identitas obat pada sumber stok tidak dapat dibaca.")
	}
	if !strings.EqualFold(drug.Code, drugCode) || stock.BalanceVersion != in.BalanceVersion || stock.Blocked || stock.Status != "released" {
		return empty, result, conflict("Floor stock tidak cocok dengan obat/versi/status tersedia.")
	}
	reservation, e := s.ports.Inventory.Reserve(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: "care.consumption", SourceKey: eventID, SourceRevision: 1, BatchID: in.BatchID, LocationID: in.LocationID, BaseQuantity: qty.String(), ExpectedVersion: in.BalanceVersion, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, in.IdempotencyKey)
	if e != nil {
		return stock, result, e
	}
	result, e = s.ports.Inventory.Issue(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: "care.consumption", SourceKey: eventID, SourceRevision: 1, BatchID: in.BatchID, LocationID: in.LocationID, ReservationID: reservation.ReservationID, BaseQuantity: qty.String(), ExpectedVersion: reservation.Version, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, in.IdempotencyKey)
	return stock, result, e
}

func (s *Service) Addendum(ctx context.Context, p identityapi.Principal, eventID string, in AddendumInput) (json.RawMessage, bool, error) {
	return s.run(ctx, p, "event.addendum:"+eventID, in.Action, in, nil, func(tx *gorm.DB, c careapi.Context) (any, error) {
		v, e := s.event(tx, p.FacilityID, eventID)
		if e != nil {
			return nil, e
		}
		if v.EncounterID != c.Encounter.ID || !text(in.Text, 10, 8000) {
			return nil, invalid("Addendum wajib untuk encounter yang sama dengan teks10–8000karakter.")
		}
		newID, e := id()
		if e != nil {
			return nil, e
		}
		a := Addendum{ID: newID, FacilityID: p.FacilityID, EventID: v.ID, Text: in.Text, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now(), OriginalHash: v.SHA256}
		a.SHA256 = hash(a)
		if e = tx.Create(&a).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "mar_addendum", a.ID, "addendum_recorded"); e != nil {
			return nil, e
		}
		return map[string]any{"item": a, "original_event_changed": false, "stock_or_dose_reversed": false}, nil
	})
}
func (s *Service) ReconcileStock(ctx context.Context, p identityapi.Principal, eventID string, in StockInput) (json.RawMessage, bool, error) {
	return s.run(ctx, p, "event.stock:"+eventID, in.Action, in, s.nursingAuth(in.EncounterID), func(tx *gorm.DB, c careapi.Context) (any, error) {
		v, e := s.event(tx, p.FacilityID, eventID)
		if e != nil {
			return nil, e
		}
		if v.EncounterID != c.Encounter.ID || v.Kind != "emergency" || v.StockKind != "unreconciled" || v.MovementID != nil {
			return nil, conflict("Hanya sumber darurat unreconciled yang dapat ditautkan ke ledger floor stock berikutnya.")
		}
		var count int64
		if e = tx.Model(&StockReconciliation{}).Where("facility_id=? AND event_id=?", p.FacilityID, eventID).Count(&count).Error; e != nil {
			return nil, e
		}
		if count > 0 {
			return nil, conflict("Sumber stok kejadian ini sudah direkonsiliasi.")
		}
		stock, receipt, e := s.issueStock(ctx, tx, p, v.ID, v.DrugCode, in)
		if e != nil {
			return nil, e
		}
		newID, e := id()
		if e != nil {
			return nil, e
		}
		rec := StockReconciliation{ID: newID, FacilityID: p.FacilityID, EventID: v.ID, MovementID: receipt.MovementID, BatchID: in.BatchID, LocationID: in.LocationID, BaseQuantity: in.BaseQuantity, SourceSnapshot: raw(stock), CreatedBy: p.ID, CreatedAt: s.now()}
		if e = tx.Create(&rec).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "mar_stock_reconciliation", rec.ID, "stock_reconciled"); e != nil {
			return nil, e
		}
		return map[string]any{"item": rec, "original_event_changed": false}, nil
	})
}

func (s *Service) Review(ctx context.Context, p identityapi.Principal, eventID string, in ReviewInput) (json.RawMessage, bool, error) {
	authorize := authfn(nil)
	if in.Role == "pharmacist" {
		authorize = func(ctx context.Context, tx *gorm.DB, p identityapi.Principal) (careapi.Context, error) {
			if s.ports.ResolveReviewContext == nil {
				return careapi.Context{}, conflict("Kontrak akses review apoteker belum dikonfigurasi.")
			}
			v, e := s.event(tx, p.FacilityID, eventID)
			if e != nil {
				return careapi.Context{}, e
			}
			if v.EncounterID != in.EncounterID || v.Kind != "emergency" {
				return careapi.Context{}, forbidden("Sumber review darurat tidak sesuai.")
			}
			return s.ports.ResolveReviewContext(ctx, tx, p, v.EncounterID, in.PharmacistStaffID, in.ActionCode)
		}
	}
	return s.run(ctx, p, "event.review:"+eventID, in.Action, in, authorize, func(tx *gorm.DB, c careapi.Context) (any, error) {
		v, e := s.event(tx, p.FacilityID, eventID)
		if e != nil {
			return nil, e
		}
		if v.Kind != "emergency" || v.EncounterID != c.Encounter.ID || v.PerformedBy == p.ID || !uuid.MatchString(in.OrderID) || (in.Role != "prescriber" && in.Role != "pharmacist") || (in.Decision != "confirmed" && in.Decision != "rejected") {
			return nil, invalid("Review darurat memerlukan sumber resep aktual, jenis reviewer/keputusan sah serta pemeriksa berbeda dari pelaksana.")
		}
		var prev []Review
		if e = tx.Where("facility_id=? AND event_id=?", p.FacilityID, eventID).Find(&prev).Error; e != nil {
			return nil, e
		}
		for _, r := range prev {
			if r.Role == in.Role || r.ReviewedBy == p.ID {
				return nil, conflict("Peran review sudah dicatat atau prescriber/apoteker bukan petugas berbeda.")
			}
			if r.OrderID != in.OrderID {
				return nil, conflict("Kedua review harus menelaah sumber instruksi yang sama.")
			}
		}
		order, e := s.ports.LookupPrescription(ctx, tx, p.FacilityID, in.OrderID)
		if e != nil {
			return nil, e
		}
		if order.EncounterID != c.Encounter.ID || order.CanonicalPatientID != c.Patient.Canonical.ID || order.Kind != "prescription" {
			return nil, conflict("Resep review harus milik pasien/encounter yang sama.")
		}
		if in.Role == "prescriber" {
			if c.Profession != "doctor" || c.Encounter.DoctorUserID != p.ID {
				return nil, forbidden("Review prescriber memerlukan DPJP berwenang saat ini.")
			}
		} else {
			if s.ports.AuthorizePharmacist == nil {
				return nil, conflict("Kontrak kewenangan apoteker belum dikonfigurasi.")
			}
			if _, e = s.ports.AuthorizePharmacist(ctx, tx, p.FacilityID, p.ID, in.PharmacistStaffID, c.Encounter.UnitID, in.ActionCode, s.now()); e != nil {
				return nil, e
			}
		}
		var rx struct {
			Dose     string `json:"dose"`
			DoseUnit string `json:"dose_unit"`
			Route    string `json:"route"`
		}
		_ = json.Unmarshal(order.Prescription, &rx)
		dose, _ := decimal.Parse(rx.Dose)
		if in.Decision == "confirmed" && (order.Status != "submitted" || !strings.EqualFold(order.Code, v.DrugCode) || dose.String() != v.Dose || rx.DoseUnit != v.DoseUnit || rx.Route != v.Route) {
			return nil, conflict("Konfirmasi retrospektif memerlukan instruksi aktual yang sesuai obat/dosis/rute; ketidaksesuaian tetap memerlukan rekonsiliasi.")
		}
		newID, e := id()
		if e != nil {
			return nil, e
		}
		review := Review{ID: newID, FacilityID: p.FacilityID, EventID: eventID, Role: in.Role, Decision: in.Decision, OrderID: in.OrderID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, ReviewedBy: p.ID, CreatedAt: s.now(), SourceSnapshot: raw(order)}
		if e = tx.Create(&review).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "mar_review", review.ID, "reviewed"); e != nil {
			return nil, e
		}
		prev = append(prev, review)
		return map[string]any{"item": review, "review_status": reviewState(prev), "original_event_changed": false, "prior_validation_claimed": false}, nil
	})
}
func reviewState(reviews []Review) string {
	if len(reviews) < 2 {
		return "pending"
	}
	for _, r := range reviews {
		if r.Decision != "confirmed" {
			return "reconciliation_required"
		}
	}
	return "reviewed"
}
