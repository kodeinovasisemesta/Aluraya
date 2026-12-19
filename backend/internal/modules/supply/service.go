package supply

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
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

type Ports struct {
	ResolveDrug      func(context.Context, *gorm.DB, string, string, time.Time) (json.RawMessage, error)
	ResolveWarehouse func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ListReferences   func(context.Context, *gorm.DB, string, string, time.Time, int, int) ([]json.RawMessage, error)
}
type Service struct {
	db    *gorm.DB
	ports Ports
	now   func() time.Time
}

func New(db *gorm.DB, p Ports) *Service {
	return &Service{db: db, ports: p, now: func() time.Time { return time.Now().UTC() }}
}

type problem struct {
	Status        int
	Code, Message string
}

func (p *problem) Error() string { return p.Code }

// HTTPStatus and PublicMessage let owner modules that call Supply in-process
// (Care BHP use) explain a refused stock movement instead of failing with 500.
func (p *problem) HTTPStatus() int       { return p.Status }
func (p *problem) PublicMessage() string { return p.Message }
func invalid(m string) error             { return &problem{422, "INVALID_SUPPLY_DATA", m} }
func conflict(m string) error            { return &problem{409, "SUPPLY_CONFLICT", m} }
func forbidden(m string) error           { return &problem{403, "SUPPLY_FORBIDDEN", m} }

var uuidRE = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var codeRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)
var factorRE = regexp.MustCompile(`^[0-9]{1,14}(?:\.[0-9]{1,6})?$`)

