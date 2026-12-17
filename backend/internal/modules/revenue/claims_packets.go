package revenue

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ClaimPacketInput struct {
	ClaimActionInput
	CorrectionReason string `json:"correction_reason"`
}

func (s *ClaimsService) createPacket(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimPacketInput) (any, error) {
	c, b, e := s.boundCase(ctx, tx, p, id, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clMutable(c); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if c.LatestPacketID != nil {
		return nil, clConflict("Paket aktif sudah ada; mulai koreksi eksplisit sebelum membuat pengganti.")
	}
	var previous *string
	var old ClaimPacket
	e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Order("revision DESC").Take(&old).Error
	if e == nil {
		previous = &old.ID
		if !clText(in.CorrectionReason, 10, 2000) {
			return nil, clInvalid("Paket koreksi memerlukan alasan baru dengan histori tetap.")
		}
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	source, missing, e := s.source(ctx, tx, c, b)
	if e != nil {
		return nil, e
	}
	if len(missing) > 0 {
		return nil, clConflict("Berkas belum lengkap; periksa deficiencies sebelum membentuk paket.")
	}
	var revision int64
	if e = tx.Model(&ClaimPacket{}).Select("COALESCE(MAX(revision),0)+1").Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Scan(&revision).Error; e != nil {
		return nil, e
	}
	amount, e := clMoney(b.Invoice.PayerAmount, true)
	if e != nil {
		return nil, e
	}
	content := clRaw(map[string]any{"schema": "ALURAYA_MANUAL_CLAIM_PACKET_V1", "case_id": c.ID, "revision": revision, "previous_packet_id": previous, "correction_reason": in.CorrectionReason, "claimed_amount": amount, "source": source, "external_delivery_verified": false, "grouper_executed": false})
	v := ClaimPacket{ID: clID(), FacilityID: p.FacilityID, CaseID: c.ID, Revision: revision, PreviousPacketID: previous, SourceHash: clHash(source), Content: content, SHA256: clHash(json.RawMessage(content)), ClaimedAmount: amount, InvoiceContentHash: b.Invoice.ContentHash, Status: "draft", Version: 1, CreatedBy: p.ID, CorrectionReason: in.CorrectionReason, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	c.LatestPacketID = &v.ID
	c.InvoiceSnapshot = b.Invoice.Snapshot
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "packet", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_packet", v.ID, v.Version, "packet_created", v)
	return map[string]any{"item": v, "case": c}, e
}
func (s *ClaimsService) packet(ctx context.Context, tx *gorm.DB, fac, id string) (ClaimPacket, error) {
	var v ClaimPacket
	if !revUUID.MatchString(id) {
		return v, clInvalid("ID paket harus UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}

type ClaimPacketActionInput struct {
	ClaimActionInput
	VarianceConfirmed bool `json:"variance_confirmed"`
}

func (s *ClaimsService) packetAction(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in ClaimPacketActionInput) (any, error) {
	v, e := s.packet(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	c, b, e := s.boundCase(ctx, tx, p, v.CaseID, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if c.LatestPacketID == nil || *c.LatestPacketID != v.ID || (c.Status != "draft" && c.Status != "ready") {
		return nil, clConflict("Paket bukan revisi aktif yang dapat diajukan/ditinjau.")
	}
	source, missing, e := s.source(ctx, tx, c, b)
	if e != nil {
		return nil, e
	}
	if len(missing) > 0 || clHash(source) != v.SourceHash || clHash(v.Content) != v.SHA256 {
		return nil, clConflict("Konten sumber/kelengkapan berubah; mulai koreksi dan paket baru.")
	}
	switch action {
	case "submit":
		if v.Status != "draft" {
			return nil, clConflict("Paket sudah diajukan.")
		}
		v.Status = "submitted"
		c.Status = "ready"
	case "approve":
		if v.Status != "submitted" {
			return nil, clConflict("Paket belum diajukan.")
		}
		if v.CreatedBy == p.ID {
			return nil, clForbidden("Pembuat paket tidak dapat mereview sendiri.")
		}
		codings, e := s.activeCodings(ctx, tx, c)
		if e != nil {
			return nil, e
		}
		docs, e := s.activeDocuments(ctx, tx, c)
		if e != nil {
			return nil, e
		}
		g, e := s.latestGrouper(ctx, tx, c)
		if e != nil {
			return nil, e
		}
		for _, coding := range codings {
			if coding.CreatedBy == p.ID {
				return nil, clForbidden("Reviewer harus berbeda dari coder isi paket.")
			}
		}
		for _, d := range docs {
			if d.CreatedBy == p.ID {
				return nil, clForbidden("Reviewer harus berbeda dari pencatat bukti paket.")
			}
		}
		if g != nil {
			if g.CreatedBy == p.ID {
				return nil, clForbidden("Reviewer harus berbeda dari pencatat hasil grouper.")
			}
			if g.Amount != v.ClaimedAmount && !in.VarianceConfirmed {
				return nil, clInvalid("Selisih hasil grouper dan kewajiban penjamin invoice memerlukan konfirmasi reviewer eksplisit.")
			}
		}
		v.Status = "reviewed"
		v.ReviewedBy = &p.ID
		c.Status = "reviewed"
	default:
		return nil, clInvalid("Aksi paket tidak sah.")
	}
	v.Version++
	v.UpdatedAt = s.now()
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "packet", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_packet", v.ID, v.Version, "packet_"+action, v)
	return map[string]any{"item": v, "case": c}, e
}
func (s *ClaimsService) correction(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimActionInput) (any, error) {
	c, b, e := s.boundCase(ctx, tx, p, id, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if c.Status != "reviewed" && c.Status != "ready" && c.Status != "rejected" && c.Status != "accepted" && c.Status != "paid" && !(c.Status == "draft" && c.LatestPacketID != nil) {
		return nil, clConflict("Klaim pending/unknown/paid tidak boleh dibuka ulang tanpa hasil/rekonsiliasi sumber.")
	}
	if s.ports.LookupSettlement == nil {
		return nil, clInvalid("Owner settlement invoice wajib tersedia sebelum koreksi.")
	}
	settled, e := s.ports.LookupSettlement(ctx, tx, p.FacilityID, c.InvoiceID)
	if e != nil {
		return nil, e
	}
	amt, e := clMoney(settled.Amount, false)
	if e != nil {
		return nil, e
	}
	if c.Status == "paid" {
		if c.LatestPacketID == nil {
			return nil, clConflict("Bukti paket settlement tidak tersedia.")
		}
		packet, e := s.packet(ctx, tx, p.FacilityID, *c.LatestPacketID)
		if e != nil {
			return nil, e
		}
		if amt == c.AcceptedAmount && len(settled.ReceiptIDs) > 0 && packet.InvoiceContentHash == b.Invoice.ContentHash {
			return nil, clConflict("Klaim masih settled dan sumber belum berubah; koreksi tanpa bukti perubahan ditolak.")
		}
	} else if decimal.MustParse(amt).Sign() > 0 {
		return nil, clConflict("Sudah ada penerimaan penjamin; koreksi memerlukan rekonsiliasi finansial di Billing terlebih dahulu.")
	}
	c.Status = "draft"
	c.LatestPacketID = nil
	c.CurrentHandoffID = nil
	c.AcceptedAmount = "0.0000"
	c.SettlementSnapshot = clRaw(map[string]any{})
	c.InvoiceSnapshot = b.Invoice.Snapshot
	c.Reason = in.Reason
	c.EvidenceRef = in.EvidenceRef
	// A superseded draft is retained immutable. Creating its successor is allowed
	// only after this explicit correction; keep that decision as source evidence.
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "correction", c.ID, c.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_case", c.ID, c.Version, "correction_started", c)
	return map[string]any{"item": c}, e
}

type ClaimHandoffInput struct {
	ClaimActionInput
	ExternalReference string    `json:"external_reference"`
	Channel           string    `json:"channel"`
	SentAt            time.Time `json:"sent_at"`
}

func (in ClaimHandoffInput) validateTransport(profile ClaimProfile, created, now time.Time) error {
	if profile.ManualTransport != "manual_handoff" || (profile.PayerKind == "bpjs" && profile.EKlaimAdapter != "manual_handoff") {
		return clConflict("Jalur E-Klaim/manual belum diaktifkan pada profil; VClaim bukan pengganti jalur klaim.")
	}
	if !clText(in.ExternalReference, 3, 200) || (in.Channel != "manual_portal" && in.Channel != "manual_file") ||
		in.SentAt.IsZero() || in.SentAt.After(now) || in.SentAt.Before(created) {
		return clInvalid("Referensi/kanal dan waktu handoff aktual wajib sah.")
	}
	return nil
}

func (s *ClaimsService) handoff(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimHandoffInput) (any, error) {
	v, e := s.packet(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	c, b, e := s.boundCase(ctx, tx, p, v.CaseID, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if v.Status != "reviewed" || c.Status != "reviewed" || c.LatestPacketID == nil || *c.LatestPacketID != v.ID {
		return nil, clConflict("Handoff hanya untuk paket terbaru yang direview.")
	}
	profile, e := clProfileOf(c)
	if e != nil {
		return nil, e
	}
	if e = in.validateTransport(profile, v.CreatedAt, s.now()); e != nil {
		return nil, e
	}
	source, missing, e := s.source(ctx, tx, c, b)
	if e != nil {
		return nil, e
	}
	if len(missing) > 0 || clHash(source) != v.SourceHash {
		return nil, clConflict("Sumber paket berubah; koreksi sebelum handoff.")
	}
	var binding struct{ CaseID string }
	e = tx.Table("revenue.claim_external_bindings").Where("facility_id=? AND external_reference=?", p.FacilityID, in.ExternalReference).Take(&binding).Error
	if e == nil && binding.CaseID != c.ID {
		return nil, clConflict("Referensi eksternal sudah terikat kasus/invoice lain.")
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		if e = tx.Exec("INSERT INTO revenue.claim_external_bindings(facility_id,external_reference,case_id)VALUES(?,?,?)", p.FacilityID, in.ExternalReference, c.ID).Error; e != nil {
			return nil, e
		}
	} else if e != nil {
		return nil, e
	}
	var attempt int64
	if e = tx.Model(&ClaimHandoff{}).Select("COALESCE(MAX(attempt),0)+1").Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Scan(&attempt).Error; e != nil {
		return nil, e
	}
	h := ClaimHandoff{ID: clID(), FacilityID: p.FacilityID, CaseID: c.ID, PacketID: v.ID, Attempt: attempt, ExternalReference: in.ExternalReference, Channel: in.Channel, DeliveryStatus: "manual_handoff_recorded", Status: "pending", Version: 1, SentAt: in.SentAt, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&h).Error; e != nil {
		return nil, e
	}
	c.Status = "pending"
	c.CurrentHandoffID = &h.ID
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "handoff", h.ID, h.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_handoff", h.ID, h.Version, "handoff_recorded", h)
	return map[string]any{"item": h, "case": c, "external_delivery_verified": false}, e
}

type ClaimOutcomeInput struct {
	ClaimActionInput
	Outcome           string    `json:"outcome"`
	ExternalReference string    `json:"external_reference"`
	ResponseRef       string    `json:"response_ref"`
	ResponseSHA256    string    `json:"response_sha256"`
	Amount            string    `json:"amount"`
	OccurredAt        time.Time `json:"occurred_at"`
}

func (s *ClaimsService) handoffRow(ctx context.Context, tx *gorm.DB, fac, id string) (ClaimHandoff, error) {
	var h ClaimHandoff
	if !revUUID.MatchString(id) {
		return h, clInvalid("ID handoff harus UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&h).Error
	return h, e
}
func (s *ClaimsService) proposeOutcome(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimOutcomeInput) (any, error) {
	h, e := s.handoffRow(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	c, _, e := s.boundCase(ctx, tx, p, h.CaseID, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(h.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if c.CurrentHandoffID == nil || *c.CurrentHandoffID != h.ID || c.LatestPacketID == nil || *c.LatestPacketID != h.PacketID || c.Status == "paid" || c.Status == "draft" || c.Status == "reviewed" {
		return nil, clConflict("Hasil bukan untuk handoff aktif kasus ini.")
	}
	if in.Outcome != "pending" && in.Outcome != "unknown" && in.Outcome != "rejected" && in.Outcome != "accepted" {
		return nil, clInvalid("Pilih hasil pending/unknown/rejected/accepted; respons tidak boleh menandai uang paid.")
	}
	if in.ExternalReference != h.ExternalReference || !clText(in.ResponseRef, 3, 200) || !clSHA.MatchString(in.ResponseSHA256) || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now()) || in.OccurredAt.Before(h.SentAt) {
		return nil, clInvalid("Hasil perlu referensi/hash/waktu respons yang cocok handoff.")
	}
	amount := "0.0000"
	if in.Amount != "" {
		amount, e = clMoney(in.Amount, in.Outcome == "accepted")
		if e != nil {
			return nil, e
		}
	}
	if in.Outcome == "accepted" && decimal.MustParse(amount).Sign() == 0 {
		return nil, clInvalid("Accepted memerlukan nominal positif yang dikonfirmasi dari respons.")
	}
	packet, e := s.packet(ctx, tx, p.FacilityID, h.PacketID)
	if e != nil {
		return nil, e
	}
	if decimal.MustParse(amount).Cmp(decimal.MustParse(packet.ClaimedAmount)) > 0 || in.Outcome != "accepted" && decimal.MustParse(amount).Sign() > 0 {
		return nil, clInvalid("Nominal respons melampaui paket atau bukan hasil accepted.")
	}
	var pending int64
	if e = tx.Model(&ClaimOutcome{}).Where("facility_id=? AND handoff_id=? AND status='proposed'", p.FacilityID, h.ID).Count(&pending).Error; e != nil {
		return nil, e
	}
	if pending > 0 {
		return nil, clConflict("Masih ada hasil yang menunggu reviewer; selesaikan sebelum respons baru.")
	}
	v := ClaimOutcome{ID: clID(), FacilityID: p.FacilityID, CaseID: c.ID, HandoffID: h.ID, PacketID: h.PacketID, Outcome: in.Outcome, ExternalReference: in.ExternalReference, ResponseRef: in.ResponseRef, ResponseSHA256: in.ResponseSHA256, Amount: amount, Status: "proposed", Version: 1, OccurredAt: in.OccurredAt, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "outcome", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_outcome", v.ID, v.Version, "outcome_proposed", v)
	return map[string]any{"item": v, "case": c}, e
}
func (s *ClaimsService) approveOutcome(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimActionInput) (any, error) {
	var v ClaimOutcome
	if !revUUID.MatchString(id) {
		return nil, clInvalid("ID hasil wajib UUID.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		return nil, e
	}
	c, b, e := s.boundCase(ctx, tx, p, v.CaseID, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	h, e := s.handoffRow(ctx, tx, p.FacilityID, v.HandoffID)
	if e != nil {
		return nil, e
	}
	if v.Status != "proposed" || c.CurrentHandoffID == nil || *c.CurrentHandoffID != h.ID || c.LatestPacketID == nil || *c.LatestPacketID != v.PacketID || c.Status == "paid" || c.Status == "draft" {
		return nil, clConflict("Hasil tidak lagi aktif/menunggu approval.")
	}
	if v.CreatedBy == p.ID || h.CreatedBy == p.ID {
		return nil, clForbidden("Reviewer hasil harus berbeda dari pencatat respons dan pengirim handoff.")
	}
	packet, e := s.packet(ctx, tx, p.FacilityID, v.PacketID)
	if e != nil {
		return nil, e
	}
	// An evidence-backed external result remains a fact about the sent packet,
	// even if Billing has since credited it. Current settlement is checked
	// separately and never inferred from this response.
	_ = packet
	_ = b
	now := s.now()
	v.Status = "approved"
	v.ApprovedBy = &p.ID
	v.ApprovedAt = &now
	v.Version++
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	h.Status = v.Outcome
	h.Version++
	h.UpdatedAt = now
	if e = tx.Save(&h).Error; e != nil {
		return nil, e
	}
	c.Status = v.Outcome
	c.AcceptedAmount = v.Amount
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "outcome", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_outcome", v.ID, v.Version, "outcome_approved", v)
	return map[string]any{"item": v, "handoff": h, "case": c, "financial_settlement_created": false}, e
}
func (s *ClaimsService) reconcile(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimActionInput) (any, error) {
	c, b, e := s.boundCase(ctx, tx, p, id, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if (c.Status != "accepted" && c.Status != "paid") || c.LatestPacketID == nil || s.ports.LookupSettlement == nil {
		return nil, clConflict("Rekonsiliasi paid hanya dari hasil accepted dan owner penerimaan penjamin.")
	}
	v, e := s.packet(ctx, tx, p.FacilityID, *c.LatestPacketID)
	if e != nil {
		return nil, e
	}
	if v.InvoiceContentHash != b.Invoice.ContentHash {
		return nil, clConflict("Konten invoice berubah; rekonsiliasi perbedaan sebelum menyelesaikan klaim.")
	}
	settled, e := s.ports.LookupSettlement(ctx, tx, p.FacilityID, c.InvoiceID)
	if e != nil {
		return nil, e
	}
	amount, e := clMoney(settled.Amount, false)
	if e != nil {
		return nil, e
	}
	if amount != c.AcceptedAmount || len(settled.ReceiptIDs) == 0 {
		return nil, clConflict("Penerimaan penjamin bersih belum sama dengan nominal accepted; kuitansi pasien bukan settlement klaim.")
	}
	seen := map[string]bool{}
	for _, id := range settled.ReceiptIDs {
		if !revUUID.MatchString(id) || seen[id] {
			return nil, clConflict("Bukti kuitansi owner settlement tidak sah/duplikat.")
		}
		seen[id] = true
	}
	if c.Status == "paid" {
		view, e := s.decorateCase(ctx, tx, c, b)
		if e != nil {
			return nil, e
		}
		return map[string]any{"item": view, "settlement": settled, "already_reconciled": true}, nil
	}
	c.Status = "paid"
	c.SettlementSnapshot = clRaw(revenueapi.ClaimSettlementReference{Amount: amount, ReceiptIDs: settled.ReceiptIDs, Snapshot: settled.Snapshot})
	c.Reason = in.Reason
	c.EvidenceRef = in.EvidenceRef
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "settlement", c.ID, c.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_case", c.ID, c.Version, "settlement_reconciled", c)
	return map[string]any{"item": c, "settlement": settled}, e
}
