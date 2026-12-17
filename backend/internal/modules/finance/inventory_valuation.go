package finance

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

type InventoryCost struct {
	Version          int64      `json:"version"`
	Status           string     `json:"status"`
	Amount           string     `json:"amount,omitempty"`
	InventoryAccount string     `json:"inventory_account,omitempty"`
	OffsetAccount    string     `json:"offset_account,omitempty"`
	EvidenceRef      string     `json:"evidence_ref,omitempty"`
	ReviewRef        string     `json:"review_ref,omitempty"`
	SubmittedAt      *time.Time `json:"submitted_at,omitempty"`
	ReviewedAt       *time.Time `json:"reviewed_at,omitempty"`
}

type inventoryValuation struct {
	ReturnReference string `json:"return_reference,omitempty"`
	ReturnReceiptID string `json:"return_receipt_id,omitempty"`
	PoNumber        string `json:"po_number,omitempty"`
	ReceiptNumber   string `json:"receipt_number,omitempty"`
	SupplierName    string `json:"supplier_name,omitempty"`
	PurchaseAmount  string `json:"purchase_amount,omitempty"`
	UnitPrice       string `json:"unit_price,omitempty"`
	EffectiveAmount string `json:"effective_amount,omitempty"`
	InventoryCost   `gorm:"embedded"`
	CountID         string    `json:"count_id,omitempty"`
	DisposalID      string    `json:"disposal_id,omitempty"`
	DisposalNumber  string    `json:"disposal_number,omitempty"`
	CountExpected   string    `json:"count_expected,omitempty"`
	CountActual     string    `json:"count_actual,omitempty"`
	MovementID      string    `json:"movement_id"`
	ItemCode        string    `json:"item_code"`
	ItemName        string    `json:"item_name"`
	BaseUnit        string    `json:"base_unit"`
	BatchCode       string    `json:"batch_code"`
	LocationCode    string    `json:"location_code"`
	Kind            string    `json:"kind"`
	SourceDomain    string    `json:"source_domain"`
	Delta           string    `json:"delta"`
	OccurredAt      time.Time `json:"occurred_at"`
	OffsetDimension string    `json:"offset_dimension"`
	InventoryLocked bool      `json:"inventory_locked"`
	QuantityAfter   string    `json:"quantity_after,omitempty"`
	ValueAfter      string    `json:"value_after,omitempty"`
	Mine            bool      `json:"mine"`
	JournalStatus   string    `json:"journal_status,omitempty"`
	SettlementID    string    `json:"settlement_id,omitempty"`
	IssueMovementID string    `json:"issue_movement_id,omitempty"`
	BlockedReason   string    `json:"blocked_reason,omitempty"`
}

type inventorySummary struct {
	UnpostedCorrections  int64  `json:"unposted_corrections"`
	PostedInventoryValue string `json:"posted_inventory_value"`
	InventoryDifference  string `json:"inventory_difference"`
	UnpostedCount        int64  `json:"unposted_count"`
	BatchCount           int64  `json:"batch_count"`
	UnvaluedCount        int64  `json:"unvalued_count"`
	InventoryValue       string `json:"inventory_value"`
	NetCOGS              string `json:"net_cogs" gorm:"column:net_cogs"`
	UnitExpense          string `json:"unit_expense"`
}

func inventoryRows(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	return tx.Table("finance.inventory_valuation_worklist AS v").
		Select("v.*,sc.id AS count_id,sc.expected_quantity::text AS count_expected,sc.counted_quantity::text AS count_actual,ds.id AS disposal_id,ds.document_number AS disposal_number, rt.reference AS return_reference,rt.receipt_id AS return_receipt_id,po.po_number, po.receipt_number, po.supplier_name, po.amount AS purchase_amount, po.unit_price, coalesce(v.submitted_by=?,false) AS mine, s.id AS settlement_id, CASE WHEN e.id IS NOT NULL THEN 'posted' ELSE j.status END AS journal_status", p.ID).
		Joins("LEFT JOIN supply.counts sc ON sc.facility_id=v.facility_id AND sc.movement_id=v.movement_id AND sc.status='approved'").
		Joins("LEFT JOIN supply.disposals ds ON ds.facility_id=v.facility_id AND ds.movement_id=v.movement_id AND ds.status='approved'").
		Joins("LEFT JOIN supply.purchase_returns rt ON rt.facility_id=v.facility_id AND rt.movement_id=v.movement_id").
		Joins("LEFT JOIN supply.procurement_receipts po ON po.facility_id=v.facility_id AND po.receipt_id=v.movement_id").
		Joins("LEFT JOIN finance.settlement_intents s ON s.facility_id=v.facility_id AND s.source_id=v.movement_id AND s.kind='inventory_cost'").
		Joins("LEFT JOIN finance.journals j ON j.facility_id=s.facility_id AND j.source_id=s.id AND j.source_kind='settlement' AND j.status NOT IN ('withdrawn','cancelled')").
		Joins("LEFT JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.source_kind='settlement' AND e.source_id=s.id").
		Where("v.facility_id=?", p.FacilityID)
}

func inventoryAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.inventory_valuation." + action,
		ObjectType: "finance_inventory_valuation", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}

func (s *Service) listInventoryValuations(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	status := r.URL.Query().Get("status")
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(search) > 64 || strings.ContainsRune(search, 0) {
		failure(w, invalid("Cari kode barang atau batch dengan maksimal 64 karakter."))
		return
	}
	rows := []inventoryValuation{}
	summary := inventorySummary{InventoryValue: "0.0000", NetCOGS: "0.0000", UnitExpense: "0.0000", PostedInventoryValue: "0.0000", InventoryDifference: "0.0000"}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		q := inventoryRows(tx, p)
		if movement := r.URL.Query().Get("movement_id"); movement != "" {
			if !finUUID.MatchString(movement) || r.URL.Query().Get("receipt_id") != "" {
				return invalid("Pilih satu mutasi stok yang valid.")
			}
			q = q.Where("v.movement_id=?", movement)
		}
		if receipt := r.URL.Query().Get("receipt_id"); receipt != "" {
			if !finUUID.MatchString(receipt) {
				return invalid("ID penerimaan tidak valid.")
			}
			q = q.Where("(po.receipt_id=? OR rt.receipt_id=?)", receipt, receipt)
		}
		switch status {
		case "", "open":
			q = q.Where("v.status<>'approved'")
		case "pending", "submitted", "returned", "approved", "blocked":
			q = q.Where("v.status=?", status)
		case "corrections":
			q = q.Where("(sc.id IS NOT NULL OR ds.id IS NOT NULL) AND v.status<>'approved'")
		case "unposted":
			q = q.Where("v.status='approved' AND v.amount>0 AND e.id IS NULL")
		case "all":
		default:
			return invalid("Filter status valuasi tidak valid.")
		}
		if search != "" {
			q = q.Where("(strpos(lower(v.item_code),lower(?))>0 OR strpos(lower(v.batch_code),lower(?))>0 OR strpos(lower(po.po_number),lower(?))>0 OR strpos(lower(po.receipt_number),lower(?))>0 OR strpos(lower(rt.reference),lower(?))>0 OR strpos(lower(ds.document_number),lower(?))>0)", search, search, search, search, search, search)
		}
		if e := q.Order("v.position").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return e
		}
		if e := tx.Table("finance.inventory_valuation_summary").Where("facility_id=?", p.FacilityID).Scan(&summary).Error; e != nil {
			return e
		}
		return inventoryAudit(r, tx, p, "list", "")
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	respond(w, http.StatusOK, map[string]any{"items": rows, "has_more": more, "summary": summary, "limit": limit, "offset": offset})
}

func (s *Service) inventoryValuationHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	rows := []InventoryCost{}
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var found bool
		if e := tx.Raw("SELECT EXISTS(SELECT FROM finance.inventory_valuation_worklist WHERE facility_id=? AND movement_id=?)", p.FacilityID, id).Scan(&found).Error; e != nil {
			return e
		}
		if !found {
			return gorm.ErrRecordNotFound
		}
		if e := tx.Raw(`SELECT h.version,h.status,h.amount,ia.code AS inventory_account,oa.code AS offset_account,
     h.evidence_ref,h.review_ref,h.submitted_at,h.reviewed_at
   FROM finance.inventory_valuation_history h
   JOIN finance.accounts ia ON ia.facility_id=h.facility_id AND ia.id=h.inventory_account_id
   JOIN finance.accounts oa ON oa.facility_id=h.facility_id AND oa.id=h.offset_account_id
   WHERE h.facility_id=? AND h.movement_id=? ORDER BY h.version DESC`, p.FacilityID, id).Scan(&rows).Error; e != nil {
			return e
		}
		return inventoryAudit(r, tx, p, "history", id)
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"items": rows})
}

