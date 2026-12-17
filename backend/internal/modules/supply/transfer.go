package supply

import (
	"context"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type TransferInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	BatchID        string `json:"batch_id"`
	FromLocationID string `json:"from_location_id"`
	ToLocationID   string `json:"to_location_id"`
	BaseQuantity   string `json:"base_quantity"`
	SourceKey      string `json:"source_key"`
	EvidenceRef    string `json:"evidence_ref"`
	Reason         string `json:"reason"`
}

type transferAction struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	EvidenceRef    string `json:"evidence_ref"`
	Reason         string `json:"reason"`
}

type transferRow struct {
	ID                  string          `json:"id"`
	BatchID             string          `json:"batch_id"`
	ItemID              string          `json:"item_id"`
	FromLocationID      string          `json:"from_location_id"`
	ToLocationID        string          `json:"to_location_id"`
	BaseQuantity        decimal.Decimal `json:"base_quantity"`
	SourceKey           string          `json:"source_key"`
	Status              string          `json:"status"`
	Version             int64           `json:"version"`
	RequestedBy         string          `json:"requested_by"`
	CreatedAt           time.Time       `json:"created_at"`
	DispatchedBy        string          `json:"dispatched_by,omitempty"`
	DispatchedAt        *time.Time      `json:"dispatched_at,omitempty"`
	ClosedBy            string          `json:"closed_by,omitempty"`
	ClosedAt            *time.Time      `json:"closed_at,omitempty"`
	UpdatedAt           time.Time       `json:"updated_at"`
	ItemCode            string          `json:"item_code"`
	ItemName            string          `json:"item_name"`
	BaseUnit            string          `json:"base_unit"`
	BatchCode           string          `json:"batch_code"`
	SerialNumber        string          `json:"serial_number"`
	FromCode            string          `json:"from_code"`
	ToCode              string          `json:"to_code"`
	Reason              string          `json:"reason"`
	EvidenceRef         string          `json:"evidence_ref"`
	DispatchReason      string          `json:"dispatch_reason,omitempty"`
	DispatchEvidenceRef string          `json:"dispatch_evidence_ref,omitempty"`
	CloseReason         string          `json:"close_reason,omitempty"`
	CloseEvidenceRef    string          `json:"close_evidence_ref,omitempty"`
	OutMovementID       string          `json:"out_movement_id,omitempty"`
	InMovementID        string          `json:"in_movement_id,omitempty"`
	BlockedReason       string          `json:"blocked_reason"`
	CanDispatch         bool            `json:"can_dispatch" gorm:"-"`
	CanReject           bool            `json:"can_reject" gorm:"-"`
	CanReceive          bool            `json:"can_receive" gorm:"-"`
	CanReturn           bool            `json:"can_return" gorm:"-"`
}

func (r *transferRow) permissions(p identityapi.Principal) {
	r.CanReject = r.Status == "requested" && r.RequestedBy != p.ID && p.HasPermission("supply.review")
	r.CanDispatch = r.CanReject && r.BlockedReason == ""
	r.CanReturn = r.Status == "in_transit" && r.DispatchedBy != p.ID && p.HasPermission("supply.write")
	r.CanReceive = r.CanReturn && r.BlockedReason == ""
}

func transferList(tx *gorm.DB, p identityapi.Principal, r *http.Request, limit, offset int) ([]transferRow, error) {
	q := tx.Table("supply.transfer_register").Where("facility_id=?", p.FacilityID)
	args := r.URL.Query()
	for _, k := range []string{"id", "batch_id", "item_id", "location_id"} {
		if v := args.Get(k); v != "" {
			if !uuidRE.MatchString(v) {
				return nil, invalid("Referensi transfer tidak valid.")
			}
			if k == "location_id" {
				q = q.Where("(from_location_id=? OR to_location_id=?)", v, v)
			} else {
				q = q.Where(k+"=?", v)
			}
		}
	}
	switch status := args.Get("status"); status {
	case "", "all":
	case "requested", "in_transit", "rejected", "received", "returned":
		q = q.Where("status=?", status)
	default:
		return nil, invalid("Status transfer tidak dikenal.")
	}
	if search := strings.TrimSpace(args.Get("q")); search != "" {
		if len(search) > 128 || strings.ContainsRune(search, 0) {
			return nil, invalid("Pencarian transfer tidak valid.")
		}
		q = q.Where("strpos(lower(concat_ws(' ',source_key,item_code,item_name,batch_code,serial_number,from_code,to_code)),lower(?))>0", search)
	}
	rows := []transferRow{}
	if err := q.Order("updated_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].permissions(p)
	}
	return rows, nil
}

