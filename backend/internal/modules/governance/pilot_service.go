package governance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/outbox"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type pilotError struct {
	status        int
	code, message string
}

func (e *pilotError) Error() string   { return e.message }
func pInvalid(message string) error   { return &pilotError{422, "INVALID_PILOT_INPUT", message} }
func pConflict(message string) error  { return &pilotError{409, "PILOT_STATE_CONFLICT", message} }
func pForbidden(message string) error { return &pilotError{403, "PILOT_REVIEW_REQUIRED", message} }
func pText(v string, min, max int) bool {
	return len(strings.TrimSpace(v)) >= min && len(v) <= max && !strings.ContainsAny(v, "\x00")
}

var pHashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var pRequirementPattern = regexp.MustCompile(`^FR-[A-Z][A-Z0-9_]{1,15}-[0-9]{2}$`)

func pJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func pHash(v any) string          { h := sha256.Sum256(pJSON(v)); return hex.EncodeToString(h[:]) }
func pID() string {
	v, e := audit.NewID()
	if e != nil {
		panic(e)
	}
	return v
}

var pilotGates = []PilotGate{
	{"scope_authorization", "Otorisasi scope dan unit", []string{"rs_attestation"}},
	{"e2e", "Alur pelayanan menyeluruh", []string{"engineering"}},
	{"uat", "Penerimaan kebutuhan dan UAT RS", []string{"rs_attestation"}},
	{"migration", "Rekonsiliasi migrasi dan saldo awal", []string{"rs_attestation"}},
	{"integrations", "Integrasi dan batas mitra", []string{"partner_attestation"}},
	{"load", "Beban dan kapasitas", []string{"engineering"}},
	{"restore", "Pemulihan backup", []string{"engineering"}},
	{"downtime", "Downtime dan rekonsiliasi kembali", []string{"rs_attestation"}},
	{"training", "Pelatihan dan dukungan petugas", []string{"rs_attestation"}},
	{"cutover", "Cutover, pemantauan dan rollback", []string{"rs_attestation"}},
}
var pilotCapabilities = []map[string]string{
	{"code": "mpi", "name": "Identitas pasien / MPI"}, {"code": "frontdesk", "name": "Pendaftaran dan antrean"}, {"code": "emr", "name": "RME rawat jalan"}, {"code": "diagnostics_manual", "name": "Laboratorium/radiologi manual"}, {"code": "dispensing", "name": "Pelayanan farmasi"}, {"code": "billing", "name": "Billing dan piutang"}, {"code": "selfpay_cash", "name": "Pasien umum dan kas tunai"}, {"code": "claims_manual", "name": "Casemix/klaim manual"}, {"code": "bpjs_jkn", "name": "Layanan JKN dengan integrasi BPJS"}, {"code": "payment_digital", "name": "Pembayaran digital vendor"}, {"code": "satusehat", "name": "Publikasi SATUSEHAT"}, {"code": "pacs", "name": "PACS eksternal"},
}
var pilotIntegrationCodes = map[string]bool{"vclaim": true, "eklaim": true, "satusehat": true, "payment_gateway": true, "pacs": true}

func pGate(code string) (PilotGate, bool) {
	for _, g := range pilotGates {
		if g.Code == code {
			return g, true
		}
	}
	return PilotGate{}, false
}
func pCapability(code string) bool {
	for _, c := range pilotCapabilities {
		if c["code"] == code {
			return true
		}
	}
	return false
}
func pOrigins(purpose string, g PilotGate) []string {
	if purpose == "engineering_rehearsal" {
		return []string{"engineering"}
	}
	return g.OperationalOrigins
}
func pContains(values []string, v string) bool {
	for _, s := range values {
		if s == v {
			return true
		}
	}
	return false
}

