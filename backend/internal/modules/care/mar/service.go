package mar

import (
	careapi "aluraya/backend/internal/modules/care/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/outbox"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
	"strings"
	"time"
)

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type fault struct {
	status  int
	message string
}

func (e fault) Error() string  { return e.message }
func invalid(s string) error   { return fault{422, s} }
func conflict(s string) error  { return fault{409, s} }
func forbidden(s string) error { return fault{403, s} }
func text(s string, min, max int) bool {
	return len(strings.TrimSpace(s)) >= min && len(s) <= max && !strings.ContainsRune(s, 0)
}
func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func hash(v any) string {
	b, _ := json.Marshal(v)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
func id() (string, error) { return audit.NewID() }
func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
func txValid(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
func positive(v string) (decimal.Decimal, error) {
	d, e := decimal.Parse(v)
	if e != nil || d.Sign() <= 0 {
		return d, invalid("Jumlah/dosis wajib string desimal positif maksimal4pecahan; konversi klinis tidak dihitung otomatis.")
	}
	return d, nil
}
func evidence(a Action) error {
	if !uuid.MatchString(a.IdempotencyKey) || !uuid.MatchString(a.EncounterID) || !uuid.MatchString(a.PatientID) || a.PatientVersion < 1 || a.EncounterVersion < 1 || !a.IdentityConfirmed || !text(a.Reason, 10, 1000) || !text(a.EvidenceRef, 8, 500) {
		return invalid("Kunci, identitas, versi konteks, konfirmasi, alasan dan referensi bukti wajib sah.")
	}
	return nil
}
func (s *Service) configured() error {
	if s.ports.ResolveContext == nil || s.ports.LookupPrescription == nil || s.ports.LookupDispense == nil || s.ports.ResolveTemplate == nil || s.ports.MPIReferences == nil {
		return conflict("Kontrak sumber eMAR belum dikonfigurasi.")
	}
	return nil
}
func checkContext(c careapi.Context, a Action) error {
	if a.PatientID != c.Patient.Canonical.ID && a.PatientID != c.Patient.Original.ID || a.PatientVersion != c.Patient.Canonical.Version || a.EncounterID != c.Encounter.ID || a.EncounterVersion != c.Encounter.Version {
		return conflict("Identitas atau versi encounter berubah; muat ulang dan telaah sumber.")
	}
	return nil
}
func nurse(c careapi.Context) error {
	if c.Profession != "nurse" && c.Profession != "midwife" {
		return forbidden("Pencatatan pelaksanaan memerlukan perawat/bidan yang ditugaskan dan masih berwenang.")
	}
	return nil
}
func active(c careapi.Context) error {
	if c.Encounter.AdministrativeStatus != "registered" {
		return conflict("Encounter sudah ditutup; gunakan dokumentasi kejadian terlambat yang direview.")
	}
	return nil
}
func (s *Service) routineEncounter(ctx context.Context, tx *gorm.DB, c careapi.Context) error {
	if e := active(c); e != nil {
		return e
	}
	if s.ports.ValidateRoutineEncounter == nil {
		return conflict("Kontrak lokasi pelayanan aktif belum dikonfigurasi.")
	}
	return s.ports.ValidateRoutineEncounter(ctx, tx, c.Encounter.FacilityID, c.Encounter.ID)
}

type request struct {
	FacilityID  string
	ActorID     string
	Operation   string
	RequestKey  string
	PayloadHash string
	Result      json.RawMessage `gorm:"type:jsonb"`
	CreatedAt   time.Time
}

func (request) TableName() string { return "care.mar_requests" }

type authfn func(context.Context, *gorm.DB, identityapi.Principal) (careapi.Context, error)

func (s *Service) run(ctx context.Context, p identityapi.Principal, operation string, a Action, payload any, authorize authfn, fn func(*gorm.DB, careapi.Context) (any, error)) (json.RawMessage, bool, error) {
	if e := s.configured(); e != nil {
		return nil, false, e
	}
	if e := evidence(a); e != nil {
		return nil, false, e
	}
	if !uuid.MatchString(p.FacilityID) || !uuid.MatchString(p.ID) {
		return nil, false, forbidden("Aktor eMAR tidak sah.")
	}
	var result json.RawMessage
	replayed := false
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := careapi.LockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		var c careapi.Context
		var e error
		if authorize != nil {
			c, e = authorize(ctx, tx, p)
		} else {
			c, e = s.ports.ResolveContext(ctx, tx, p, a.EncounterID)
		}
		if e != nil {
			return e
		}
		if e = checkContext(c, a); e != nil {
			return e
		}
		var prev request
		e = tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, operation, a.IdempotencyKey).Take(&prev).Error
		if e == nil {
			if prev.PayloadHash != hash(payload) {
				return conflict("Kunci idempotensi telah dipakai untuk isi berbeda.")
			}
			result = prev.Result
			replayed = true
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		v, e := fn(tx, c)
		if e != nil {
			return e
		}
		result = raw(v)
		return tx.Create(&request{FacilityID: p.FacilityID, ActorID: p.ID, Operation: operation, RequestKey: a.IdempotencyKey, PayloadHash: hash(payload), Result: result, CreatedAt: s.now()}).Error
	})
	return result, replayed, e
}
func (s *Service) record(ctx context.Context, tx *gorm.DB, p identityapi.Principal, object, objectID, action string) error {
	if e := audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "care.mar." + action, ObjectType: object, ObjectID: objectID, Outcome: "success", Details: raw(map[string]any{"source_domain": "care.mar"})}); e != nil {
		return e
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "care.mar." + action + ".v1", SourceKey: objectID + ":" + action, Payload: raw(map[string]any{"object_id": objectID, "object_type": object, "external_delivery_verified": false})})
	return e
}
func (s *Service) reference(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c careapi.Context, key string) error {
	return s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, c.Encounter.OriginalPatientID, "care.mar", key)
}

