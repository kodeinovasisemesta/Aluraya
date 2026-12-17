package finance

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

type floorStockRow struct {
	MovementID   string     `json:"movement_id"`
	OccurredAt   time.Time  `json:"occurred_at"`
	ItemCode     string     `json:"item_code"`
	BaseUnit     string     `json:"base_unit"`
	LocationCode string     `json:"location_code"`
	BatchCode    string     `json:"batch_code"`
	Quantity     string     `json:"quantity"`
	Status       string     `json:"status"`
	Version      int64      `json:"version"`
	Decision     string     `json:"decision,omitempty"`
	EvidenceRef  string     `json:"evidence_ref,omitempty"`
	SubmittedAt  *time.Time `json:"submitted_at,omitempty"`
	Mine         bool       `json:"mine"`
	ReviewRef    string     `json:"review_ref,omitempty"`
	ReviewedAt   *time.Time `json:"reviewed_at,omitempty"`
	Correction   string     `json:"correction,omitempty"`
}

func stockWorklist(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	return tx.Table("finance.floor_stock_worklist").Select("*, COALESCE(submitted_by = ?,false) AS mine", p.ID).Where("facility_id=?", p.FacilityID)
}

func (s *Service) listFloorStock(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	q := stockWorklist(s.db.WithContext(r.Context()), p)
	switch status := r.URL.Query().Get("status"); status {
	case "", "open":
		q = q.Where("status <> 'approved'")
	case "billable":
		q = q.Where("status='approved' AND decision='billable'")
	case "pending", "submitted", "returned", "approved", "adjusted":
		q = q.Where("status=?", status)
	default:
		failure(w, invalid("Filter status stok unit tidak valid."))
		return
	}
	rows := []floorStockRow{}
	if err = q.Order("occurred_at, movement_id").Limit(limit + 1).Offset(offset).Scan(&rows).Error; err != nil {
		failure(w, err)
		return
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset, "has_more": more})
}

type floorStockInput struct {
	Version     *int64 `json:"version"`
	Quantity    string `json:"quantity"`
	Decision    string `json:"decision"`
	EvidenceRef string `json:"evidence_ref"`
	Correction  string `json:"correction"`
}

var stockEvidence = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_./-]{2,79}$`)

func (in floorStockInput) validate(action string) error {
	if in.Version == nil || *in.Version < 0 || in.Quantity == "" || !stockEvidence.MatchString(in.EvidenceRef) {
		return invalid("Versi, jumlah neto dan kode bukti dokumen wajib diisi.")
	}
	switch action {
	case "submit":
		if in.Correction == "" && (in.Decision == "billable" || in.Decision == "bundled" || in.Decision == "unit_expense") {
			return nil
		}
	case "approve":
		if in.Decision == "" && in.Correction == "" {
			return nil
		}
	case "return":
		if in.Decision == "" && (in.Correction == "evidence" || in.Correction == "decision" || in.Correction == "both") {
			return nil
		}
	}
	return invalid("Periksa klasifikasi atau alasan pengembalian.")
}

func (s *Service) floorStockAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		var in floorStockInput
		if !decode(w, r, &in) {
			return
		}
		if err := s.classifyFloorStock(r.Context(), p, strings.ToLower(r.PathValue("id")), action, in); err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, map[string]any{"version": *in.Version + 1})
	}
}

// Records a financial classification only. Billing must check for existing
// charges and payer coverage independently before acting on a billable item.
func (s *Service) classifyFloorStock(ctx context.Context, p identityapi.Principal, id, action string, in floorStockInput) error {
	permission := "finance.review"
	if action == "submit" {
		permission = "finance.write"
	}
	if !p.HasPermission("finance.read") || !p.HasPermission(permission) {
		return forbidden("Hak akses klasifikasi tidak tersedia.")
	}
	if !finUUID.MatchString(id) {
		return gorm.ErrRecordNotFound
	}
	if err := in.validate(action); err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := supplyapi.LockInventory(ctx, tx, p.FacilityID); err != nil {
			return err
		}
		if err := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); err != nil {
			return forbidden("Akun tidak aktif pada fasilitas ini.")
		}
		var row floorStockRow
		if err := stockWorklist(tx, p).Where("movement_id=?", id).Take(&row).Error; err != nil {
			return err
		}
		stale := conflict("Jumlah neto atau status sudah berubah. Muat ulang daftar stok unit.")
		if row.Version != *in.Version || row.Quantity != in.Quantity {
			return stale
		}
		var res *gorm.DB
		if action == "submit" {
			switch row.Status {
			case "pending":
				res = tx.Exec(`INSERT INTO finance.floor_stock_classifications
      (facility_id,movement_id,version,quantity,decision,status,evidence_ref,submitted_by,submitted_at)
      VALUES (?,?,1,?,?,'submitted',?,?,clock_timestamp())`, p.FacilityID, id, row.Quantity, in.Decision, in.EvidenceRef, p.ID)
			case "returned", "adjusted":
				res = tx.Exec(`UPDATE finance.floor_stock_classifications SET version=version+1,
      quantity=?,decision=?,status='submitted',evidence_ref=?,submitted_by=?,submitted_at=clock_timestamp(),
      reviewed_by=NULL,reviewed_at=NULL,review_ref=NULL,correction=NULL
      WHERE facility_id=? AND movement_id=? AND version=?`, row.Quantity, in.Decision, in.EvidenceRef, p.ID, p.FacilityID, id, row.Version)
			default:
				return stale
			}
		} else {
			if row.Status != "submitted" {
				return stale
			}
			if row.Mine {
				return forbidden("Penelaah harus berbeda dari pengusul klasifikasi.")
			}
			next := "approved"
			if action == "return" {
				next = "returned"
			}
			res = tx.Exec(`UPDATE finance.floor_stock_classifications SET version=version+1,status=?,
      reviewed_by=?,reviewed_at=clock_timestamp(),review_ref=?,correction=NULLIF(?,'')
      WHERE facility_id=? AND movement_id=? AND version=? AND status='submitted' AND submitted_by<>?`,
				next, p.ID, in.EvidenceRef, in.Correction, p.FacilityID, id, row.Version, p.ID)
		}
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return stale
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.floor_stock." + action, ObjectType: "finance_floor_stock", ObjectID: id, RequestID: httpserver.RequestID(ctx), Outcome: "success"})
	})
}
