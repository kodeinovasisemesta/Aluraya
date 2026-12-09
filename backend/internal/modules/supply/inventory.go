package supply

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

type ReserveInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	BatchID        string `json:"batch_id"`
	LocationID     string `json:"location_id"`
	BaseQuantity   string `json:"base_quantity"`
	SourceKey      string `json:"source_key"`
	Reason         string `json:"reason"`
}
type ReleaseInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
}

func (s *Service) Reserve(ctx context.Context, tx *gorm.DB, facility, actor string, in supplyapi.Command, requestID string) (supplyapi.Result, error) {
	return s.internal(ctx, tx, facility, actor, "reserve", in, requestID)
}
func (s *Service) Release(ctx context.Context, tx *gorm.DB, facility, actor string, in supplyapi.Command, requestID string) (supplyapi.Result, error) {
	return s.internal(ctx, tx, facility, actor, "release", in, requestID)
}
func (s *Service) Issue(ctx context.Context, tx *gorm.DB, facility, actor string, in supplyapi.Command, requestID string) (supplyapi.Result, error) {
	return s.internal(ctx, tx, facility, actor, "issue", in, requestID)
}
func (s *Service) Return(ctx context.Context, tx *gorm.DB, facility, actor string, in supplyapi.Command, requestID string) (supplyapi.Result, error) {
	return s.internal(ctx, tx, facility, actor, "return", in, requestID)
}
func (s *Service) internal(ctx context.Context, tx *gorm.DB, facility, actor, op string, in supplyapi.Command, requestID string) (supplyapi.Result, error) {
	if in.SourceDomain != "pharmacy.dispensing" && in.SourceDomain != "care.consumption" {
		return supplyapi.Result{}, forbidden("Domain sumber inventory tidak terdaftar.")
	}
	if e := s.lock(ctx, tx, facility, actor); e != nil {
		return supplyapi.Result{}, e
	}
	return s.apply(ctx, tx, identityapi.Principal{ID: actor, FacilityID: facility}, op, in, requestID)
}
func (s *Service) reservation(ctx context.Context, tx *gorm.DB, facility, resID string) (Reservation, error) {
	var r Reservation
	if !uuidRE.MatchString(resID) {
		return r, invalid("ID reservasi wajib valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, resID).Take(&r).Error
	return r, e
}
func (s *Service) apply(ctx context.Context, tx *gorm.DB, p identityapi.Principal, op string, in supplyapi.Command, requestID string) (supplyapi.Result, error) {
	in.BatchID = strings.ToLower(in.BatchID)
	in.LocationID = strings.ToLower(in.LocationID)
	in.ReservationID = strings.ToLower(in.ReservationID)
	in.IssueMovementID = strings.ToLower(in.IssueMovementID)
	var result supplyapi.Result
	if !realTx(tx) || !text(in.Reason, 10, 1000) {
		return result, invalid("Transaksi aktif dan alasan minimal10 karakter wajib diisi.")
	}
	var reservation Reservation
	var issue Movement
	var e error
	var resID *string
	if op == "release" || op == "issue" {
		reservation, e = s.reservation(ctx, tx, p.FacilityID, in.ReservationID)
		if e != nil {
			return result, e
		}
		if in.SourceDomain != reservation.SourceDomain {
			return result, forbidden("Reservasi dimiliki domain sumber lain.")
		}
		if (in.BatchID != "" && in.BatchID != reservation.BatchID) || (in.LocationID != "" && in.LocationID != reservation.LocationID) {
			return result, conflict("Reservasi tidak cocok dengan konteks stok.")
		}
		in.BatchID = reservation.BatchID
		in.LocationID = reservation.LocationID
		resID = &reservation.ID
	} else if op == "reserve" {
		var binding sourceBinding
		e = tx.Where("facility_id=? AND source_domain=? AND source_key=?", p.FacilityID, in.SourceDomain, in.SourceKey).Take(&binding).Error
		if e == nil && binding.ReservationID != nil {
			value := *binding.ReservationID
			resID = &value
		} else if e == nil {
			return result, conflict("Key sumber sudah terikat operasi stok lain.")
		} else if !errors.Is(e, gorm.ErrRecordNotFound) {
			return result, e
		} else {
			value := id()
			resID = &value
		}
	} else if op == "return" {
		if !uuidRE.MatchString(in.IssueMovementID) || !text(in.EvidenceRef, 3, 500) {
			return result, invalid("Retur wajib mereferensikan movement keluar dan bukti pemeriksaan.")
		}
		e = tx.Where("facility_id=? AND id=? AND kind='issue'", p.FacilityID, in.IssueMovementID).Take(&issue).Error
		if e != nil {
			return result, e
		}
		if issue.SourceDomain != in.SourceDomain {
			return result, forbidden("Sumber keluar dimiliki domain lain.")
		}
		if in.BatchID != "" && in.BatchID != issue.BatchID {
			return result, conflict("Retur tidak cocok dengan batch sumber keluar.")
		}
		in.BatchID = issue.BatchID
	} else {
		return result, invalid("Operasi inventory tidak valid.")
	}
	obj, replayed, e := s.source(ctx, tx, p.FacilityID, in.SourceDomain, in.SourceKey, in.SourceRevision, op, in.BatchID, in.LocationID, resID, in, func() (any, error) {
		b, i, e := s.batch(ctx, tx, p.FacilityID, in.BatchID)
		if e != nil {
			return nil, e
		}
		if _, e = s.location(ctx, tx, p.FacilityID, in.LocationID, op != "release"); e != nil {
			return nil, e
		}
		bal, e := s.balance(ctx, tx, p.FacilityID, b, in.LocationID)
		if e != nil {
			return nil, e
		}
		result = supplyapi.Result{BatchID: b.ID, LocationID: in.LocationID}
		switch op {
		case "reserve":
			qty, e := quantity(in.BaseQuantity, false)
			if e != nil {
				return nil, e
			}
			if !s.eligible(b, i) {
				return nil, conflict("Batch/item tidak layak tersedia.")
			}
			available, _ := bal.OnHand.Sub(bal.Reserved)
			if available.Cmp(qty) < 0 {
				return nil, conflict("Stok tersedia tidak cukup untuk reservasi.")
			}
			next, e := bal.Reserved.Add(qty)
			if e != nil {
				return nil, e
			}
			if e = s.saveBalance(ctx, tx, &bal, bal.OnHand, next); e != nil {
				return nil, e
			}
			reservation = Reservation{ID: *resID, FacilityID: p.FacilityID, BatchID: b.ID, LocationID: in.LocationID, BaseQuantity: qty, Status: "active", SourceDomain: in.SourceDomain, SourceKey: in.SourceKey, SourceRevision: in.SourceRevision, Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
			if e = tx.Create(&reservation).Error; e != nil {
				return nil, e
			}
			if e = s.history(ctx, tx, p, "reservation", reservation.ID, 1, "reservation_created", reservation, in.Reason, "", requestID); e != nil {
				return nil, e
			}
			result.ReservationID = reservation.ID
			result.Version = reservation.Version
		case "release", "issue":
			if e = version(reservation.Version, in.ExpectedVersion); e != nil {
				return nil, e
			}
			if reservation.Status != "active" {
				return nil, conflict("Reservasi sudah dilepas atau dikonsumsi.")
			}
			reserved, e := bal.Reserved.Sub(reservation.BaseQuantity)
			if e != nil {
				return nil, e
			}
			onHand := bal.OnHand
			if op == "issue" {
				qty, e := quantity(in.BaseQuantity, false)
				if e != nil {
					return nil, e
				}
				if qty.Cmp(reservation.BaseQuantity) != 0 || !text(in.EvidenceRef, 3, 500) {
					return nil, invalid("Keluar harus sama dengan seluruh reservasi dan mempunyai bukti sumber.")
				}
				if !s.eligible(b, i) {
					return nil, conflict("Reservasi diblokir karena batch/item tidak layak; lepaskan atau rekonsiliasi.")
				}
				onHand, e = onHand.Sub(qty)
				if e != nil {
					return nil, e
				}
				neg, _ := qty.Neg()
				m, e := s.movement(ctx, tx, p, b, in.LocationID, "issue", id(), in.SourceDomain, in.SourceKey, in.SourceRevision, neg, in.EvidenceRef, in.Reason, s.now(), nil, nil, "out", requestID)
				if e != nil {
					return nil, e
				}
				result.MovementID = m.ID
				reservation.Status = "consumed"
			} else {
				reservation.Status = "released"
			}
			if e = s.saveBalance(ctx, tx, &bal, onHand, reserved); e != nil {
				return nil, e
			}
			reservation.Version++
			reservation.UpdatedAt = s.now()
			if e = tx.Model(&Reservation{}).Where("id=? AND facility_id=?", reservation.ID, p.FacilityID).Updates(map[string]any{"status": reservation.Status, "version": reservation.Version, "updated_at": reservation.UpdatedAt}).Error; e != nil {
				return nil, e
			}
			if e = s.history(ctx, tx, p, "reservation", reservation.ID, reservation.Version, "reservation_"+reservation.Status, reservation, in.Reason, in.EvidenceRef, requestID); e != nil {
				return nil, e
			}
			result.ReservationID = reservation.ID
			result.Version = reservation.Version
		case "return":
			qty, e := quantity(in.BaseQuantity, false)
			if e != nil {
				return nil, e
			}
			var row struct{ Quantity decimal.Decimal }
			if e = tx.Raw(`SELECT COALESCE(sum(delta),0)::numeric(20,4) AS quantity FROM supply.movements WHERE facility_id=? AND issue_movement_id=? AND kind='return'`, p.FacilityID, issue.ID).Scan(&row).Error; e != nil {
				return nil, e
			}
			limit, _ := issue.Delta.Neg()
			total, e := row.Quantity.Add(qty)
			if e != nil || total.Cmp(limit) > 0 {
				return nil, conflict("Retur melebihi jumlah keluar sumber yang belum dikembalikan.")
			}
			next, e := bal.OnHand.Add(qty)
			if e != nil {
				return nil, e
			}
			if e = s.saveBalance(ctx, tx, &bal, next, bal.Reserved); e != nil {
				return nil, e
			}
			m, e := s.movement(ctx, tx, p, b, in.LocationID, "return", id(), in.SourceDomain, in.SourceKey, in.SourceRevision, qty, in.EvidenceRef, in.Reason, s.now(), nil, &issue.ID, "in", requestID)
			if e != nil {
				return nil, e
			}
			if b.Status != "recalled" {
				b.Status = "quarantine"
				b.StatusBy = p.ID
				b.Version++
				b.UpdatedAt = s.now()
				if e = tx.Model(&Batch{}).Where("facility_id=? AND id=?", p.FacilityID, b.ID).Updates(map[string]any{"status": b.Status, "status_by": b.StatusBy, "version": b.Version, "updated_at": b.UpdatedAt}).Error; e != nil {
					return nil, e
				}
				if e = s.history(ctx, tx, p, "batch", b.ID, b.Version, "return_quarantined", b, in.Reason, in.EvidenceRef, requestID); e != nil {
					return nil, e
				}
			}
			result.MovementID = m.ID
			result.Version = bal.Version
		}
		return result, nil
	})
	if e != nil {
		return result, e
	}
	if e = json.Unmarshal(jsonValue(obj), &result); e != nil {
		return result, e
	}
	result.Replayed = replayed
	if replayed {
		objectID := result.ReservationID
		if objectID == "" {
			objectID = result.MovementID
		}
		if e = s.audit(ctx, tx, p, "supply.source_replayed", "inventory_source", objectID, requestID); e != nil {
			return result, e
		}
	}
	return result, nil
}