type valuationRequest struct {
	Version          *int64 `json:"version"`
	RequestKey       string `json:"request_key"`
	Amount           string `json:"amount"`
	InventoryAccount string `json:"inventory_account"`
	OffsetAccount    string `json:"offset_account"`
	EvidenceRef      string `json:"evidence_ref"`
	ReviewRef        string `json:"review_ref"`
}

func (in *valuationRequest) normalize(action string) error {
	if in.Version == nil || *in.Version < 0 || !finUUID.MatchString(in.RequestKey) {
		return invalid("Periksa versi dan kunci permintaan valuasi.")
	}
	in.RequestKey = strings.ToLower(in.RequestKey)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	in.ReviewRef = strings.TrimSpace(in.ReviewRef)
	if strings.ContainsAny(in.EvidenceRef+in.ReviewRef, "\x00\r\n") {
		return invalid("Gunakan referensi singkat dalam satu baris.")
	}
	if action != "submit" {
		if !journalText(in.ReviewRef, 10, 200) || in.EvidenceRef != "" || in.Amount != "" || in.InventoryAccount != "" || in.OffsetAccount != "" {
			return invalid("Pemeriksa hanya dapat mengisi referensi atau alasan sepanjang 10–200 karakter.")
		}
		return nil
	}
	in.InventoryAccount = strings.TrimSpace(in.InventoryAccount)
	in.OffsetAccount = strings.TrimSpace(in.OffsetAccount)
	if !accountCode.MatchString(in.InventoryAccount) || !accountCode.MatchString(in.OffsetAccount) || !journalText(in.EvidenceRef, 10, 200) || in.ReviewRef != "" {
		return invalid("Periksa kode akun dan referensi bukti sepanjang 10–200 karakter.")
	}
	value, err := decimal.Parse(strings.TrimSpace(in.Amount))
	if err != nil || value.Sign() < 0 {
		return invalid("Nilai perolehan harus berupa nominal nonnegatif dengan maksimal empat angka desimal.")
	}
	in.Amount = value.String()
	return nil
}

func (in valuationRequest) submit(tx *gorm.DB, p identityapi.Principal, row inventoryValuation, hash string) error {
	if row.Status != "pending" && row.Status != "returned" {
		return conflict("Selesaikan mutasi sebelumnya atau periksa status valuasi.")
	}
	if row.PurchaseAmount != "" && in.Amount != row.PurchaseAmount {
		return conflict("Nilai penerimaan harus sama dengan kuantitas diterima dikalikan harga PO.")
	}
	if strings.HasPrefix(row.Delta, "-") || row.Kind == "return" {
		if in.Amount != row.Amount {
			return conflict("Nilai otomatis harus sesuai dengan biaya stok atau pengeluaran asal.")
		}
	} else if in.Amount == "0.0000" {
		return invalid("Masukkan nilai perolehan total yang lebih besar dari nol.")
	}
	if (row.InventoryLocked && in.InventoryAccount != row.InventoryAccount) || (row.Kind == "return" && in.OffsetAccount != row.OffsetAccount) {
		return conflict("Gunakan akun persediaan batch dan akun pengeluaran asal.")
	}
	var accounts struct{ InventoryID, OffsetID string }
	q := tx.Raw(`SELECT ia.id AS inventory_id,oa.id AS offset_id FROM finance.accounts ia
    JOIN finance.accounts oa ON oa.facility_id=ia.facility_id AND oa.id<>ia.id
    WHERE ia.facility_id=? AND ia.code=? AND oa.code=? AND ia.status='active' AND oa.status='active'`,
		p.FacilityID, in.InventoryAccount, in.OffsetAccount).Scan(&accounts)
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return conflict("Pilih dua akun COA aktif yang berbeda di fasilitas ini.")
	}
	// A BEFORE trigger derives the balance from the immutable source and locks
	// both account rows. The client cannot choose the movement type or direction.
	if row.Version == 0 {
		return tx.Exec(`INSERT INTO finance.inventory_valuations
   (facility_id,movement_id,status,version,inventory_account_id,offset_account_id,amount,submitted_by,evidence_ref,request_key,request_hash)
   VALUES(?,?,'submitted',1,?,?,?,?,?,?,?)`, p.FacilityID, row.MovementID, accounts.InventoryID, accounts.OffsetID, in.Amount, p.ID, in.EvidenceRef, in.RequestKey, hash).Error
	}
	return valuationUpdated(tx.Exec(`UPDATE finance.inventory_valuations
   SET status='submitted',version=version+1,inventory_account_id=?,offset_account_id=?,amount=?,
       submitted_by=?,evidence_ref=?,reviewed_by=NULL,reviewed_at=NULL,review_ref=NULL,request_key=?,request_hash=?
   WHERE facility_id=? AND movement_id=? AND status='returned' AND version=?`,
		accounts.InventoryID, accounts.OffsetID, in.Amount, p.ID, in.EvidenceRef, in.RequestKey, hash, p.FacilityID, row.MovementID, row.Version))
}

