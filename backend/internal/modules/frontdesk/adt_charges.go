package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"strings"
	"time"
)

func adtBillableQuantity(mode string, start, end time.Time) (string, error) {
	if start.IsZero() || !end.After(start) {
		return "", fdInvalid("Segmen kamar aktual harus mempunyai awal dan akhir sah.")
	}
	elapsed := end.Sub(start)
	if elapsed <= 0 {
		return "", fdInvalid("Durasi di luar rentang perhitungan.")
	}
	unit := time.Hour
	if mode == "elapsed_24h_ceiling" {
		unit = 24 * time.Hour
	} else if mode != "per_hour_ceiling" {
		return "", fdInvalid("Kebijakan kuantitas kamar belum didukung.")
	}
	count := int64(elapsed / unit)
	if elapsed%unit != 0 {
		count++
	}
	return fmt.Sprintf("%d.0000", count), nil
}
func (s *ADTService) createPolicy(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ADTPolicyInput, req string) (any, error) {
	if !fdCode.MatchString(in.Code) || !fdText(in.Name, 3, 200) || in.Mode != "per_hour_ceiling" && in.Mode != "elapsed_24h_ceiling" {
		return nil, fdInvalid("Kode/nama dan kebijakan unit tagih kamar wajib sah.")
	}
	v := ADTRoomPolicy{ID: wfID(), FacilityID: p.FacilityID, Code: in.Code, Name: in.Name, Mode: in.Mode, Status: "draft", Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e := tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e := s.record(ctx, tx, p, "policy", v.ID, v.Version, "room_policy_created", v, in.ADTAction, req)
	return map[string]any{"item": v}, e
}
func (s *ADTService) decidePolicy(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in ADTAction, req string) (any, error) {
	v, e := s.policy(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	updates := map[string]any{}
	if action == "submit" && v.Status == "draft" {
		updates["status"] = "submitted"
		updates["submitted_by"] = p.ID
	} else if action == "approve" && v.Status == "submitted" {
		if p.ID == v.CreatedBy || v.SubmittedBy == nil || p.ID == *v.SubmittedBy {
			return nil, fdForbidden("Kebijakan kamar memerlukan reviewer berbeda dari pembuat/submitter.")
		}
		updates["status"] = "active"
		updates["reviewed_by"] = p.ID
	} else {
		return nil, fdConflict("Tahap review kebijakan kamar tidak sah.")
	}
	if e = s.save(tx, &ADTRoomPolicy{}, v.ID, updates); e != nil {
		return nil, e
	}
	v, e = s.policy(tx, p.FacilityID, v.ID)
	if e != nil {
		return nil, e
	}
	e = s.record(ctx, tx, p, "policy", v.ID, v.Version, "room_policy_"+action, v, in, req)
	return map[string]any{"item": v}, e
}
func (s *ADTService) chargeRoom(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTChargeInput, req string) (any, error) {
	v, e := s.allocation(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if v.EpisodeID != ep.ID {
		return nil, fdConflict("Segmen kamar berbeda episode.")
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if v.Status != "closed" || v.OccupiedAt == nil || v.ExitedAt == nil || v.ChargeID != nil {
		return nil, fdConflict("Charge hanya dari segmen aktual yang sudah ditutup dan belum dibebankan.")
	}
	if !fdUUID.MatchString(in.TariffID) || in.ContractID != nil && !fdUUID.MatchString(*in.ContractID) || in.GuarantorID != nil && !fdUUID.MatchString(*in.GuarantorID) {
		return nil, fdInvalid("Tarif/kontrak/penjamin wajib memakai ID owner yang sah.")
	}
	coverage, _, e := encounterCoverage(ctx, tx, p.FacilityID, ep.ID)
	if e != nil {
		return nil, e
	}
	if !coverage.Priced() {
		return nil, fdConflict("Lengkapi cara bayar episode sebelum membebankan biaya kamar.")
	}
	if (in.ContractID != nil && !strings.EqualFold(*in.ContractID, valueOrEmpty(coverage.ContractID))) ||
		(in.GuarantorID != nil && !strings.EqualFold(*in.GuarantorID, valueOrEmpty(coverage.GuarantorID))) {
		return nil, fdConflict("Penjamin atau kontrak berbeda dari bukti episode.")
	}
	in.ContractID, in.GuarantorID = coverage.ContractID, coverage.GuarantorID
	policy, e := s.policy(tx, p.FacilityID, in.PolicyID)
	if e != nil {
		return nil, e
	}
	if policy.Status != "active" {
		return nil, fdConflict("Kebijakan kamar belum disetujui.")
	}
	qty, e := adtBillableQuantity(policy.Mode, *v.OccupiedAt, *v.ExitedAt)
	if e != nil {
		return nil, e
	}
	if s.ports.CaptureRoom == nil {
		return nil, fdConflict("Adapter charge/Finance kamar belum dikonfigurasi.")
	}
	source := aJSON(map[string]any{"allocation": v, "policy": policy, "quantity": qty, "quantity_policy": "CEIL_ELAPSED_OCCUPIED_INTERVAL_V1"})
	proof, e := s.ports.CaptureRoom(ctx, tx, p.FacilityID, p.ID, frontdeskapi.ADTRoomChargeInput{StayID: v.ID, EpisodeID: v.EpisodeID, PatientID: v.OriginalPatientID, RoomCode: v.RoomCode, ServiceClassID: v.ServiceClassID, PolicyID: policy.ID, Quantity: qty, TariffID: in.TariffID, ContractID: in.ContractID, GuarantorID: in.GuarantorID, OccupiedAt: *v.OccupiedAt, ExitedAt: *v.ExitedAt, OccurredAt: *v.OccupiedAt, SourceSnapshot: source, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, req)
	if e != nil {
		return nil, e
	}
	var result struct {
		ChargeID string `json:"charge_id"`
	}
	if json.Unmarshal(proof, &result) != nil || !fdUUID.MatchString(result.ChargeID) {
		return nil, fdConflict("Bukti charge kamar owner tidak lengkap.")
	}
	if e = s.save(tx, &ADTAllocation{}, v.ID, map[string]any{"charge_id": result.ChargeID, "charge_quantity": qty, "charge_snapshot": proof}); e != nil {
		return nil, e
	}
	v, e = s.allocation(tx, p.FacilityID, v.ID)
	if e != nil {
		return nil, e
	}
	if e = s.usePatient(ctx, tx, p, ep, "room-charge:"+v.ID); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "allocation", v.ID, v.Version, "room_charged", v, in.ADTAction, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v, "quantity": qty, "finance": proof}, nil
}

// LookupRoomBillingSource proves a performed closed stay and its once-only
// Revenue binding. It does not infer occupancy from an admission request.
func (s *ADTService) LookupRoomBillingSource(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if !aTx(tx) || !fdUUID.MatchString(id) {
		return nil, fdInvalid("Pembacaan sumber kamar memerlukan transaksi dan ID sah.")
	}
	var v ADTAllocation
	if e := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, id).Take(&v).Error; e != nil {
		return nil, e
	}
	if v.Status != "closed" || v.OccupiedAt == nil || v.ExitedAt == nil || v.ChargeID == nil || v.ChargeQuantity == nil {
		return nil, fdConflict("Segmen kamar belum selesai dan belum terikat charge.")
	}
	return aJSON(map[string]any{"id": v.ID, "encounter_id": v.EpisodeID, "original_patient_id": v.OriginalPatientID, "status": "released", "charge_id": *v.ChargeID, "code": v.RoomCode, "quantity": *v.ChargeQuantity, "occurred_at": *v.OccupiedAt, "version": v.Version}), nil
}
func (s *ADTService) HasActivePlacement(ctx context.Context, tx *gorm.DB, facility, episode string) (bool, error) {
	if !aTx(tx) || !fdUUID.MatchString(episode) {
		return false, fdInvalid("Guard penempatan memerlukan transaksi dan episode sah.")
	}
	var n int64
	e := tx.WithContext(ctx).Model(&ADTAllocation{}).Where("facility_id=? AND episode_id=? AND (status='occupied' OR status='reserved' AND claim_end_at>?)", facility, episode, s.now()).Count(&n).Error
	return n > 0, e
}
func (s *ADTService) LookupCurrentAllocation(ctx context.Context, tx *gorm.DB, facility, episode string) (json.RawMessage, error) {
	if !aTx(tx) {
		return nil, fdInvalid("Pembacaan lokasi Care memerlukan transaksi owner.")
	}
	var v ADTAllocation
	if e := tx.WithContext(ctx).Where("facility_id=? AND episode_id=? AND status='occupied'", facility, episode).Take(&v).Error; e != nil {
		return nil, e
	}
	return aJSON(v), nil
}
