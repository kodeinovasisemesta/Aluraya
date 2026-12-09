package mpi

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/mail"
	"regexp"
	"strings"
	"time"
)

type Service struct {
	ihs IHSProvider
	db  *gorm.DB
	now func() time.Time
}

func New(db *gorm.DB) *Service {
	return &Service{db: db, now: func() time.Time { return time.Now().UTC() }}
}

type mpiProblem struct {
	Status        int
	Code, Message string
}

func (e *mpiProblem) Error() string           { return e.Code }
func mpiInvalid(message string) error         { return &mpiProblem{422, "INVALID_MPI_DATA", message} }
func mpiConflict(message string) error        { return &mpiProblem{409, "MPI_CONFLICT", message} }
func mpiForbidden(code, message string) error { return &mpiProblem{403, code, message} }

var mpiUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var identifierSystem = regexp.MustCompile(`^[a-z][a-z0-9:./_-]{0,99}$`)
var nikPattern = regexp.MustCompile(`^[0-9]{16}$`)

func bounded(v string, min, max int) bool { return len(strings.TrimSpace(v)) >= min && len(v) <= max }
func normalizeValue(v string) string      { return strings.ToUpper(strings.Join(strings.Fields(v), " ")) }
func normalizedPhone(v string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, v)
}
func sourceValid(v string) bool {
	return v == "document_seen" || v == "patient_statement" || v == "referral_document" || v == "unknown"
}
func dateValid(v *string, now time.Time) bool {
	if v == nil {
		return true
	}
	d, e := time.Parse("2006-01-02", *v)
	return e == nil && *v <= now.In(time.FixedZone("Asia/Jakarta", 7*60*60)).Format("2006-01-02") && d.Year() >= 1800
}
func contactValid(phone, email, address string) bool {
	if len(phone) > 40 || len(email) > 254 || len(address) > 2000 {
		return false
	}
	if phone != "" && len(normalizedPhone(phone)) < 5 {
		return false
	}
	if email != "" {
		v, e := mail.ParseAddress(email)
		return e == nil && v.Address == email
	}
	return true
}
func normalizeInput(in *PatientInput, now time.Time) error {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(in.Email)
	in.Address = strings.TrimSpace(in.Address)
	in.EvidenceNote = strings.TrimSpace(in.EvidenceNote)
	if in.IdentityStatus == "" {
		in.IdentityStatus = "unverified"
	}
	if in.IdentityKind == "" {
		in.IdentityKind = "known"
	}
	if in.VerificationSource == "" {
		in.VerificationSource = "unknown"
	}
	if !bounded(in.Name, 2, 200) || !dateValid(in.BirthDate, now) || !contactValid(in.Phone, in.Email, in.Address) || !sourceValid(in.VerificationSource) || len(in.EvidenceNote) > 500 {
		return mpiInvalid("Nama, tanggal lahir, kontak atau provenance tidak valid.")
	}
	if in.Sex != "male" && in.Sex != "female" && in.Sex != "other" && in.Sex != "unknown" {
		return mpiInvalid("Jenis kelamin wajib dipilih.")
	}
	if in.IdentityStatus != "temporary" && in.IdentityStatus != "unverified" && in.IdentityStatus != "verified" {
		return mpiInvalid("Status identitas tidak valid.")
	}
	if in.IdentityKind != "known" && in.IdentityKind != "unknown" && in.IdentityKind != "infant" {
		return mpiInvalid("Jenis identitas tidak valid.")
	}
	if in.IdentityKind == "unknown" && in.IdentityStatus != "temporary" {
		return mpiInvalid("Identitas tidak dikenal harus berstatus sementara.")
	}
	if in.InfantOfPatientID != nil && (in.IdentityKind != "infant" || !mpiUUID.MatchString(*in.InfantOfPatientID)) {
		return mpiInvalid("Relasi ibu hanya untuk identitas bayi dan memakai UUID pasien.")
	}
	if in.IdentityStatus == "verified" && (in.VerificationSource == "unknown" || !bounded(in.EvidenceNote, 5, 500)) {
		return mpiInvalid("Identitas terverifikasi memerlukan sumber dan catatan bukti verifikasi.")
	}
	if len(in.Identifiers) > 20 || len(in.RelatedPeople) > 20 {
		return mpiInvalid("Maksimum 20 identifier dan 20 relasi.")
	}
	seen := map[string]bool{}
	for i := range in.Identifiers {
		r := &in.Identifiers[i]
		r.System = strings.ToLower(strings.TrimSpace(r.System))
		r.Value = strings.TrimSpace(r.Value)
		key := r.System + "\x00" + normalizeValue(r.Value)
		if !identifierSystem.MatchString(r.System) || !bounded(r.Value, 1, 160) || (r.System == "nik" && !nikPattern.MatchString(r.Value)) || seen[key] {
			return mpiInvalid("Identifier tidak valid, NIK bukan 16 digit, atau terdapat duplikat input.")
		}
		seen[key] = true
	}
	for i := range in.RelatedPeople {
		r := &in.RelatedPeople[i]
		r.Name = strings.TrimSpace(r.Name)
		r.Relationship = strings.TrimSpace(r.Relationship)
		if !bounded(r.Name, 2, 200) || !bounded(r.Relationship, 2, 80) || !bounded(r.EvidenceType, 2, 80) || !bounded(r.EvidenceReference, 2, 500) || !contactValid(r.Phone, r.Email, "") || (r.RelatedPatientID != nil && !mpiUUID.MatchString(*r.RelatedPatientID)) {
			return mpiInvalid("Relasi keluarga/wali memerlukan nama, hubungan, kontak dan bukti dasar yang valid.")
		}
		from := now
		if r.ValidFrom != nil {
			from = *r.ValidFrom
		}
		if from.IsZero() || (r.ValidUntil != nil && !r.ValidUntil.After(from)) {
			return mpiInvalid("Masa relasi tidak valid.")
		}
	}
	return nil
}
func (s *Service) loadPatient(ctx context.Context, tx *gorm.DB, facility, id string, forUpdate bool) (Patient, error) {
	var p Patient
	if !mpiUUID.MatchString(id) {
		return p, mpiInvalid("ID pasien harus UUID.")
	}
	q := tx.WithContext(ctx)
	if forUpdate {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Where("id=? AND facility_id=?", id, facility).Take(&p).Error; err != nil {
		return p, err
	}
	if p.BirthDate != nil && len(*p.BirthDate) > 10 {
		v := (*p.BirthDate)[:10]
		p.BirthDate = &v
	}
	p.Identifiers = []Identifier{}
	p.RelatedPeople = []RelatedPerson{}
	if err := tx.WithContext(ctx).Where("patient_id=? AND facility_id=? AND active=true", id, facility).Order("id").Find(&p.Identifiers).Error; err != nil {
		return p, err
	}
	if err := tx.WithContext(ctx).Where("patient_id=? AND facility_id=? AND active=true", id, facility).Order("id").Find(&p.RelatedPeople).Error; err != nil {
		return p, err
	}
	return p, nil
}
func (s *Service) resolveCanonical(ctx context.Context, tx *gorm.DB, facility, id string) (Patient, []string, error) {
	chain := []string{}
	seen := map[string]bool{}
	for range 32 {
		if seen[id] {
			return Patient{}, chain, mpiConflict("Siklus alias identitas memerlukan pemeriksaan rekam medis.")
		}
		seen[id] = true
		chain = append(chain, id)
		p, e := s.loadPatient(ctx, tx, facility, id, false)
		if e != nil {
			return p, chain, e
		}
		if p.Status == "active" && p.MergedInto == nil {
			return p, chain, nil
		}
		if p.MergedInto == nil {
			return p, chain, mpiConflict("Alias pasien tidak konsisten.")
		}
		id = *p.MergedInto
	}
	return Patient{}, chain, mpiConflict("Rantai alias terlalu panjang; tinjau riwayat merge.")
}
func (s *Service) appendSnapshot(ctx context.Context, tx *gorm.DB, p Patient, kind, reason, actor string) error {
	full, e := s.loadPatient(ctx, tx, p.FacilityID, p.ID, false)
	if e != nil {
		return e
	}
	payload, e := json.Marshal(full)
	if e != nil {
		return e
	}
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	return tx.WithContext(ctx).Create(&Snapshot{ID: id, FacilityID: p.FacilityID, PatientID: p.ID, Version: full.Version, Payload: payload, Kind: kind, Reason: reason, ActorID: actor, CreatedAt: s.now()}).Error
}
func (s *Service) writeAudit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, id, requestID string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, RequestID: requestID, Outcome: "success"})
}
func (s *Service) validateLinks(ctx context.Context, tx *gorm.DB, facility, self string, in PatientInput) error {
	refs := []*string{in.InfantOfPatientID}
	for _, r := range in.RelatedPeople {
		refs = append(refs, r.RelatedPatientID)
	}
	for _, id := range refs {
		if id == nil {
			continue
		}
		if *id == self {
			return mpiInvalid("Pasien tidak dapat direlasikan ke dirinya sendiri.")
		}
		p, _, e := s.resolveCanonical(ctx, tx, facility, *id)
		if e != nil {
			return mpiInvalid("Pasien relasi tidak tersedia pada fasilitas ini.")
		}
		if p.ID == self {
			return mpiInvalid("Relasi tidak dapat menunjuk alias diri sendiri.")
		}
	}
	return nil
}
func (s *Service) replaceIdentifiers(ctx context.Context, tx *gorm.DB, p Patient, rows []IdentifierInput, actor string) error {
	old := map[string]Identifier{}
	for _, r := range p.Identifiers {
		old[r.System+"\x00"+r.NormalizedValue] = r
	}
	now := s.now()
	keep := map[string]bool{}
	for _, r := range rows {
		key := r.System + "\x00" + normalizeValue(r.Value)
		keep[key] = true
		if _, ok := old[key]; ok {
			continue
		}
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		v := Identifier{ID: id, FacilityID: p.FacilityID, PatientID: p.ID, System: r.System, Value: r.Value, NormalizedValue: normalizeValue(r.Value), Active: true, CreatedBy: actor, CreatedAt: now}
		if e = tx.WithContext(ctx).Create(&v).Error; e != nil {
			return e
		}
	}
	for key, r := range old {
		if !keep[key] {
			if e := tx.Model(&Identifier{}).Where("id=? AND facility_id=?", r.ID, p.FacilityID).Updates(map[string]any{"active": false, "retired_at": now}).Error; e != nil {
				return e
			}
		}
	}
	return nil
}
func (s *Service) replaceRelated(ctx context.Context, tx *gorm.DB, p Patient, rows []RelatedInput, actor string) error {
	now := s.now()
	if err := tx.WithContext(ctx).Model(&RelatedPerson{}).Where("patient_id=? AND facility_id=? AND active=true", p.ID, p.FacilityID).Updates(map[string]any{"active": false, "retired_at": now}).Error; err != nil {
		return err
	}
	for _, r := range rows {
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		from := now
		if r.ValidFrom != nil {
			from = *r.ValidFrom
		}
		v := RelatedPerson{ID: id, FacilityID: p.FacilityID, PatientID: p.ID, Name: r.Name, Relationship: r.Relationship, RelatedPatientID: r.RelatedPatientID, Phone: r.Phone, Email: r.Email, EvidenceType: r.EvidenceType, EvidenceReference: r.EvidenceReference, ValidFrom: from, ValidUntil: r.ValidUntil, Active: true, CreatedBy: actor, CreatedAt: now}
		if e = tx.Create(&v).Error; e != nil {
			return e
		}
	}
	return nil
}
func demographics(p *Patient, in PatientInput, actor string, now time.Time) {
	p.Name = in.Name
	p.BirthDate = in.BirthDate
	p.Sex = in.Sex
	p.IdentityStatus = in.IdentityStatus
	p.IdentityKind = in.IdentityKind
	p.InfantOfPatientID = in.InfantOfPatientID
	p.Phone = in.Phone
	p.Email = in.Email
	p.Address = in.Address
	p.VerificationSource = in.VerificationSource
	p.EvidenceNote = in.EvidenceNote
	p.VerifiedBy = nil
	p.VerifiedAt = nil
	if in.IdentityStatus == "verified" {
		p.VerifiedBy = &actor
		p.VerifiedAt = &now
	}
	p.UpdatedBy = actor
	p.UpdatedAt = now
}
func hash(value []byte) string { sum := sha256.Sum256(value); return hex.EncodeToString(sum[:]) }
func (s *Service) create(ctx context.Context, p identityapi.Principal, in PatientInput, key, requestID string) (Patient, bool, error) {
	var result Patient
	replayed := false
	now := s.now()
	if e := normalizeInput(&in, now); e != nil {
		return result, false, e
	}
	if key != "" && (!bounded(key, 8, 128) || strings.ContainsAny(key, "\r\n\x00")) {
		return result, false, mpiInvalid("Idempotency-Key tidak valid.")
	}
	body, _ := json.Marshal(in)
	payloadHash, keyHash := hash(body), hash([]byte(key))
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if key != "" {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "mpi-registration:"+p.FacilityID+":"+keyHash).Error; e != nil {
				return e
			}
			var prior registration
			e := tx.Where("facility_id=? AND key_hash=?", p.FacilityID, keyHash).Take(&prior).Error
			if e == nil {
				if prior.PayloadHash != payloadHash {
					return mpiConflict("Idempotency-Key sudah digunakan untuk isi registrasi berbeda.")
				}
				replayed = true
				if e = json.Unmarshal(prior.Response, &result); e != nil {
					return e
				}
				return s.writeAudit(ctx, tx, p, "mpi.registration.replayed", "patient", prior.PatientID, requestID)
			}
			if !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
		}
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		if e = s.validateLinks(ctx, tx, p.FacilityID, id, in); e != nil {
			return e
		}
		var n int64
		if e = tx.Raw("INSERT INTO mpi.mrn_counters(facility_id,next_value) VALUES(?,1) ON CONFLICT(facility_id) DO UPDATE SET next_value=mpi.mrn_counters.next_value+1 RETURNING next_value", p.FacilityID).Scan(&n).Error; e != nil {
			return e
		}
		patient := Patient{ID: id, FacilityID: p.FacilityID, MRN: fmt.Sprintf("AR-%010d", n), Status: "active", Version: 1, CreatedBy: p.ID, CreatedAt: now}
		demographics(&patient, in, p.ID, now)
		if e = tx.Create(&patient).Error; e != nil {
			return e
		}
		if e = s.replaceIdentifiers(ctx, tx, patient, in.Identifiers, p.ID); e != nil {
			return e
		}
		if e = s.replaceRelated(ctx, tx, patient, in.RelatedPeople, p.ID); e != nil {
			return e
		}
		result, e = s.loadPatient(ctx, tx, p.FacilityID, id, false)
		if e != nil {
			return e
		}
		if e = s.appendSnapshot(ctx, tx, result, "registration", "Registrasi identitas pasien", p.ID); e != nil {
			return e
		}
		if e = s.writeAudit(ctx, tx, p, "mpi.patient.created", "patient", id, requestID); e != nil {
			return e
		}
		if key != "" {
			rid, e := audit.NewID()
			if e != nil {
				return e
			}
			response, e := json.Marshal(result)
			if e != nil {
				return e
			}
			if e = tx.Create(&registration{ID: rid, FacilityID: p.FacilityID, KeyHash: keyHash, PayloadHash: payloadHash, PatientID: id, Response: response, CreatedAt: now}).Error; e != nil {
				return e
			}
		}
		return nil
	})
	return result, replayed, err
}