func valuationUpdated(q *gorm.DB) error {
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return conflict("Versi valuasi telah berubah. Muat ulang daftar.")
	}
	return nil
}

func (in valuationRequest) review(tx *gorm.DB, p identityapi.Principal, row inventoryValuation, action, hash string) error {
	if row.Status != "submitted" {
		return conflict("Valuasi ini tidak sedang menunggu pemeriksaan.")
	}
	if row.Mine {
		return forbidden("Pemeriksa harus berbeda dari pengaju valuasi.")
	}
	status := "returned"
	if action == "approve" {
		status = "approved"
	}
	return valuationUpdated(tx.Exec(`UPDATE finance.inventory_valuations
 SET status=?,version=version+1,reviewed_by=?,review_ref=?,request_key=?,request_hash=?
 WHERE facility_id=? AND movement_id=? AND status='submitted' AND version=?`, status, p.ID, in.ReviewRef, in.RequestKey, hash, p.FacilityID, row.MovementID, row.Version))
}

func (s *Service) inventoryValuationAction(action string) http.HandlerFunc {
	permission := "finance.review"
	if action == "submit" {
		permission = "finance.write"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		if !p.HasPermission("finance.read") || !p.HasPermission(permission) || !p.MFAEnabled || !p.MFAAuthenticated {
			failure(w, forbidden("Valuasi memerlukan izin Finance dan autentikasi dua langkah."))
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		if !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		var in valuationRequest
		if !decode(w, r, &in) {
			return
		}
		if err := in.normalize(action); err != nil {
			failure(w, err)
			return
		}
		hash, err := digest([]any{action, id, in})
		if err != nil {
			failure(w, err)
			return
		}
		var result inventoryValuation
		replayed := false
		err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := supplyapi.LockInventory(r.Context(), tx, p.FacilityID); e != nil {
				return e
			}
			if e := p.BindVerifiedSession(tx); e != nil {
				return forbidden("Sesi Finance tidak terverifikasi.")
			}
			if e := tx.Exec("SELECT finance.authorize_transfer(?,?,?)", p.FacilityID, p.ID, permission).Error; e != nil {
				return e
			}
			var prior struct{ RequestHash string }
			request := tx.Table("finance.inventory_valuation_history").Select("request_hash").
				Where("facility_id=? AND coalesce(reviewed_by,submitted_by)=? AND request_key=?", p.FacilityID, p.ID, in.RequestKey).Limit(1).Find(&prior)
			if request.Error != nil {
				return request.Error
			}
			event := action
			replayed = request.RowsAffected == 1
			if replayed {
				if prior.RequestHash != hash {
					return conflict("Kunci permintaan telah dipakai untuk data yang berbeda.")
				}
				event += "_replay"
			} else {
				var row inventoryValuation
				if e := inventoryRows(tx, p).Where("v.movement_id=?", id).Take(&row).Error; e != nil {
					return e
				}
				if row.Version != *in.Version {
					return conflict("Versi valuasi telah berubah. Muat ulang daftar.")
				}
				if action == "submit" {
					if e := in.submit(tx, p, row, hash); e != nil {
						return e
					}
				} else if e := in.review(tx, p, row, action, hash); e != nil {
					return e
				}
			}
			if e := inventoryRows(tx, p).Where("v.movement_id=?", id).Take(&result).Error; e != nil {
				return e
			}
			return inventoryAudit(r, tx, p, event, id)
		})
		if err != nil {
			failure(w, commandError(err))
			return
		}
		respond(w, http.StatusOK, map[string]any{"item": result, "replayed": replayed})
	}
}