type policy struct {
	EmergencyRecordingEnabled bool     `json:"emergency_recording_enabled"`
	DoubleCheckRequired       bool     `json:"double_check_required"`
	Checks                    []string `json:"checks"`
}

func parsePolicy(b json.RawMessage, documentID, digest string) (policy, error) {
	var out policy
	var t struct{ ID, ContentHash, ContentType, Body string }
	var wire struct {
		ID          string `json:"id"`
		ContentHash string `json:"content_hash"`
		ContentType string `json:"content_type"`
		Body        string `json:"body"`
	}
	if json.Unmarshal(b, &wire) != nil {
		return out, conflict("Dokumen kebijakan eMAR tidak dapat dibaca.")
	}
	t.ID = wire.ID
	t.ContentHash = wire.ContentHash
	t.ContentType = wire.ContentType
	t.Body = wire.Body
	var body struct {
		Purpose string `json:"purpose"`
		policy
	}
	if !uuid.MatchString(documentID) || len(digest) != 64 || t.ID != documentID || t.ContentHash != digest || t.ContentType != "application/json" || json.Unmarshal([]byte(t.Body), &body) != nil || body.Purpose != "medication_administration" || len(body.Checks) < 1 || len(body.Checks) > 30 {
		return out, conflict("Kebijakan eMAR wajib template published, hash sesuai dan purpose medication_administration dengan daftar checks RS.")
	}
	seen := map[string]bool{}
	for _, v := range body.Checks {
		if !text(v, 2, 200) || seen[v] {
			return out, invalid("Checks kebijakan RS wajib sah dan unik.")
		}
		seen[v] = true
	}
	return body.policy, nil
}
func (s *Service) policy(ctx context.Context, tx *gorm.DB, facility, documentID, digest string) (policy, json.RawMessage, error) {
	b, e := s.ports.ResolveTemplate(ctx, tx, facility, documentID)
	if e != nil {
		return policy{}, nil, conflict("Kebijakan eMAR tidak published/aktif.")
	}
	v, e := parsePolicy(b, documentID, digest)
	return v, b, e
}
func (s *Service) schedule(tx *gorm.DB, facility, id string, lock bool) (Schedule, error) {
	var v Schedule
	if !uuid.MatchString(id) {
		return v, invalid("ID jadwal wajib UUID.")
	}
	q := tx.Where("facility_id=? AND id=?", facility, id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	e := q.Take(&v).Error
	return v, e
}
func (s *Service) event(tx *gorm.DB, facility, id string) (Event, error) {
	var v Event
	if !uuid.MatchString(id) {
		return v, invalid("ID kejadian wajib UUID.")
	}
	e := tx.Where("facility_id=? AND id=?", facility, id).Take(&v).Error
	return v, e
}
func (s *Service) source(ctx context.Context, tx *gorm.DB, c careapi.Context, orderID, prepID string) (any, DispenseSource, error) {
	order, e := s.ports.LookupPrescription(ctx, tx, c.Encounter.FacilityID, orderID)
	if e != nil {
		return nil, DispenseSource{}, e
	}
	if order.Kind != "prescription" || order.Status != "submitted" || order.InstructionStatus != "active" || order.EncounterID != c.Encounter.ID || order.CanonicalPatientID != c.Patient.Canonical.ID {
		return nil, DispenseSource{}, conflict("Instruksi harus resep aktif untuk encounter/pasien yang sama.")
	}
	d, e := s.ports.LookupDispense(ctx, tx, c.Encounter.FacilityID, prepID)
	if e != nil {
		return nil, d, e
	}
	if d.PreparationID != prepID || d.OrderID != order.ID || d.EncounterID != c.Encounter.ID || (d.PatientID != c.Encounter.OriginalPatientID && d.PatientID != c.Patient.Canonical.ID) || d.Version < 1 || d.HandedAt.IsZero() || d.HandedAt.After(s.now()) {
		return nil, d, conflict("Sumber dispensing/review pasien tidak sesuai atau belum benar-benar diserahkan.")
	}
	if _, e = positive(d.UsableQuantity); e != nil {
		return nil, d, conflict("Sumber dispensing tidak memiliki output tersedia setelah retur.")
	}
	return order, d, nil
}
func (s *Service) CreateSchedule(ctx context.Context, p identityapi.Principal, in ScheduleInput) (json.RawMessage, bool, error) {
	return s.run(ctx, p, "schedule.create", in.Action, in, s.nursingAuth(in.EncounterID), func(tx *gorm.DB, c careapi.Context) (any, error) {
		if e := nurse(c); e != nil {
			return nil, e
		}
		if e := s.routineEncounter(ctx, tx, c); e != nil {
			return nil, e
		}
		if !uuid.MatchString(in.OrderID) || !uuid.MatchString(in.PreparationID) || in.PrescriptionVersion < 1 || in.InstructionVersion < 1 || in.PreparationVersion < 1 || !text(in.DrugCode, 1, 100) || !text(in.DoseUnit, 1, 60) || !text(in.Route, 1, 100) || !text(in.QuantityUnit, 1, 60) || in.ScheduledAt.IsZero() || in.ScheduledAt.Before(c.Encounter.RegisteredAt) || in.ScheduledAt.After(s.now().Add(90*24*time.Hour)) {
			return nil, invalid("Sumber resep/dispense, dosis/rute/satuan serta waktu jadwal wajib sah.")
		}
		dose, e := positive(in.Dose)
		if e != nil {
			return nil, e
		}
		qty, e := positive(in.Quantity)
		if e != nil {
			return nil, e
		}
		order, d, e := s.source(ctx, tx, c, in.OrderID, in.PreparationID)
		if e != nil {
			return nil, e
		}
		var ov struct {
			Version            int64 `json:"version"`
			InstructionVersion int64 `json:"instruction_version"`
		}
		_ = json.Unmarshal(raw(order), &ov)
		sourceDose, e := positive(d.Dose)
		if e != nil {
			return nil, e
		}
		if ov.Version != in.PrescriptionVersion || ov.InstructionVersion != in.InstructionVersion || d.Version != in.PreparationVersion || !strings.EqualFold(d.DrugCode, in.DrugCode) || sourceDose.Cmp(dose) != 0 || d.DoseUnit != in.DoseUnit || d.Route != in.Route || d.QuantityUnit != in.QuantityUnit {
			return nil, conflict("Versi atau dosis/rute/satuan berbeda dari instruksi efektif yang ditelaah farmasi; telaah ulang sumber.")
		}
		available, e := positive(d.UsableQuantity)
		if e != nil || qty.Cmp(available) > 0 {
			return nil, conflict("Jumlah jadwal melebihi output dispensing yang masih tersedia.")
		}
		pol, polRaw, e := s.policy(ctx, tx, p.FacilityID, in.PolicyDocumentID, in.PolicyHash)
		if e != nil {
			return nil, e
		}
		newID, e := id()
		if e != nil {
			return nil, e
		}
		v := Schedule{ID: newID, FacilityID: p.FacilityID, EncounterID: c.Encounter.ID, OriginalPatientID: c.Encounter.OriginalPatientID, OrderID: in.OrderID, PreparationID: in.PreparationID, DrugCode: in.DrugCode, Dose: dose.String(), DoseUnit: in.DoseUnit, Route: in.Route, Quantity: qty.String(), QuantityUnit: in.QuantityUnit, ScheduledAt: in.ScheduledAt.UTC(), Status: "pending", Version: 1, PolicyDocumentID: in.PolicyDocumentID, PolicyHash: in.PolicyHash, DoubleCheckRequired: pol.DoubleCheckRequired, PrescriptionSnapshot: raw(order), DispenseSnapshot: raw(d), PolicySnapshot: polRaw, ContextSnapshot: raw(c), CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
		v.UpdatedAt = v.CreatedAt
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
		if e = s.reference(ctx, tx, p, c, v.ID); e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "mar_schedule", v.ID, "scheduled"); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
}
func (s *Service) UsedDispensedQuantity(ctx context.Context, tx *gorm.DB, facility, preparationID string) (string, error) {
	if !txValid(tx) || !uuid.MatchString(facility) || !uuid.MatchString(preparationID) {
		return "", invalid("Pembacaan pemakaian dispensing memerlukan transaksi dan UUID sah.")
	}
	var value string
	e := tx.WithContext(ctx).Raw(`SELECT coalesce(sum(e.quantity),0)::text FROM care.mar_events e JOIN care.mar_schedules s ON s.id=e.schedule_id AND s.facility_id=e.facility_id WHERE e.facility_id=? AND s.preparation_id=? AND e.status='administered'`, facility, preparationID).Scan(&value).Error
	if e != nil {
		return "", e
	}
	d, e := decimal.Parse(value)
	if e != nil {
		return "", e
	}
	return d.String(), nil
}

func (s *Service) Stop(ctx context.Context, p identityapi.Principal, scheduleID string, in Action) (json.RawMessage, bool, error) {
	return s.run(ctx, p, "schedule.stop:"+scheduleID, in, in, nil, func(tx *gorm.DB, c careapi.Context) (any, error) {
		v, e := s.schedule(tx, p.FacilityID, scheduleID, true)
		if e != nil {
			return nil, e
		}
		if v.EncounterID != c.Encounter.ID || v.Version != in.Version {
			return nil, conflict("Versi/sumber jadwal berubah.")
		}
		if v.Status != "pending" && v.Status != "held" {
			return nil, conflict("Jadwal sudah mempunyai hasil terminal.")
		}
		v.Status = "stopped"
		v.Version++
		v.UpdatedAt = s.now()
		if e = tx.Save(&v).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "mar_schedule", v.ID, "stopped"); e != nil {
			return nil, e
		}
		return map[string]any{"item": v, "instruction_changed": false}, nil
	})
}
func (s *Service) ReconcileOrders(ctx context.Context, p identityapi.Principal, in Action) (json.RawMessage, bool, error) {
	return s.run(ctx, p, "orders.reconcile", in, in, nil, func(tx *gorm.DB, c careapi.Context) (any, error) {
		var schedules []Schedule
		if e := tx.Where("facility_id=? AND encounter_id=? AND status IN ?", p.FacilityID, c.Encounter.ID, []string{"pending", "held"}).Order("id").Find(&schedules).Error; e != nil {
			return nil, e
		}
		count := 0
		for _, v := range schedules {
			order, e := s.ports.LookupPrescription(ctx, tx, p.FacilityID, v.OrderID)
			if e != nil {
				return nil, e
			}
			var old struct {
				Version            int64 `json:"version"`
				InstructionVersion int64 `json:"instruction_version"`
			}
			_ = json.Unmarshal(v.PrescriptionSnapshot, &old)
			if order.Status == "submitted" && order.InstructionStatus == "active" && order.Version == old.Version && order.InstructionVersion == old.InstructionVersion {
				continue
			}
			v.Status = "stopped"
			v.Version++
			v.UpdatedAt = s.now()
			if e = tx.Save(&v).Error; e != nil {
				return nil, e
			}
			if e = s.record(ctx, tx, p, "mar_schedule", v.ID, "source_stopped"); e != nil {
				return nil, e
			}
			count++
		}
		return map[string]any{"stopped_schedules": count, "historical_events_changed": false, "notification_delivery_verified": false}, nil
	})
}

func (s *Service) assertEventTime(c careapi.Context, actual time.Time, lateReason string) error {
	if actual.IsZero() || actual.Before(c.Encounter.RegisteredAt) || actual.After(s.now().Add(time.Minute)) {
		return invalid("Waktu kejadian aktual wajib di dalam episode dan tidak boleh di masa depan.")
	}
	if actual.Before(s.now().Add(-15*time.Minute)) && !text(lateReason, 10, 1000) {
		return invalid("Pencatatan lebih dari15menit setelah kejadian memerlukan alasan keterlambatan; waktu asli dipertahankan.")
	}
	if lateReason != "" && !text(lateReason, 10, 1000) {
		return invalid("Alasan keterlambatan10–1000karakter wajib sah.")
	}
	return nil
}
func (s *Service) saveEvent(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c careapi.Context, v *Event) error {
	v.SHA256 = hash(*v)
	if e := tx.Create(v).Error; e != nil {
		return e
	}
	if e := s.reference(ctx, tx, p, c, v.ID); e != nil {
		return e
	}
	return s.record(ctx, tx, p, "mar_event", v.ID, "recorded")
}
func sameDrugQuantity(v Event, d DispenseSource) bool {
	return strings.EqualFold(v.DrugCode, d.DrugCode) && v.Dose == d.Dose && v.DoseUnit == d.DoseUnit && v.Route == d.Route && v.QuantityUnit == d.QuantityUnit
}
func (s *Service) assertNurseContext(ctx context.Context, tx *gorm.DB, p identityapi.Principal, encounter string) (careapi.Context, error) {
	c, e := s.ports.ResolveContext(ctx, tx, p, encounter)
	if e != nil {
		return c, e
	}
	return c, nurse(c)
}
func sourceHash(v Schedule) string {
	return hash(map[string]any{"schedule_id": v.ID, "version": v.Version, "prescription": v.PrescriptionSnapshot, "dispense": v.DispenseSnapshot, "policy_hash": v.PolicyHash})
}
func mustJSON(v any) string { return fmt.Sprint(string(raw(v))) }
