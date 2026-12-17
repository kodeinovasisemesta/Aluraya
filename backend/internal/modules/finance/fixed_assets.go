package finance

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type assetDocument struct {
	ID                 string     `json:"id"`
	AssetID            string     `json:"asset_id,omitempty"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	Kind               string     `json:"kind"`
	Status             string     `json:"status"`
	Version            int64      `json:"version"`
	Cost               string     `json:"cost"`
	Residual           string     `json:"residual"`
	Amount             string     `json:"amount"`
	AccountingDate     string     `json:"accounting_date"`
	LifeMonths         int        `json:"life_months"`
	Installment        int        `json:"installment"`
	AssetAccount       string     `json:"asset_account"`
	OpeningAccount     string     `json:"opening_account"`
	ExpenseAccount     string     `json:"expense_account"`
	AccumulatedAccount string     `json:"accumulated_account"`
	EvidenceRef        string     `json:"evidence_ref"`
	ReviewRef          string     `json:"review_ref,omitempty"`
	Mine               bool       `json:"mine"`
	CreatedAt          time.Time  `json:"created_at"`
	ReviewedAt         *time.Time `json:"reviewed_at,omitempty"`
	SettlementID       string     `json:"settlement_id,omitempty"`
	JournalStatus      string     `json:"journal_status,omitempty"`
	PostedCount        int        `json:"posted_count"`
	PostedAmount       string     `json:"posted_amount,omitempty"`
	BookValue          string     `json:"book_value,omitempty"`
	NextDue            string     `json:"next_due,omitempty"`
	NextAmount         string     `json:"next_amount,omitempty"`
	Due                bool       `json:"due"`
}

type assetSubmission struct {
	RequestKey     string `json:"request_key"`
	Kind           string `json:"kind"`
	EvidenceRef    string `json:"evidence_ref"`
	AccountingDate string `json:"accounting_date"`

	Code               string `json:"code"`
	Name               string `json:"name"`
	Cost               string `json:"cost"`
	Residual           string `json:"residual"`
	LifeMonths         int    `json:"life_months"`
	AssetAccount       string `json:"asset_account"`
	OpeningAccount     string `json:"opening_account"`
	ExpenseAccount     string `json:"expense_account"`
	AccumulatedAccount string `json:"accumulated_account"`

	AssetID string `json:"asset_id"`
	Amount  string `json:"amount"`
}

type assetReview struct {
	RequestKey string `json:"request_key"`
	Version    int64  `json:"version"`
	ReviewRef  string `json:"review_ref"`
}

func (in *assetSubmission) normalize(now time.Time) error {
	in.RequestKey = strings.ToLower(in.RequestKey)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	if !finUUID.MatchString(in.RequestKey) || !supplierText(in.EvidenceRef, 10, 200) {
		return invalid("Periksa kunci permintaan dan referensi bukti 10–200 karakter.")
	}
	if _, err := parseCivilDate(in.AccountingDate); err != nil || in.AccountingDate > now.In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly) {
		return invalid("Gunakan tanggal akuntansi yang valid dan tidak melewati hari ini.")
	}
	switch in.Kind {
	case "asset_opening":
		in.Code = strings.TrimSpace(in.Code)
		in.Name = strings.TrimSpace(in.Name)
		if !accountCode.MatchString(in.Code) || !supplierText(in.Name, 2, 150) || in.AssetID != "" || in.Amount != "" || in.LifeMonths < 1 || in.LifeMonths > 600 {
			return invalid("Periksa kode, nama dan masa manfaat aset 1–600 bulan.")
		}
		cost, err := decimal.Parse(strings.TrimSpace(in.Cost))
		residual, err2 := decimal.Parse(strings.TrimSpace(in.Residual))
		if err != nil || err2 != nil || residual.Sign() < 0 || cost.Cmp(residual) <= 0 {
			return invalid("Nilai sisa harus nol atau positif dan lebih kecil dari saldo awal aset.")
		}
		basis, _ := cost.Sub(residual)
		minimum, _ := decimal.MustParse("0.0001").Mul(decimal.MustParse(strconv.Itoa(in.LifeMonths)))
		if basis.Cmp(minimum) < 0 {
			return invalid("Dasar penyusutan terlalu kecil untuk masa manfaat tersebut.")
		}
		in.Cost = cost.String()
		in.Residual = residual.String()
		if !distinctAccountCodes(in.AssetAccount, in.OpeningAccount, in.ExpenseAccount, in.AccumulatedAccount) {
			return invalid("Pilih empat akun berbeda untuk aset, saldo awal, beban dan akumulasi penyusutan.")
		}
	case "asset_depreciation":
		in.AssetID = strings.ToLower(in.AssetID)
		amount, err := decimal.Parse(strings.TrimSpace(in.Amount))
		if !finUUID.MatchString(in.AssetID) || err != nil || amount.Sign() <= 0 || in.Code != "" || in.Name != "" || in.Cost != "" || in.Residual != "" ||
			in.LifeMonths != 0 || in.AssetAccount != "" || in.OpeningAccount != "" || in.ExpenseAccount != "" || in.AccumulatedAccount != "" {
			return invalid("Gunakan aset dan nominal dari jadwal penyusutan tanpa mengubah data saldo awal.")
		}
		in.Amount = amount.String()
	default:
		return invalid("Jenis dokumen aset tidak dikenal.")
	}
	return nil
}

func assetRows(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	return tx.Table("finance.fixed_asset_documents d").
		Select(`d.id,d.asset_id,d.code,d.name,d.kind,d.status,d.version,d.cost,d.residual,d.amount,
      d.accounting_date::text AS accounting_date,d.life_months,d.installment,d.evidence_ref,d.review_ref,
      d.created_at,d.reviewed_at,d.created_by=? AS mine,a.code AS asset_account,o.code AS opening_account,
      ex.code AS expense_account,ac.code AS accumulated_account,s.id AS settlement_id,
      CASE WHEN e.id IS NOT NULL THEN 'posted' ELSE j.status END AS journal_status,
      x.posted_count,x.posted_amount,x.book_value,x.next_due::text AS next_due,x.next_amount,
      coalesce(x.next_due<=(now() AT TIME ZONE 'Asia/Jakarta')::date,false) AS due`, p.ID).
		Joins("JOIN finance.accounts a ON a.facility_id=d.facility_id AND a.id=d.asset_account_id").
		Joins("JOIN finance.accounts o ON o.facility_id=d.facility_id AND o.id=d.opening_account_id").
		Joins("JOIN finance.accounts ex ON ex.facility_id=d.facility_id AND ex.id=d.expense_account_id").
		Joins("JOIN finance.accounts ac ON ac.facility_id=d.facility_id AND ac.id=d.accumulated_account_id").
		Joins("LEFT JOIN finance.fixed_asset_schedule x ON x.facility_id=d.facility_id AND x.id=d.id").
		Joins("LEFT JOIN finance.settlement_intents s ON s.facility_id=d.facility_id AND s.kind=d.kind AND s.source_id=d.id").
		Joins("LEFT JOIN finance.native_ledger_entries e ON e.facility_id=d.facility_id AND e.source_kind='settlement' AND e.source_id=s.id").
		Joins("LEFT JOIN finance.journals j ON j.facility_id=d.facility_id AND j.source_kind='settlement' AND j.source_id=s.id AND j.status NOT IN ('withdrawn','cancelled')").
		Where("d.facility_id=?", p.FacilityID)
}

func assetAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.fixed_asset." + action,
		ObjectType: "finance_fixed_asset", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}

func (s *Service) listFixedAssets(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(search) > 120 || strings.ContainsRune(search, 0) {
		failure(w, invalid("Periksa pencarian kode atau nama aset."))
		return
	}
	result := map[string]any{"limit": limit, "offset": offset}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		q := assetRows(tx, p)
		if search != "" {
			q = q.Where("(strpos(lower(d.code),lower(?))>0 OR strpos(lower(d.name),lower(?))>0)", search, search)
		}
		switch filter := r.URL.Query().Get("filter"); filter {
		case "", "all":
		case "register":
			q = q.Where("d.kind='asset_opening' AND d.status<>'returned'")
		case "due":
			q = q.Where("x.next_due<=(now() AT TIME ZONE 'Asia/Jakarta')::date")
		case "submitted", "returned":
			q = q.Where("d.status=?", filter)
		case "unposted":
			q = q.Where("d.status='approved' AND e.id IS NULL")
		case "depreciation":
			q = q.Where("d.kind='asset_depreciation'")
		default:
			return invalid("Filter aset tidak dikenal.")
		}
		if e := supplierPage[assetDocument](q.Order("d.created_at DESC,d.id"), result, limit, offset); e != nil {
			return e
		}
		var summary struct {
			Count       int64  `json:"count"`
			Cost        string `json:"cost"`
			Depreciated string `json:"depreciated"`
			BookValue   string `json:"book_value"`
			Due         int64  `json:"due"`
		}
		if e := tx.Raw(`SELECT count(*) AS count,coalesce(sum(x.posted_amount+x.book_value),0.0000) AS cost,
      coalesce(sum(x.posted_amount),0.0000) AS depreciated,coalesce(sum(x.book_value),0.0000) AS book_value,
      count(*) FILTER (WHERE x.next_due<=(now() AT TIME ZONE 'Asia/Jakarta')::date) AS due
      FROM finance.fixed_asset_schedule x WHERE x.facility_id=?`, p.FacilityID).Scan(&summary).Error; e != nil {
			return e
		}
		result["summary"] = summary
		return assetAudit(r, tx, p, "list", "")
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, result)
}

func (in assetSubmission) create(tx *gorm.DB, p identityapi.Principal, id, hash string) error {
	if in.Kind == "asset_depreciation" {
		// The locked DB trigger derives the full card, period and installment from posted entries.
		return tx.Exec(`INSERT INTO finance.fixed_asset_documents
   (id,facility_id,kind,status,version,asset_id,accounting_date,amount,created_by,evidence_ref,request_key,request_hash)
   VALUES(?,?,?,'submitted',1,?,?,?,?,?,?,?)`, id, p.FacilityID, in.Kind, in.AssetID, in.AccountingDate, in.Amount, p.ID, in.EvidenceRef, in.RequestKey, hash).Error
	}
	return tx.Exec(`INSERT INTO finance.fixed_asset_documents
    (id,facility_id,kind,status,version,code,name,accounting_date,cost,residual,life_months,installment,amount,
    asset_account_id,opening_account_id,expense_account_id,accumulated_account_id,
    created_by,evidence_ref,request_key,request_hash)
   VALUES(?,?,?,'submitted',1,?,?,?,?,?,?,0,?,
    (SELECT id FROM finance.accounts WHERE facility_id=? AND code=?),
    (SELECT id FROM finance.accounts WHERE facility_id=? AND code=?),
    (SELECT id FROM finance.accounts WHERE facility_id=? AND code=?),
    (SELECT id FROM finance.accounts WHERE facility_id=? AND code=?),?,?,?,?)`,
		id, p.FacilityID, in.Kind, in.Code, in.Name, in.AccountingDate, in.Cost, in.Residual, in.LifeMonths, in.Cost,
		p.FacilityID, in.AssetAccount, p.FacilityID, in.OpeningAccount, p.FacilityID, in.ExpenseAccount, p.FacilityID, in.AccumulatedAccount,
		p.ID, in.EvidenceRef, in.RequestKey, hash).Error
}

func (in assetReview) decide(tx *gorm.DB, p identityapi.Principal, id, action, hash string) error {
	var row struct {
		CreatedBy, Status string
		Version           int64
	}
	if e := tx.Table("finance.fixed_asset_documents").Select("created_by,status,version").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&row).Error; e != nil {
		return e
	}
	if row.CreatedBy == p.ID {
		return forbidden("Pemeriksa harus berbeda dari pengaju aset.")
	}
	if row.Version != in.Version || row.Status != "submitted" {
		return conflict("Dokumen sudah berubah. Muat ulang daftar.")
	}
	status := "returned"
	if action == "approve" {
		status = "approved"
	}
	q := tx.Exec(`UPDATE finance.fixed_asset_documents SET status=?,version=version+1,reviewed_by=?,review_ref=?,request_key=?,request_hash=?
 WHERE facility_id=? AND id=? AND status='submitted' AND version=?`, status, p.ID, in.ReviewRef, in.RequestKey, hash, p.FacilityID, id, in.Version)
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return conflict("Dokumen telah diperiksa petugas lain.")
	}
	return nil
}

func assetProblem(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.ConstraintName {
		case "asset_period":
			return conflict("Tanggal aset harus berada dalam periode terbuka dan tidak di masa mendatang.")
		case "asset_owner":
			return conflict("Tetapkan Aluraya sebagai pemilik buku besar sebelum mengajukan aset.")
		case "asset_schedule", "asset_month_once":
			return conflict("Periksa jadwal, nominal dan jurnal sebelumnya. Muat ulang kartu aset.")
		case "asset_once":
			return conflict("Kode aset sudah dipakai. Periksa kartu aset yang tersedia.")
		}
	}
	return commandError(err)
}

func (s *Service) assetAction(action string) http.HandlerFunc {
	permission := "finance.review"
	if action == "submit" {
		permission = "finance.write"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		if !p.HasPermission("finance.read") || !p.HasPermission(permission) || !p.MFAEnabled || !p.MFAAuthenticated {
			failure(w, forbidden("Pengajuan dan pemeriksaan aset memerlukan izin Finance dan autentikasi dua langkah."))
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		var in assetSubmission
		var review assetReview
		var key string
		if action == "submit" {
			if !decode(w, r, &in) {
				return
			}
			if e := in.normalize(s.now()); e != nil {
				failure(w, e)
				return
			}
			key = in.RequestKey
		} else {
			if !finUUID.MatchString(id) {
				failure(w, gorm.ErrRecordNotFound)
				return
			}
			if !decode(w, r, &review) {
				return
			}
			review.RequestKey = strings.ToLower(review.RequestKey)
			review.ReviewRef = strings.TrimSpace(review.ReviewRef)
			if !finUUID.MatchString(review.RequestKey) || review.Version <= 0 || !supplierText(review.ReviewRef, 10, 200) {
				failure(w, invalid("Periksa versi dokumen, kunci permintaan dan referensi pemeriksaan."))
				return
			}
			key = review.RequestKey
		}
		hash, err := digest([]any{action, id, in, review})
		if err != nil {
			failure(w, err)
			return
		}
		var result assetDocument
		replayed := false
		err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := p.BindVerifiedSession(tx); e != nil {
				return forbidden("Sesi Finance tidak terverifikasi.")
			}
			if e := tx.Exec("SELECT finance.authorize_transfer(?,?,?)", p.FacilityID, p.ID, permission).Error; e != nil {
				return e
			}
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "fixed_asset:"+p.FacilityID+":"+p.ID+":"+key).Error; e != nil {
				return e
			}
			var prior struct{ DocumentID, RequestHash string }
			q := tx.Table("finance.fixed_asset_requests").Select("document_id,request_hash").Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, key).Limit(1).Find(&prior)
			if q.Error != nil {
				return q.Error
			}
			event := action
			if q.RowsAffected > 0 {
				if prior.RequestHash != hash {
					return conflict("Kunci permintaan digunakan untuk data lain.")
				}
				id = prior.DocumentID
				replayed = true
				event += "_replay"
			} else if action == "submit" {
				newID, e := audit.NewID()
				if e != nil {
					return e
				}
				id = newID
				if e = in.create(tx, p, id, hash); e != nil {
					return e
				}
			} else if e := review.decide(tx, p, id, action, hash); e != nil {
				return e
			}
			if e := assetRows(tx, p).Where("d.id=?", id).Take(&result).Error; e != nil {
				return e
			}
			return assetAudit(r, tx, p, event, id)
		})
		if err != nil {
			failure(w, assetProblem(err))
			return
		}
		respond(w, http.StatusOK, map[string]any{"item": result, "replayed": replayed})
	}
}