func id() string {
	v, e := audit.NewID()
	if e != nil {
		panic("random identifier unavailable")
	}
	return v
}
func text(v string, min, max int) bool { return len(strings.TrimSpace(v)) >= min && len(v) <= max }
func jsonValue(v any) json.RawMessage  { b, _ := json.Marshal(v); return b }
func payloadHash(v any) string         { sum := sha256.Sum256(jsonValue(v)); return hex.EncodeToString(sum[:]) }
func realTx(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
func version(current, want int64) error {
	if want < 1 {
		return invalid("Versi wajib diisi.")
	}
	if current != want {
		return conflict("Data berubah; muat ulang dan tinjau kembali.")
	}
	return nil
}
func quantity(v string, zero bool) (decimal.Decimal, error) {
	d, e := decimal.Parse(v)
	if e != nil || d.Sign() < 0 || (!zero && d.IsZero()) {
		return d, invalid("Kuantitas harus string desimal unit dasar, positif, maksimum empat pecahan.")
	}
	return d, nil
}
func factor(v string) (string, error) {
	if !factorRE.MatchString(v) {
		return "", invalid("Faktor konversi harus string positif dengan maksimum enam pecahan.")
	}
	parts := strings.Split(v, ".")
	digits := strings.TrimLeft(strings.Join(parts, ""), "0")
	if digits == "" {
		return "", invalid("Faktor konversi harus positif.")
	}
	if len(parts) == 1 {
		return parts[0] + ".000000", nil
	}
	return parts[0] + "." + parts[1] + strings.Repeat("0", 6-len(parts[1])), nil
}
func day(t time.Time) string {
	return t.In(time.FixedZone("Asia/Jakarta", 7*60*60)).Format("2006-01-02")
}
func dateValid(v string) bool { _, e := time.Parse("2006-01-02", v); return e == nil && len(v) == 10 }
func (s *Service) lock(ctx context.Context, tx *gorm.DB, facility, actor string) error {
	if !realTx(tx) || !uuidRE.MatchString(facility) || !uuidRE.MatchString(actor) {
		return invalid("Transaksi SQL aktif dan actor/fasilitas sah wajib digunakan.")
	}
	if e := supplyapi.LockInventory(ctx, tx, facility); e != nil {
		return e
	}
	if e := identityapi.ValidateUser(ctx, tx, facility, actor); e != nil {
		return forbidden("Akun petugas tidak aktif pada fasilitas ini.")
	}
	return nil
}

type request struct {
	FacilityID  string
	ActorID     string
	Operation   string
	RequestKey  string
	PayloadHash string
	Result      json.RawMessage `gorm:"type:jsonb"`
	HTTPStatus  int
	CreatedAt   time.Time
}

func (request) TableName() string { return "supply.requests" }
func (s *Service) operation(ctx context.Context, p identityapi.Principal, op, key string, input any, fn func(*gorm.DB) (any, error)) (json.RawMessage, bool, error) {
	if !text(key, 8, 128) || strings.ContainsAny(key, "\r\n\x00") {
		return nil, false, invalid("Key idempotensi stabil 8–128 karakter wajib diisi.")
	}
	var result json.RawMessage
	replay := false
	hash := payloadHash(input)
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		var old request
		e := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, op, key).Take(&old).Error
		if e == nil {
			if old.PayloadHash != hash {
				return conflict("Key idempotensi sudah dipakai untuk payload berbeda.")
			}
			result = old.Result
			replay = true
			return s.audit(ctx, tx, p, "supply.replayed", "inventory_request", "", "")
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		obj, e := fn(tx)
		if e != nil {
			return e
		}
		result = jsonValue(obj)
		return tx.Create(&request{FacilityID: p.FacilityID, ActorID: p.ID, Operation: op, RequestKey: key, PayloadHash: hash, Result: result, HTTPStatus: 201, CreatedAt: s.now()}).Error
	})
	return result, replay, e
}
func (s *Service) audit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, obj, requestID string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: obj, Outcome: "success", RequestID: requestID})
}
func (s *Service) history(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, obj string, v int64, action string, value any, reason, evidence, requestID string) error {
	h := History{ID: id(), FacilityID: p.FacilityID, ObjectType: kind, ObjectID: obj, Version: v, Action: action, Snapshot: jsonValue(value), ActorID: p.ID, Reason: reason, EvidenceRef: evidence, OccurredAt: s.now()}
	if e := tx.WithContext(ctx).Create(&h).Error; e != nil {
		return e
	}
	if e := s.audit(ctx, tx, p, "supply."+action, kind, obj, requestID); e != nil {
		return e
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "supply." + action + ".v1", SourceKey: kind + ":" + obj + ":" + fmt.Sprint(v), Payload: jsonValue(map[string]any{"object_id": obj, "object_type": kind, "version": v, "action": action})})
	return e
}
func (s *Service) item(ctx context.Context, tx *gorm.DB, facility, itemID string) (Item, error) {
	var v Item
	if !uuidRE.MatchString(itemID) {
		return v, invalid("ID item tidak valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", facility, itemID).Take(&v).Error
	return v, e
}
func (s *Service) batch(ctx context.Context, tx *gorm.DB, facility, batchID string) (Batch, Item, error) {
	var b Batch
	var i Item
	if !uuidRE.MatchString(batchID) {
		return b, i, invalid("ID batch tidak valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, batchID).Take(&b).Error
	if e != nil {
		return b, i, e
	}
	i, e = s.item(ctx, tx, facility, b.ItemID)
	return b, i, e
}
func (s *Service) location(ctx context.Context, tx *gorm.DB, facility, locationID string, active bool) (Location, error) {
	var l Location
	if !uuidRE.MatchString(locationID) {
		return l, invalid("ID lokasi tidak valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", facility, locationID).Take(&l).Error
	if e != nil {
		return l, e
	}
	if active {
		if !l.Active || s.ports.ResolveWarehouse == nil {
			return l, conflict("Lokasi/gudang tidak aktif.")
		}
		if _, e = s.ports.ResolveWarehouse(ctx, tx, facility, l.WarehouseID); e != nil {
			return l, conflict("Gudang sumber tidak aktif pada fasilitas ini.")
		}
	}
	return l, e
}
func (s *Service) eligible(b Batch, i Item) bool {
	return i.Active && b.Status == "released" && (b.ExpiresOn == nil || *b.ExpiresOn >= day(s.now()))
}
func (s *Service) balance(ctx context.Context, tx *gorm.DB, facility string, b Batch, location string) (Balance, error) {
	var v Balance
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND batch_id=? AND location_id=?", facility, b.ID, location).Take(&v).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		v = Balance{ID: id(), FacilityID: facility, ItemID: b.ItemID, BatchID: b.ID, LocationID: location, OnHand: decimal.MustParse("0"), Reserved: decimal.MustParse("0"), Version: 1, UpdatedAt: s.now()}
		e = tx.Create(&v).Error
	}
	return v, e
}
func (s *Service) saveBalance(ctx context.Context, tx *gorm.DB, b *Balance, onHand, reserved decimal.Decimal) error {
	if onHand.Sign() < 0 || reserved.Sign() < 0 || reserved.Cmp(onHand) > 0 {
		return conflict("Stok tidak cukup atau saldo tersedia akan negatif.")
	}
	var item Item
	if e := tx.Where("facility_id=? AND id=?", b.FacilityID, b.ItemID).Take(&item).Error; e != nil {
		return e
	}
	if item.SerialTracked {
		if !onHand.IsInteger() || !reserved.IsInteger() {
			return invalid("Item serial hanya memakai unit utuh.")
		}
		var row struct{ Quantity decimal.Decimal }
		if e := tx.Raw(`SELECT COALESCE(sum(on_hand),0)::numeric(20,4) AS quantity FROM supply.balances WHERE facility_id=? AND batch_id=? AND id<>?`, b.FacilityID, b.BatchID, b.ID).Scan(&row).Error; e != nil {
			return e
		}
		sum, e := row.Quantity.Add(onHand)
		if e != nil {
			return e
		}
		if sum.Cmp(decimal.MustParse("1")) > 0 {
			return conflict("Satu nomor serial hanya boleh mempunyai satu unit fisik.")
		}
	}
	old := b.Version
	b.OnHand = onHand
	b.Reserved = reserved
	b.Version++
	b.UpdatedAt = s.now()
	r := tx.WithContext(ctx).Model(&Balance{}).Where("facility_id=? AND id=? AND version=?", b.FacilityID, b.ID, old).Updates(map[string]any{"on_hand": onHand, "reserved": reserved, "version": b.Version, "updated_at": b.UpdatedAt})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return conflict("Saldo stok berubah.")
	}
	return nil
}
func (s *Service) movement(ctx context.Context, tx *gorm.DB, p identityapi.Principal, b Batch, location, kind, group, domain, key string, revision int64, delta decimal.Decimal, evidence, reason string, occurred time.Time, cutoff *time.Time, issue *string, leg, requestID string) (Movement, error) {
	m := Movement{ID: id(), FacilityID: p.FacilityID, ItemID: b.ItemID, BatchID: b.ID, LocationID: location, Kind: kind, Delta: delta, GroupID: group, SourceDomain: domain, SourceKey: key, SourceRevision: revision, Leg: leg, IssueMovementID: issue, EvidenceRef: evidence, Reason: reason, OccurredAt: occurred, CutoffAt: cutoff, CreatedBy: p.ID, CreatedAt: s.now()}
	if e := tx.WithContext(ctx).Create(&m).Error; e != nil {
		return m, e
	}
	e := s.history(ctx, tx, p, "movement", m.ID, 1, "movement_recorded", m, reason, evidence, requestID)
	return m, e
}
