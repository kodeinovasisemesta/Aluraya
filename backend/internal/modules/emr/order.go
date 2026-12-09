package emr

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/outbox"
	"context"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

// emitEvent writes metadata only in the clinical transaction. Unregistered
// consumers remain pending; the platform worker cannot mark these delivered.
func (s *Service) emitEvent(ctx context.Context, tx *gorm.DB, facility, kind, source string, payload any) (string, error) {
	if !emrTx(tx) {
		return "", emrInvalid("Event klinis memerlukan transaksi domain.")
	}
	data, e := json.Marshal(payload)
	if e != nil {
		return "", e
	}
	var metadata map[string]json.RawMessage
	if e = json.Unmarshal(data, &metadata); e != nil || metadata == nil {
		return "", emrInvalid("Event klinis memerlukan objek metadata minimum.")
	}
	allowed := map[string]bool{"document_id": true, "encounter_id": true, "document_version": true, "revision": true, "sha256": true, "addendum_of_id": true, "order_id": true, "order_version": true, "instruction_version": true, "stop_id": true, "correction_id": true, "task_id": true, "task_version": true, "critical_id": true, "critical_version": true, "kind": true, "status": true}
	for key := range metadata {
		if !allowed[key] {
			return "", emrInvalid("Payload outbox klinis hanya menerima ID, versi dan status metadata.")
		}
	}
	return outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: facility, Kind: kind, SourceKey: source, Payload: data})
}
func orderKind(kind string) bool {
	switch kind {
	case "procedure", "consultation", "lab", "radiology", "prescription":
		return true
	}
	return false
}
func orderReason(reason string) error {
	if !emrText(reason, 10, 1000) {
		return emrInvalid("Alasan minimal 10 dan maksimal 1000 karakter wajib dicatat.")
	}
	return nil
}
func (s *Service) orderHistory(ctx context.Context, tx *gorm.DB, item Order, action, actor string) error {
	raw, e := json.Marshal(item)
	if e != nil {
		return e
	}
	return tx.WithContext(ctx).Create(&OrderHistory{ID: emrID(), FacilityID: item.FacilityID, OrderID: item.ID, Version: item.Version, Snapshot: raw, Action: action, ActorID: actor, OccurredAt: s.now()}).Error
}
func (s *Service) lockOrder(ctx context.Context, tx *gorm.DB, facility, id string) (Order, error) {
	var item Order
	if !emrUUID.MatchString(id) {
		return item, emrInvalid("ID order tidak valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&item).Error
	return item, e
}
func (s *Service) orderAllergyReview(ctx context.Context, tx *gorm.DB, clinical ClinicalContext, drug string, prescription *Prescription) (json.RawMessage, error) {
	if prescription == nil || !prescription.AllergyReviewConfirmed || prescription.AllergyReviewVersion < 1 {
		return nil, emrInvalid("Telaah alergi eksplisit dan versi review wajib diisi sebelum e-resep.")
	}
	review, previous, e := s.safetyEvidence(ctx, tx, clinical)
	if e != nil || review.Version < 1 {
		return nil, emrConflict("Catat telaah alergi kunjungan sebelum membuat resep.")
	}
	if review.Version != prescription.AllergyReviewVersion {
		return nil, emrConflict("Telaah alergi berubah; periksa ulang sebelum resep dikirim.")
	}
	retained, e := s.retainedPrescriptionSafety(ctx, tx, clinical.Encounter.FacilityID, clinical.Encounter.OriginalPatientID)
	if e != nil {
		return nil, e
	}
	matched := false
	priorPositive := retained.PositiveHistory
	for _, allergy := range review.Allergies {
		if allergy.DrugCode != "" && strings.EqualFold(allergy.DrugCode, drug) {
			matched = true
		}
	}
	for _, prior := range previous {
		if prior.AllergyStatus == "present" {
			priorPositive = true
		}
		for _, allergy := range prior.Allergies {
			if allergy.DrugCode != "" && strings.EqualFold(allergy.DrugCode, drug) {
				matched = true
			}
		}
	}
	if len(prescription.AllergyReviewReason) > 1000 {
		return nil, emrInvalid("Alasan telaah alergi terlalu panjang.")
	}
	if review.AllergyStatus != "reviewed_none" || matched || priorPositive {
		if e = orderReason(prescription.AllergyReviewReason); e != nil {
			return nil, emrInvalid("Alergi belum diketahui atau tercatat; telaah dokter dan alasan minimal 10 karakter wajib diisi.")
		}
	}
	return json.Marshal(map[string]any{"review": review, "previous_reviews": previous, "retained_safety": retained, "prior_positive_review": priorPositive, "drug_code": drug, "coded_match": matched, "review_confirmed": true, "review_reason": prescription.AllergyReviewReason, "reviewed_by_doctor": clinical.Doctor, "clinical_interaction_engine": false})
}
func (s *Service) validateOrder(ctx context.Context, tx *gorm.DB, clinical ClinicalContext, in OrderInput) (Order, error) {
	var item Order
	if clinical.Encounter.AdministrativeStatus != "registered" {
		return item, emrConflict("Order baru atau perubahan order hanya pada kunjungan terdaftar yang aktif.")
	}
	if !orderKind(in.Kind) || !emrText(in.Code, 1, 64) || !emrText(in.Instructions, 1, 4000) || (in.Priority != "routine" && in.Priority != "urgent") || in.RequestedAt.IsZero() || in.RequestedAt.After(s.now().Add(5*time.Minute)) {
		return item, emrInvalid("Jenis, kode, prioritas, instruksi dan waktu order wajib valid.")
	}
	quantity, e := decimal.Parse(in.Quantity)
	if e != nil || quantity.Sign() <= 0 {
		return item, emrInvalid("Quantity harus string desimal positif maksimum empat angka pecahan.")
	}
	if in.ConsentID != nil && (!emrUUID.MatchString(*in.ConsentID) || in.Kind != "procedure") {
		return item, emrInvalid("Referensi consent tindakan tidak sesuai.")
	}
	var source, allergy json.RawMessage
	allergy = json.RawMessage(`{}`)
	if in.Kind == "prescription" {
		if s.ports.ResolveDrug == nil || in.Prescription == nil {
			return item, emrInvalid("Obat terstruktur dan formularium aktif wajib dipilih.")
		}
		p := *in.Prescription
		dose, e := decimal.Parse(p.Dose)
		if e != nil || dose.Sign() <= 0 || !emrText(p.DoseUnit, 1, 64) || !emrText(p.Route, 1, 64) || !emrText(p.Frequency, 1, 200) || !emrText(p.Duration, 1, 200) || !emrText(p.QuantityUnit, 1, 64) {
			return item, emrInvalid("Dosis desimal positif, satuan, rute, frekuensi, durasi dan satuan jumlah wajib diisi oleh dokter.")
		}
		source, e = s.ports.ResolveDrug(ctx, tx, clinical.Encounter.FacilityID, in.Code, s.now())
		if e != nil {
			return item, e
		}
		var drug struct{ Code, DosageForm, Strength, BaseUnit, DispenseUnit, ConversionFactor string }
		if e = json.Unmarshal(source, &drug); e != nil {
			return item, e
		}
		// Source owner supplies snake_case fields; check the required metadata
		// explicitly instead of inferring a dispense/dose unit from free text.
		var raw map[string]json.RawMessage
		if e = json.Unmarshal(source, &raw); e != nil {
			return item, e
		}
		read := func(key string) string { var v string; _ = json.Unmarshal(raw[key], &v); return v }
		if read("dosage_form") == "" || read("strength") == "" || read("base_unit") == "" || read("dispense_unit") == "" || read("conversion_factor") == "" || !strings.EqualFold(p.QuantityUnit, read("dispense_unit")) {
			return item, emrInvalid("Sediaan/kekuatan/satuan formularium wajib lengkap dan satuan jumlah harus sesuai satuan dispensing.")
		}
		p.Dose = dose.String()
		p.QuantityUnit = read("dispense_unit")
		in.Prescription = &p
		allergy, e = s.orderAllergyReview(ctx, tx, clinical, in.Code, &p)
		if e != nil {
			return item, e
		}
	} else {
		if in.Prescription != nil {
			return item, emrInvalid("Aturan dosis hanya untuk order resep.")
		}
		if s.ports.ResolveCatalog == nil {
			return item, emrInvalid("Referensi klinis belum tersedia.")
		}
		kind := "procedure"
		if in.Kind == "lab" || in.Kind == "radiology" {
			kind = "examination"
		}
		if in.Kind == "consultation" {
			kind = "unit"
		}
		source, e = s.ports.ResolveCatalog(ctx, tx, clinical.Encounter.FacilityID, kind, in.Code, s.now())
		if e != nil {
			return item, e
		}
	}
	if !json.Valid(source) {
		return item, emrInvalid("Snapshot kode tidak valid.")
	}
	patient, e := json.Marshal(clinical.Patient)
	if e != nil {
		return item, e
	}
	item = Order{FacilityID: clinical.Encounter.FacilityID, EncounterID: clinical.Encounter.ID, OriginalPatientID: clinical.Encounter.OriginalPatientID, CanonicalPatientID: clinical.Patient.Canonical.ID, PatientSnapshot: patient, DoctorSnapshot: clinical.Doctor, Kind: in.Kind, Code: strings.TrimSpace(in.Code), Priority: in.Priority, Instructions: strings.TrimSpace(in.Instructions), Quantity: quantity.String(), RequestedAt: in.RequestedAt, ConsentID: in.ConsentID, Prescription: in.Prescription, SourceSnapshot: source, AllergySnapshot: allergy}
	return item, nil
}
func (s *Service) saveOrder(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in OrderInput, request string) (Order, error) {
	if id == "" {
		id = emrID()
	}
	var old Order
	var e error
	if in.Version > 0 {
		old, e = s.lockOrder(ctx, tx, p.FacilityID, id)
		if e != nil {
			return old, e
		}
		if old.CreatedBy != p.ID || old.Status != "draft" {
			return old, emrForbidden("Hanya penulis order draft dapat mengubah isinya.")
		}
		if e = emrVersion(old.Version, in.Version); e != nil {
			return old, e
		}
		if old.EncounterID != in.EncounterID {
			return old, emrConflict("Konteks order tidak dapat dipindahkan.")
		}
	}
	clinical, e := s.authorize(ctx, tx, p, in.EncounterID, &in.ContextInput, fmt.Sprintf("order:%s:%d", id, in.Version+1))
	if e != nil {
		return old, e
	}
	if in.Kind == "procedure" {
		actual, e := s.ports.AuthorizeDoctor(ctx, tx, p.FacilityID, p.ID, clinical.Encounter.DoctorStaffID, clinical.Encounter.UnitID, in.Code, s.now())
		if e != nil {
			return old, emrForbidden("Privilege tindakan yang diorder belum sah untuk dokter pada unit ini.")
		}
		clinical.Doctor = actual
	}
	item, e := s.validateOrder(ctx, tx, clinical, in)
	if e != nil {
		return old, e
	}
	now := s.now()
	item.ID = id
	item.Status = "draft"
	item.Version = 1
	item.CreatedBy = p.ID
	item.UpdatedBy = p.ID
	item.CreatedAt = now
	item.UpdatedAt = now
	action := "created"
	if in.Version > 0 {
		action = "draft_updated"
		item.Version = old.Version + 1
		item.CreatedBy = old.CreatedBy
		item.CreatedAt = old.CreatedAt
		e = tx.Save(&item).Error
	} else {
		e = tx.Create(&item).Error
	}
	if e != nil {
		return item, e
	}
	if e = s.orderHistory(ctx, tx, item, action, p.ID); e != nil {
		return item, e
	}
	e = s.event(ctx, tx, p, "emr.order."+action, "emr_order", item.ID, request)
	return item, e
}
func (s *Service) transitionOrder(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in OrderMutation, request string) (any, error) {
	item, e := s.lockOrder(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	if item.EncounterID != in.EncounterID {
		return nil, emrConflict("Konteks order berbeda.")
	}
	if e = emrVersion(item.Version, in.Version); e != nil {
		return nil, e
	}
	clinical, e := s.authorize(ctx, tx, p, item.EncounterID, &in.ContextInput, fmt.Sprintf("order:%s:%d:%s", id, item.Version+1, action))
	if e != nil {
		return nil, e
	}
	if len(in.Reason) > 1000 {
		return nil, emrInvalid("Alasan maksimal 1000 karakter.")
	}
	now := s.now()
	if action == "corrections" {
		if item.Status != "submitted" {
			return nil, emrConflict("Koreksi memerlukan order yang sudah dikirim.")
		}
		if e = orderReason(in.Reason); e != nil {
			return nil, e
		}
		correction := OrderCorrection{ID: emrID(), FacilityID: p.FacilityID, EncounterID: item.EncounterID, OrderID: item.ID, OrderVersion: item.Version, Reason: in.Reason, Status: "pending", CreatedBy: p.ID, CreatedAt: now}
		if e = tx.Create(&correction).Error; e != nil {
			return nil, e
		}
		if _, e = s.emitEvent(ctx, tx, p.FacilityID, "emr.order.correction_requested.v1", "correction:"+correction.ID, map[string]any{"order_id": item.ID, "encounter_id": item.EncounterID, "order_version": item.Version, "correction_id": correction.ID}); e != nil {
			return nil, e
		}
		if e = s.event(ctx, tx, p, "emr.order.correction_requested", "emr_order_correction", correction.ID, request); e != nil {
			return nil, e
		}
		return correction, nil
	}
	if item.CreatedBy != p.ID {
		return nil, emrForbidden("Hanya penulis order dapat mengirim atau membatalkan order.")
	}
	switch action {
	case "submit":
		if item.Status != "draft" {
			return nil, emrConflict("Hanya draft dapat dikirim.")
		}
		if item.Kind == "procedure" {
			actual, e := s.ports.AuthorizeDoctor(ctx, tx, p.FacilityID, p.ID, clinical.Encounter.DoctorStaffID, clinical.Encounter.UnitID, item.Code, s.now())
			if e != nil {
				return nil, emrForbidden("Privilege tindakan yang diorder tidak lagi sah.")
			}
			clinical.Doctor = actual
		}
		refreshed, e := s.validateOrder(ctx, tx, clinical, OrderInput{Kind: item.Kind, Code: item.Code, Priority: item.Priority, Instructions: item.Instructions, Quantity: item.Quantity, RequestedAt: item.RequestedAt, ConsentID: item.ConsentID, Prescription: item.Prescription})
		if e != nil {
			return nil, e
		}
		if item.Kind == "procedure" {
			consent := ""
			if item.ConsentID != nil {
				consent = *item.ConsentID
			}
			if e = s.requireOrderConsent(ctx, tx, p.FacilityID, item.EncounterID, item.Code, consent); e != nil {
				return nil, e
			}
		}
		item.SourceSnapshot = refreshed.SourceSnapshot
		item.AllergySnapshot = refreshed.AllergySnapshot
		item.PatientSnapshot = refreshed.PatientSnapshot
		item.CanonicalPatientID = refreshed.CanonicalPatientID
		item.DoctorSnapshot = refreshed.DoctorSnapshot
		item.Status = "submitted"
		item.SubmittedAt = &now
		item.Version++
		item.UpdatedBy = p.ID
		item.UpdatedAt = now
		if e = tx.Save(&item).Error; e != nil {
			return nil, e
		}
		task := Task{ID: emrID(), FacilityID: p.FacilityID, EncounterID: item.EncounterID, OrderID: item.ID, Kind: item.Kind, Status: "pending", Version: 1, CreatedAt: now, UpdatedAt: now}
		if e = tx.Create(&task).Error; e != nil {
			return nil, e
		}
	case "cancel":
		if item.Status != "draft" && item.Status != "submitted" {
			return nil, emrConflict("Order sudah terminal.")
		}
		if e = orderReason(in.Reason); e != nil {
			return nil, e
		}
		if item.Status == "submitted" {
			var task Task
			if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND order_id=?", p.FacilityID, item.ID).Take(&task).Error; e != nil {
				return nil, e
			}
			if task.Status != "pending" {
				return nil, emrConflict("Order telah diterima/dikerjakan domain tujuan; ajukan koreksi, bukan pembatalan diam-diam.")
			}
			if e = tx.Model(&Task{}).Where("id=? AND facility_id=?", task.ID, p.FacilityID).Updates(map[string]any{"status": "cancelled", "version": task.Version + 1, "updated_at": now}).Error; e != nil {
				return nil, e
			}
		}
		item.Status = "cancelled"
		item.CancelReason = in.Reason
		item.CancelledAt = &now
		item.Version++
		item.UpdatedBy = p.ID
		item.UpdatedAt = now
		if e = tx.Save(&item).Error; e != nil {
			return nil, e
		}
	default:
		return nil, emrInvalid("Aksi order tidak valid.")
	}
	if e = s.orderHistory(ctx, tx, item, action, p.ID); e != nil {
		return nil, e
	}
	kind := "emr.order.submitted.v1"
	if action == "cancel" {
		kind = "emr.order.cancelled.v1"
	}
	if _, e = s.emitEvent(ctx, tx, p.FacilityID, kind, fmt.Sprintf("order:%s:%d", item.ID, item.Version), map[string]any{"order_id": item.ID, "encounter_id": item.EncounterID, "order_version": item.Version, "kind": item.Kind}); e != nil {
		return nil, e
	}
	if e = s.event(ctx, tx, p, "emr.order."+action, "emr_order", item.ID, request); e != nil {
		return nil, e
	}
	return item, nil
}