func transferDetail(tx *gorm.DB, p identityapi.Principal, obj string) (transferRow, error) {
	var row transferRow
	err := tx.Table("supply.transfer_register").Where("facility_id=? AND id=?", p.FacilityID, obj).Take(&row).Error
	row.permissions(p)
	return row, err
}

func (s *Service) recordTransfer(ctx context.Context, tx *gorm.DB, p identityapi.Principal, obj, action, reason, evidence, requestID string) (any, error) {
	row, err := transferDetail(tx, p, obj)
	if err != nil {
		return nil, err
	}
	if err = s.history(ctx, tx, p, "transfer", obj, row.Version, "transfer_"+action, row, reason, evidence, requestID); err != nil {
		return nil, err
	}
	return map[string]any{"item": row}, nil
}

// Validate source availability at request and again under the same inventory
// lock at dispatch. A request alone neither reserves stock nor moves it.
func (s *Service) transfer(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in TransferInput, requestID string) (any, error) {
	in.BatchID = strings.ToLower(in.BatchID)
	in.FromLocationID = strings.ToLower(in.FromLocationID)
	in.ToLocationID = strings.ToLower(in.ToLocationID)
	in.SourceKey = strings.TrimSpace(in.SourceKey)
	qty, err := quantity(in.BaseQuantity, false)
	if err != nil {
		return nil, err
	}
	if in.FromLocationID == in.ToLocationID || !text(in.SourceKey, 3, 128) || strings.ContainsAny(in.SourceKey, "\r\n\x00") || !text(in.EvidenceRef, 3, 500) || !text(in.Reason, 10, 1000) {
		return nil, invalid("Isi nomor permintaan, lokasi berbeda, bukti dan alasan transfer.")
	}
	b, i, err := s.batch(ctx, tx, p.FacilityID, in.BatchID)
	if err != nil {
		return nil, err
	}
	if !s.eligible(b, i) {
		return nil, conflict("Batch tidak layak untuk transfer.")
	}
	if i.SerialTracked && qty.Cmp(decimal.MustParse("1")) != 0 {
		return nil, invalid("Satu nomor seri hanya dapat ditransfer satu unit.")
	}
	for _, location := range []string{in.FromLocationID, in.ToLocationID} {
		if _, err = s.location(ctx, tx, p.FacilityID, location, true); err != nil {
			return nil, err
		}
	}
	bal, err := s.balance(ctx, tx, p.FacilityID, b, in.FromLocationID)
	if err != nil {
		return nil, err
	}
	available, _ := bal.OnHand.Sub(bal.Reserved)
	if available.Cmp(qty) < 0 {
		return nil, conflict("Stok bebas di lokasi asal tidak mencukupi.")
	}

	// Source references used by the pre-transit workflow cannot be reused.
	var legacy bool
	if err = tx.Raw(`SELECT EXISTS(SELECT FROM supply.source_bindings WHERE facility_id=?
       AND source_domain='supply.transfer' AND lower(btrim(source_key))=lower(?))`, p.FacilityID, in.SourceKey).Scan(&legacy).Error; err != nil {
		return nil, err
	}
	if legacy {
		return nil, conflict("Nomor permintaan telah dipakai pada transfer sebelumnya.")
	}
	obj := id()
	err = tx.Exec(`INSERT INTO supply.transfer_requests
        (id,facility_id,batch_id,from_location_id,to_location_id,base_quantity,source_key,reason,evidence_ref,requested_by)
        VALUES (?,?,?,?,?,?,?,?,?,?)`, obj, p.FacilityID, b.ID, in.FromLocationID, in.ToLocationID, qty, in.SourceKey, in.Reason, in.EvidenceRef, p.ID).Error
	if err != nil {
		return nil, err
	}
	return s.recordTransfer(ctx, tx, p, obj, "request", in.Reason, in.EvidenceRef, requestID)
}