func (s *PilotService) authorize(ctx context.Context, tx *gorm.DB, p identityapi.Principal) error {
	if p.Role != "admin" || !uuid.MatchString(p.ID) || !uuid.MatchString(p.FacilityID) {
		return pForbidden("Pilot memerlukan petugas administrator berwenang.")
	}
	u, e := identityapi.LookupUser(ctx, tx, p.FacilityID, p.ID)
	if e != nil || !u.Active || u.Role != "admin" {
		return pForbidden("Akun pilot tidak lagi aktif atau berwenang.")
	}
	return nil
}
func (s *PilotService) lock(tx *gorm.DB, facility string) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "governance-pilot:"+facility).Error
}
func (s *PilotService) release(tx *gorm.DB, facility, id string, lock bool) (PilotRelease, error) {
	var v PilotRelease
	if !uuid.MatchString(id) {
		return v, gorm.ErrRecordNotFound
	}
	q := tx.Where("facility_id=? AND id=?", facility, strings.ToLower(id))
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	e := q.Take(&v).Error
	return v, e
}
func (s *PilotService) validateScope(ctx context.Context, tx *gorm.DB, facility string, in PilotReleaseInput) (PilotRelease, error) {
	v := PilotRelease{Code: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name), UnitID: strings.ToLower(in.UnitID), Purpose: in.Purpose, TargetEnvironment: in.TargetEnvironment, StartsAt: in.StartsAt.UTC().Truncate(time.Microsecond), EndsAt: in.EndsAt.UTC().Truncate(time.Microsecond), Capabilities: in.Capabilities, SOPDocumentIDs: in.SOPDocumentIDs, SupportContact: in.SupportContact, RollbackPlan: in.RollbackPlan}
	if v.SOPDocumentIDs == nil {
		v.SOPDocumentIDs = []string{}
	}
	for i := range v.Capabilities {
		if v.Capabilities[i].RequiredIntegrations == nil {
			v.Capabilities[i].RequiredIntegrations = []string{}
		}
	}
	if !codePattern.MatchString(v.Code) || !pText(v.Name, 3, 200) || !uuid.MatchString(v.UnitID) || !pText(v.SupportContact, 8, 500) || !pText(v.RollbackPlan, 20, 4000) {
		return v, pInvalid("Kode, nama, unit, kontak bantuan dan rencana rollback wajib sah.")
	}
	if v.Purpose != "engineering_rehearsal" && v.Purpose != "operational_pilot" {
		return v, pInvalid("Tujuan pilot tidak sah.")
	}
	if v.TargetEnvironment != "development" && v.TargetEnvironment != "staging" && v.TargetEnvironment != "production" || v.Purpose == "engineering_rehearsal" && v.TargetEnvironment == "production" {
		return v, pInvalid("Rehearsal engineering tidak menargetkan production.")
	}
	if v.StartsAt.IsZero() || !v.EndsAt.After(v.StartsAt) || !v.EndsAt.After(s.now()) || v.EndsAt.Sub(v.StartsAt) > 90*24*time.Hour {
		return v, pInvalid("Jendela pilot wajib sah, belum berakhir, dan maksimum90hari.")
	}
	if s.ports.ValidateUnit == nil {
		return v, pConflict("Resolver unit pilot belum tersedia.")
	}
	if e := s.ports.ValidateUnit(ctx, tx, facility, v.UnitID); e != nil {
		return v, pConflict("Unit pilot tidak aktif atau di luar fasilitas.")
	}
	if len(v.Capabilities) < 1 || len(v.Capabilities) > 30 || len(v.SOPDocumentIDs) > 30 {
		return v, pInvalid("Scope wajib memiliki1–30 kapabilitas dan maksimal30 SOP.")
	}
	seen := map[string]bool{}
	enabled := 0
	for _, c := range v.Capabilities {
		if !pCapability(c.Code) || seen[c.Code] || !pText(c.Reason, 10, 2000) || !pText(c.AcceptanceCriteria, 10, 4000) || len(c.RequirementIDs) < 1 || len(c.RequirementIDs) > 30 {
			return v, pInvalid("Kapabilitas, alasan, acceptance criteria atau requirement tidak sah/duplikat.")
		}
		seen[c.Code] = true
		if c.Status != "enabled" && c.Status != "partial" && c.Status != "excluded" || c.RequirementStatus != "met" && c.RequirementStatus != "partial" && c.RequirementStatus != "excluded" || c.Status == "excluded" && c.RequirementStatus != "excluded" || c.Status == "partial" && c.RequirementStatus == "met" || c.Status == "enabled" && c.RequirementStatus == "excluded" {
			return v, pInvalid("Status kapabilitas dan cakupan requirement harus konsisten; parsial tidak dinyatakan penuh.")
		}
		ids := map[string]bool{}
		for _, id := range c.RequirementIDs {
			if !pRequirementPattern.MatchString(id) || ids[id] {
				return v, pInvalid("ID requirement wajib mengikuti FR-DOMAIN-01 dan tidak duplikat.")
			}
			ids[id] = true
		}
		integrations := map[string]bool{}
		for _, id := range c.RequiredIntegrations {
			if !pilotIntegrationCodes[id] || integrations[id] {
				return v, pInvalid("Integrasi kapabilitas tidak sah/duplikat.")
			}
			integrations[id] = true
		}
		if c.Status != "excluded" {
			enabled++
			mandatory := map[string][]string{"bpjs_jkn": {"vclaim", "eklaim"}, "payment_digital": {"payment_gateway"}, "satusehat": {"satusehat"}, "pacs": {"pacs"}}
			for _, id := range mandatory[c.Code] {
				if !integrations[id] {
					return v, pInvalid("Dependensi integrasi kapabilitas tidak boleh dihilangkan.")
				}
			}
		}
	}
	if enabled == 0 {
		return v, pInvalid("Sekurangnya satu kapabilitas harus masuk scope pilot.")
	}
	seen = map[string]bool{}
	for i, id := range v.SOPDocumentIDs {
		id = strings.ToLower(id)
		if !uuid.MatchString(id) || seen[id] {
			return v, pInvalid("Referensi SOP tidak sah/duplikat.")
		}
		seen[id] = true
		v.SOPDocumentIDs[i] = id
	}
	v.ScopeHash = pScopeHash(v)
	return v, nil
}
func pScopeHash(v PilotRelease) string {
	return pHash(struct {
		Code, Name, UnitID, Purpose, TargetEnvironment string
		StartsAt, EndsAt                               time.Time
		Capabilities                                   []PilotCapability
		SOPDocumentIDs                                 []string
		SupportContact, RollbackPlan                   string
	}{v.Code, v.Name, v.UnitID, v.Purpose, v.TargetEnvironment, v.StartsAt, v.EndsAt, v.Capabilities, v.SOPDocumentIDs, v.SupportContact, v.RollbackPlan})
}
func (s *PilotService) runtime(ctx context.Context, tx *gorm.DB, facility string) (PilotRuntimeFacts, error) {
	if s.ports.RuntimeFacts == nil {
		return PilotRuntimeFacts{Environment: "unknown", Integrations: []PilotIntegrationFact{}}, nil
	}
	facts, e := s.ports.RuntimeFacts(ctx, tx, facility)
	if facts.Integrations == nil {
		facts.Integrations = []PilotIntegrationFact{}
	}
	return facts, e
}
func (s *PilotService) detail(ctx context.Context, tx *gorm.DB, facility, id string) (PilotDetail, error) {
	d := PilotDetail{Evidence: []PilotEvidence{}, Issues: []PilotIssue{}, History: []PilotHistory{}, SOPs: []PilotSOP{}}
	var e error
	d.Item, e = s.release(tx, facility, id, false)
	if e != nil {
		return d, e
	}
	if e = tx.Where("facility_id=? AND release_id=?", facility, id).Order("created_at,id").Limit(101).Find(&d.Evidence).Error; e != nil {
		return d, e
	}
	if len(d.Evidence) > 100 {
		return d, pConflict("Detail pilot melebihi batas100bukti; pecah scope/revisi.")
	}
	reviews := []PilotEvidenceReview{}
	if e = tx.Where("facility_id=? AND release_id=?", facility, id).Find(&reviews).Error; e != nil {
		return d, e
	}
	byEvidence := map[string]PilotEvidenceReview{}
	for _, v := range reviews {
		byEvidence[v.EvidenceID] = v
	}
	for i := range d.Evidence {
		if v, ok := byEvidence[d.Evidence[i].ID]; ok {
			d.Evidence[i].Review = &v
		}
	}
	if e = tx.Where("facility_id=? AND release_id=?", facility, id).Order("created_at,id").Limit(101).Find(&d.Issues).Error; e != nil {
		return d, e
	}
	if len(d.Issues) > 100 {
		return d, pConflict("Detail pilot melebihi batas100issue; pecah scope/revisi.")
	}
	resolutions := []PilotIssueResolution{}
	if e = tx.Where("facility_id=? AND release_id=?", facility, id).Find(&resolutions).Error; e != nil {
		return d, e
	}
	byIssue := map[string]PilotIssueResolution{}
	for _, v := range resolutions {
		byIssue[v.IssueID] = v
	}
	for i := range d.Issues {
		if v, ok := byIssue[d.Issues[i].ID]; ok {
			d.Issues[i].Resolution = &v
		}
	}
	if e = tx.Where("facility_id=? AND release_id=?", facility, id).Order("version,id").Limit(1001).Find(&d.History).Error; e != nil {
		return d, e
	}
	if len(d.History) > 1000 {
		return d, pConflict("Histori pilot melebihi batas baseline1000.")
	}
	var decision PilotDecision
	e = tx.Where("facility_id=? AND release_id=?", facility, id).Take(&decision).Error
	if e == nil {
		d.Decision = &decision
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return d, e
	}
	for _, sopID := range d.Item.SOPDocumentIDs {
		var doc Document
		e = tx.Where("id=? AND facility_id=? AND type='sop'", sopID, facility).Take(&doc).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			d.SOPs = append(d.SOPs, PilotSOP{ID: sopID, Status: "unavailable"})
		} else if e != nil {
			return d, e
		} else {
			d.SOPs = append(d.SOPs, PilotSOP{ID: doc.ID, Code: doc.Code, Title: doc.Title, Status: doc.Status, ContentHash: doc.ContentHash, Version: doc.Version})
		}
	}
	d.Runtime, e = s.runtime(ctx, tx, facility)
	if e != nil {
		return d, e
	}
	d.Readiness = s.readiness(d)
	if s.ports.ValidateUnit == nil || s.ports.ValidateUnit(ctx, tx, facility, d.Item.UnitID) != nil {
		d.Readiness.Blockers = append(d.Readiness.Blockers, "Unit pilot tidak lagi aktif/tersedia.")
		d.Readiness.Ready = false
		d.Readiness.Result = "not_ready"
	}
	return d, nil
}
func (s *PilotService) readiness(d PilotDetail) PilotReadiness {
	now := s.now()
	out := PilotReadiness{Result: "not_ready", Blockers: []string{}, Gates: []PilotGateState{}, CheckedAt: now}
	if !d.Runtime.Ready || d.Runtime.SchemaVersion != d.Runtime.RequiredSchemaVersion || d.Runtime.RequiredSchemaVersion <= 0 {
		out.Blockers = append(out.Blockers, "Runtime/schema belum siap pada versi yang diwajibkan.")
	}
	env := d.Runtime.Environment
	if env == "test" && d.Item.Purpose == "engineering_rehearsal" {
		env = "development"
	}
	if env != d.Item.TargetEnvironment {
		out.Blockers = append(out.Blockers, "Lingkungan runtime berbeda dari target paket.")
	}
	if d.Item.Purpose == "operational_pilot" && (d.Item.TargetEnvironment != "production" || d.Runtime.Environment != "production") {
		out.Blockers = append(out.Blockers, "Pilot operasional memerlukan runtime production yang sesuai.")
	}
	if !d.Item.EndsAt.After(now) {
		out.Blockers = append(out.Blockers, "Jendela pilot telah berakhir.")
	}
	if len(d.SOPs) == 0 {
		out.Blockers = append(out.Blockers, "SOP efektif belum ditautkan.")
	}
	for _, sop := range d.SOPs {
		if sop.Status != "active" || !pHashPattern.MatchString(sop.ContentHash) {
			out.Blockers = append(out.Blockers, "SOP belum aktif atau versi telah retired: "+sop.ID)
		}
	}
	for _, issue := range d.Issues {
		if issue.Resolution == nil && (issue.Severity == "blocker" || issue.Severity == "high" || issue.RiskClass != "general") {
			out.Blockers = append(out.Blockers, "Issue wajib diselesaikan: "+issue.ID)
		}
	}
	facts := map[string]PilotIntegrationFact{}
	for _, f := range d.Runtime.Integrations {
		facts[f.Code] = f
	}
	required := map[string]bool{}
	for _, c := range d.Item.Capabilities {
		if c.Status != "excluded" {
			for _, i := range c.RequiredIntegrations {
				required[i] = true
			}
		}
	}
	for _, i := range []string{"vclaim", "eklaim", "satusehat", "payment_gateway", "pacs"} {
		if required[i] {
			f := facts[i]
			if !f.Configured || !f.Verified {
				out.Blockers = append(out.Blockers, "Integrasi wajib belum diverifikasi: "+i)
			}
		}
	}
	for _, g := range pilotGates {
		state := PilotGateState{Code: g.Code, Name: g.Name, Status: "missing", RequiredOrigins: pOrigins(d.Item.Purpose, g)}
		for i := len(d.Evidence) - 1; i >= 0; i-- {
			v := d.Evidence[i]
			if v.GateCode == g.Code && v.ScopeHash == d.Item.ScopeHash && v.Review != nil && v.Review.Outcome == "accepted" && v.ExpiresAt.After(now) && !v.ObservedAt.After(now) && pContains(state.RequiredOrigins, v.Origin) {
				id := v.ID
				state.AcceptedEvidenceID = &id
				state.Status = "satisfied"
				break
			}
		}
		if state.Status != "satisfied" {
			out.Blockers = append(out.Blockers, "Bukti diterima terkini belum memenuhi gate: "+g.Code)
		}
		out.Gates = append(out.Gates, state)
	}
	if len(out.Blockers) == 0 {
		out.Ready = true
		out.Result = "ready_for_rehearsal"
		if d.Item.Purpose == "operational_pilot" {
			out.Result = "ready_for_operational_review"
		}
	}
	return out
}
func (s *PilotService) event(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v PilotRelease, action string, in PilotAction, request string) error {
	h := PilotHistory{ID: pID(), FacilityID: p.FacilityID, ReleaseID: v.ID, Action: action, Version: v.Version, ActorID: p.ID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedAt: s.now()}
	if e := tx.Create(&h).Error; e != nil {
		return e
	}
	if e := audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "governance.pilot." + action, ObjectType: "pilot_release", ObjectID: v.ID, Outcome: "success", RequestID: request}); e != nil {
		return e
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "governance.pilot." + action + ".v1", SourceKey: fmt.Sprintf("%s:%d", v.ID, v.Version), Payload: pJSON(map[string]any{"release_id": v.ID, "version": v.Version, "status": v.Status, "action": action})})
	return e
}
func (s *PilotService) bump(tx *gorm.DB, v *PilotRelease, changes map[string]any) error {
	changes["version"] = v.Version + 1
	changes["updated_at"] = s.now()
	if e := tx.Model(v).Updates(changes).Error; e != nil {
		return e
	}
	return tx.Where("id=? AND facility_id=?", v.ID, v.FacilityID).Take(v).Error
}
func (s *PilotService) mutate(ctx context.Context, p identityapi.Principal, action string, in PilotAction, payload any, request string, fn func(*gorm.DB) (any, error)) (json.RawMessage, error) {
	if !uuid.MatchString(in.IdempotencyKey) || !pText(in.Reason, 10, 2000) || !pText(in.EvidenceRef, 8, 500) {
		return nil, pInvalid("Key UUID, alasan minimum10 karakter dan referensi bukti minimum8 karakter wajib diisi.")
	}
	hash := pHash(struct {
		Action  string
		Payload any
	}{action, payload})
	var response json.RawMessage
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.authorize(ctx, tx, p); e != nil {
			return e
		}
		if e := s.lock(tx, p.FacilityID); e != nil {
			return e
		}
		var old pilotRequest
		e := tx.Where("facility_id=? AND actor_id=? AND idempotency_key=?", p.FacilityID, p.ID, strings.ToLower(in.IdempotencyKey)).Take(&old).Error
		if e == nil {
			if old.Action != action || old.PayloadHash != hash {
				return pConflict("Key idempotensi sudah dipakai untuk permintaan berbeda.")
			}
			response = old.Response
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		result, e := fn(tx)
		if e != nil {
			return e
		}
		response = pJSON(result)
		return tx.Create(&pilotRequest{FacilityID: p.FacilityID, ActorID: p.ID, IdempotencyKey: strings.ToLower(in.IdempotencyKey), Action: action, PayloadHash: hash, Response: response, CreatedAt: s.now()}).Error
	})
	return response, e
}
func (s *PilotService) changeRelease(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in PilotAction) (PilotRelease, error) {
	v, e := s.release(tx, p.FacilityID, id, true)
	if e != nil {
		return v, e
	}
	if in.Version != v.Version {
		return v, pConflict("Versi paket berubah; muat ulang sebelum memutuskan.")
	}
	if v.Status == "closed" {
		return v, pConflict("Paket telah ditutup; buat revisi untuk perubahan berikutnya.")
	}
	return v, nil
}
func pRequest(r *http.Request) string { return httpserver.RequestID(r.Context()) }
