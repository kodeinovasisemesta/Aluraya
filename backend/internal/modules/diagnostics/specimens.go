package diagnostics

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type SpecimenInput struct {
	ContextInput
	IdempotencyKey string    `json:"idempotency_key"`
	Version        int64     `json:"version"`
	SpecimenType   string    `json:"specimen_type"`
	EvidenceRef    string    `json:"evidence_ref"`
	CollectedAt    time.Time `json:"collected_at"`
}
type SpecimenAction struct {
	ContextInput
	IdempotencyKey string    `json:"idempotency_key"`
	Version        int64     `json:"version"`
	ScannedBarcode string    `json:"scanned_barcode"`
	Reason         string    `json:"reason"`
	EvidenceRef    string    `json:"evidence_ref"`
	OccurredAt     time.Time `json:"occurred_at"`
}

func (s *Service) newSpecimen(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c *Case, specimenType, evidence string, at time.Time, replaces *string, req string) (Specimen, error) {
	v := Specimen{}
	if c.Kind != "lab" || (c.Status != "accepted" && c.Status != "started") || !text(specimenType, 1, 100) || !text(evidence, 3, 500) || at.IsZero() || at.After(s.now()) {
		return v, invalid("Kasus lab aktif, jenis, waktu dan bukti spesimen wajib valid.")
	}
	var n int64
	if e := tx.Model(&Specimen{}).Where("facility_id=? AND case_id=? AND status IN ('collected','received')", p.FacilityID, c.ID).Count(&n).Error; e != nil {
		return v, e
	}
	if n > 0 {
		return v, conflict("Spesimen aktif sudah ada; tolak dulu bila perlu recollect.")
	}
	id := newID()
	v = Specimen{ID: id, FacilityID: p.FacilityID, CaseID: c.ID, SpecimenType: specimenType, Barcode: "S" + strings.ToUpper(strings.ReplaceAll(id, "-", "")), Status: "collected", Version: 1, ReplacesID: replaces, EvidenceRef: evidence, CollectedAt: at, CreatedBy: p.ID, CreatedAt: s.now()}
	if e := tx.Create(&v).Error; e != nil {
		return v, e
	}
	if e := s.saveCase(ctx, tx, c); e != nil {
		return v, e
	}
	if e := s.reference(ctx, tx, p, *c, "specimen", v.ID, v.Version); e != nil {
		return v, e
	}
	e := s.history(ctx, tx, p, &c.ID, "specimen", v.ID, v.Version, "specimen_collected", v, "", evidence, req)
	return v, e
}
func (s *Service) collect(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in SpecimenInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p.FacilityID, id, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if e = checkVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if c.Blocked {
		return nil, conflict("Kasus diblokir mismatch; verifikasi dulu.")
	}
	var profile Profile
	if e = decode(c.ProfileSnapshot, &profile); e != nil {
		return nil, e
	}
	if in.SpecimenType != profile.SpecimenType {
		return nil, conflict("Jenis spesimen harus sama dengan profil order.")
	}
	v, e := s.newSpecimen(ctx, tx, p, &c, in.SpecimenType, in.EvidenceRef, in.CollectedAt, nil, req)
	return map[string]any{"item": v}, e
}
func (s *Service) specimenAction(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in SpecimenAction, req string) (any, error) {
	var v Specimen
	if !uuidRE.MatchString(id) {
		return nil, invalid("ID spesimen tidak valid.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		return nil, e
	}
	c, _, e := s.authorizeCase(ctx, tx, p.FacilityID, v.CaseID, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if e = checkVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if c.Status != "accepted" && c.Status != "started" {
		return nil, conflict("Spesimen hanya dapat diproses sebelum pemeriksaan selesai.")
	}
	if e = verifyEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if in.OccurredAt.IsZero() || in.OccurredAt.After(s.now()) || in.OccurredAt.Before(v.CollectedAt) {
		return nil, invalid("Waktu custody harus valid sesudah pengambilan.")
	}
	if action == "receive" {
		if v.Status != "collected" {
			return nil, conflict("Spesimen bukan collected.")
		}
		if in.ScannedBarcode != v.Barcode {
			c.Blocked = true
			c.BlockedBy = &p.ID
			v.Version++
			if e = tx.Save(&v).Error; e != nil {
				return nil, e
			}
			if e = s.saveCase(ctx, tx, &c); e != nil {
				return nil, e
			}
			if e = s.reference(ctx, tx, p, c, "specimen", v.ID, v.Version); e != nil {
				return nil, e
			}
			e = s.history(ctx, tx, p, &c.ID, "specimen", v.ID, v.Version, "scan_mismatch", v, in.Reason, in.EvidenceRef, req)
			return map[string]any{"item": v, "blocked": true, "mismatch": true}, e
		}
		if c.Blocked {
			return nil, conflict("Mismatch masih diblokir; scan benar tidak membersihkan bukti tanpa review.")
		}
		v.Status = "received"
		v.ReceivedAt = &in.OccurredAt
	} else if action == "reject" {
		if v.Status != "collected" && v.Status != "received" {
			return nil, conflict("Spesimen sudah terminal.")
		}
		v.Status = "rejected"
		v.RejectedAt = &in.OccurredAt
	} else {
		if v.Status != "rejected" {
			return nil, conflict("Recollect hanya sesudah penolakan.")
		}
		if c.Blocked && c.BlockedBy != nil && *c.BlockedBy == p.ID {
			return nil, forbidden("Recollect untuk mismatch perlu petugas verifikator berbeda.")
		}
		v.Status = "recollected"
		v.Version++
		if e = tx.Save(&v).Error; e != nil {
			return nil, e
		}
		if e = s.history(ctx, tx, p, &c.ID, "specimen", v.ID, v.Version, "specimen_recollected", v, in.Reason, in.EvidenceRef, req); e != nil {
			return nil, e
		}
		c.Blocked = false
		c.BlockedBy = nil
		replacement, e := s.newSpecimen(ctx, tx, p, &c, v.SpecimenType, in.EvidenceRef, in.OccurredAt, &v.ID, req)
		return map[string]any{"item": replacement, "replaced_specimen": v}, e
	}
	v.Version++
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "specimen", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "specimen", v.ID, v.Version, "specimen_"+action, v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v}, e
}
