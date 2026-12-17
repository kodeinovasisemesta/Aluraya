package diagnostics

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type AcceptInput struct {
	ContextInput
	IdempotencyKey string `json:"idempotency_key"`
	OrderID        string `json:"order_id"`
	ProfileID      string `json:"profile_id"`
}
type CaseInput struct {
	ContextInput
	IdempotencyKey string    `json:"idempotency_key"`
	Version        int64     `json:"version"`
	Reason         string    `json:"reason"`
	EvidenceRef    string    `json:"evidence_ref"`
	ScannedBarcode string    `json:"scanned_barcode"`
	PerformedAt    time.Time `json:"performed_at"`
}

func (s *Service) acceptCase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in AcceptInput, req string) (any, error) {
	o, source, e := s.order(ctx, tx, p.FacilityID, in.OrderID)
	if e != nil {
		return nil, e
	}
	snap, e := s.context(ctx, tx, p.FacilityID, o, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if o.Task.Status != "pending" {
		return nil, conflict("Order sudah ditangani atau dibatalkan.")
	}
	if !uuidRE.MatchString(in.ProfileID) {
		return nil, invalid("Profil aktif wajib dipilih.")
	}
	var profile Profile
	if e = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND status='active'", p.FacilityID, in.ProfileID).Take(&profile).Error; e != nil {
		return nil, e
	}
	if profile.Kind != o.Kind || !strings.EqualFold(profile.ExaminationCode, o.Code) {
		return nil, conflict("Profil tidak sesuai jenis/kode order.")
	}
	for _, ref := range []struct{ kind, code string }{{"examination", profile.ExaminationCode}, {"unit", profile.UnitID}, {"procedure", profile.ValidationActionCode}} {
		if s.ports.ResolveCatalog == nil {
			return nil, invalid("Referensi profil belum tersedia.")
		}
		if _, e = s.ports.ResolveCatalog(ctx, tx, p.FacilityID, ref.kind, ref.code, s.now()); e != nil {
			return nil, conflict("Referensi profil tidak lagi aktif.")
		}
	}
	id := newID()
	token := "D" + strings.ToUpper(strings.ReplaceAll(id, "-", ""))
	c := Case{ID: id, FacilityID: p.FacilityID, OrderID: o.ID, TaskID: o.Task.ID, TaskVersion: o.Task.Version, Kind: o.Kind, Accession: token, Barcode: token, ProfileID: profile.ID, ProfileSnapshot: raw(profile), OriginalPatientID: o.OriginalPatientID, CanonicalPatientID: snap.Canonical.ID, PatientSnapshot: raw(snap), OrderSnapshot: source, EncounterID: o.EncounterID, EncounterVersion: o.EncounterVersion, Status: "accepted", Version: 1, ChargeSnapshot: raw(map[string]any{}), CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = s.task(ctx, tx, p, &c, "accepted", req); e != nil {
		return nil, e
	}
	if e = tx.Create(&c).Error; e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "case", c.ID, c.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "case", c.ID, c.Version, "case_accepted", c, "", "", req)
	return map[string]any{"item": c}, e
}
func (s *Service) caseAction(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in CaseInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p.FacilityID, id, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if e = checkVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if e = verifyEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	now := s.now()
	switch action {
	case "cancel":
		if c.Status != "accepted" {
			return nil, conflict("Kasus yang sudah dimulai tidak dapat dibatalkan diam-diam.")
		}
		if e = s.task(ctx, tx, p, &c, "cancelled", req); e != nil {
			return nil, e
		}
		c.Status = "cancelled"
	case "resolve-mismatch":
		if !c.Blocked {
			return nil, conflict("Tidak ada mismatch aktif.")
		}
		if c.BlockedBy != nil && *c.BlockedBy == p.ID {
			return nil, forbidden("Verifikasi mismatch memerlukan reviewer berbeda.")
		}
		c.Blocked = false
		c.BlockedBy = nil
	case "start":
		if c.Status != "accepted" || c.Blocked {
			return nil, conflict("Kasus harus accepted dan tidak diblokir.")
		}
		if in.ScannedBarcode != c.Barcode {
			c.Blocked = true
			c.BlockedBy = &p.ID
			if e = s.saveCase(ctx, tx, &c); e != nil {
				return nil, e
			}
			if e = s.reference(ctx, tx, p, c, "case", c.ID, c.Version); e != nil {
				return nil, e
			}
			e = s.history(ctx, tx, p, &c.ID, "case", c.ID, c.Version, "scan_mismatch", c, in.Reason, in.EvidenceRef, req)
			return map[string]any{"item": c, "mismatch": true, "blocked": true}, e
		}
		if c.Kind == "lab" {
			if e = s.requireReceived(tx, c); e != nil {
				return nil, e
			}
		} else {
			var study Study
			if e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Take(&study).Error; e != nil {
				return nil, conflict("Jadwal studi belum tersedia.")
			}
			if e = study.checkEquipment(ctx, tx); e != nil {
				return nil, e
			}
			if study.EquipmentID != nil {
				now = s.now()
				if now.Before(study.StartsAt) || !now.Before(study.EndsAt) {
					return nil, conflict("Mulai pemeriksaan dalam slot alat yang disetujui atau jadwalkan ulang.")
				}
			}
		}
		if e = s.task(ctx, tx, p, &c, "started", req); e != nil {
			return nil, e
		}
		c.Status = "started"
		c.StartedAt = &now
	case "perform":
		if c.Status != "started" || c.Blocked || in.PerformedAt.IsZero() || in.PerformedAt.After(now) || c.StartedAt != nil && in.PerformedAt.Before(*c.StartedAt) {
			return nil, conflict("Kasus belum dimulai, diblokir atau waktu pelaksanaan tidak valid.")
		}
		if c.Kind == "lab" {
			if e = s.requireReceived(tx, c); e != nil {
				return nil, e
			}
		} else {
			var study Study
			if e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Take(&study).Error; e != nil {
				return nil, e
			}
			if study.Status == "scheduled" {
				return nil, conflict("Catat referensi studi manual atau downtime PACS eksplisit sebelum pelaksanaan dinyatakan lengkap.")
			}
		}
		c.Status = "performed"
		c.PerformedAt = &in.PerformedAt
	default:
		return nil, invalid("Aksi kasus tidak dikenal.")
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "case", c.ID, c.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "case", c.ID, c.Version, "case_"+action, c, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": c}, e
}
func (s *Service) requireReceived(tx *gorm.DB, c Case) error {
	var received, pending int64
	if e := tx.Model(&Specimen{}).Where("facility_id=? AND case_id=? AND status='received'", c.FacilityID, c.ID).Count(&received).Error; e != nil {
		return e
	}
	if e := tx.Model(&Specimen{}).Where("facility_id=? AND case_id=? AND status='collected'", c.FacilityID, c.ID).Count(&pending).Error; e != nil {
		return e
	}
	if received != 1 || pending != 0 {
		return conflict("Satu spesimen diterima yang tidak ditolak wajib tersedia.")
	}
	return nil
}
func notFound(e error) bool { return errors.Is(e, gorm.ErrRecordNotFound) }