func (s *Service) transferAction(ctx context.Context, tx *gorm.DB, p identityapi.Principal, obj, action string, in transferAction, requestID string) (any, error) {
	if !uuidRE.MatchString(obj) || !text(in.EvidenceRef, 3, 500) || !text(in.Reason, 10, 1000) {
		return nil, invalid("Periksa transfer, bukti dan alasan tindakan.")
	}
	row, err := transferDetail(tx, p, obj)
	if err != nil {
		return nil, err
	}
	if err = version(row.Version, in.Version); err != nil {
		return nil, err
	}
	switch action {
	case "dispatch", "reject":
		if row.Status != "requested" {
			return nil, conflict("Hanya permintaan baru yang dapat dikirim atau ditolak.")
		}
		if !row.CanReject {
			return nil, forbidden("Pengirim atau pemeriksa harus berbeda dari peminta.")
		}
	case "receive", "return":
		if row.Status != "in_transit" {
			return nil, conflict("Hanya barang dalam perjalanan yang dapat diterima atau dikembalikan.")
		}
		if !row.CanReturn {
			return nil, forbidden("Penerima harus berbeda dari pengirim.")
		}
	default:
		return nil, invalid("Tindakan transfer tidak dikenal.")
	}

	var movementID *string
	if action != "reject" {
		if action != "return" && row.BlockedReason != "" {
			return nil, conflict(row.BlockedReason)
		}
		m, err := s.transferMovement(ctx, tx, p, row, action, in, requestID)
		if err != nil {
			return nil, err
		}
		movementID = &m.ID
	}
	err = tx.Exec(`INSERT INTO supply.transfer_actions
        (transfer_id,facility_id,version,action,actor_id,reason,evidence_ref,movement_id)
        VALUES (?,?,?,?,?,?,?,?)`, obj, p.FacilityID, row.Version+1, action, p.ID, in.Reason, in.EvidenceRef, movementID).Error
	if err != nil {
		return nil, err
	}
	return s.recordTransfer(ctx, tx, p, obj, action, in.Reason, in.EvidenceRef, requestID)
}

func (s *Service) transferMovement(ctx context.Context, tx *gorm.DB, p identityapi.Principal, row transferRow, action string, in transferAction, requestID string) (Movement, error) {
	b, i, err := s.batch(ctx, tx, p.FacilityID, row.BatchID)
	if err != nil {
		return Movement{}, err
	}
	if action != "return" {
		if !s.eligible(b, i) {
			return Movement{}, conflict("Batch tidak layak untuk transfer.")
		}
		if _, err = s.location(ctx, tx, p.FacilityID, row.ToLocationID, true); err != nil {
			return Movement{}, err
		}
	}
	kind, location, delta := "transfer_in", row.ToLocationID, row.BaseQuantity
	if action != "receive" {
		// Returning custody to the original blocked location must not silently
		// release a quarantined, expired or recalled batch.
		location = row.FromLocationID
		if _, err = s.location(ctx, tx, p.FacilityID, location, action == "dispatch"); err != nil {
			return Movement{}, err
		}
	}
	if action == "dispatch" {
		kind = "transfer_out"
		delta, _ = delta.Neg()
	}
	bal, err := s.balance(ctx, tx, p.FacilityID, b, location)
	if err != nil {
		return Movement{}, err
	}
	after, err := bal.OnHand.Add(delta)
	if err != nil {
		return Movement{}, invalid("Kuantitas transfer melebihi batas saldo.")
	}
	if err = s.saveBalance(ctx, tx, &bal, after, bal.Reserved); err != nil {
		return Movement{}, err
	}
	return s.movement(ctx, tx, p, b, location, kind, row.ID, "supply.transfer", row.SourceKey, row.Version+1,
		delta, in.EvidenceRef, in.Reason, s.now(), nil, nil, action, requestID)
}
