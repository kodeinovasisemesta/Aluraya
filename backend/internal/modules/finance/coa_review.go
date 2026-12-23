package finance

import (
	"database/sql"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func distinctAccountCodes(codes ...string) bool {
	seen := make(map[string]bool, len(codes))
	for _, code := range codes {
		key := strings.ToLower(code)
		if !accountCode.MatchString(code) || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

func coaConstraintMessage(constraint string) string {
	switch constraint {
	case "finance_mapping_coa":
		return "Periksa kode, kategori, saldo normal dan status aktif setiap akun COA."
	case "finance_mapping_overlap":
		return "Kode akun mapping piutang dan mapping kas harus berbeda."
	case "finance_coa_active_reference":
		return "Akun masih digunakan oleh mapping aktif atau master kas dan bank aktif."
	case "finance_coa_historical_ar":
		return "Akun masih terkait dengan piutang atau penyesuaian paket historis yang dapat dikoreksi."
	case "finance_coa_historical_deposit":
		return "Akun masih digunakan oleh deposit yang belum seluruhnya diterapkan atau dikembalikan."
	case "inventory_account_in_use":
		return "Akun masih terikat pada batch persediaan, valuasi yang menunggu pemeriksaan, atau pengeluaran yang dapat diretur."
	case "inventory_reversal_blocked":
		return "Periksa mutasi di Valuasi persediaan atau ajukan koreksi harga penerimaan yang masih memenuhi syarat."
	case "asset_period_in_use":
		return "Periode masih memiliki dokumen atau penyusutan aset yang belum dibukukan."
	case "asset_cash_coa":
		return "Pilih akun aset tetap yang tidak digunakan oleh kas atau bank aktif."
	case "asset_reversal_blocked":
		return "Jurnal aset tidak dapat dibalik terpisah dari kartu aset."
	case "asset_account_in_use":
		return "Akun masih diperlukan untuk pencatatan aset atau penyusutannya."
	case "asset_journal_date":
		return "Gunakan tanggal jurnal yang sama dengan tanggal dokumen aset."
	case "payroll_account":
		return "Akun masih dipakai untuk pengajuan atau utang gaji."
	case "payroll_period":
		return "Periksa periode pembukuan dan selesaikan pekerjaan gaji yang tertunda."
	case "payroll_journal_date":
		return "Gunakan tanggal akhir periode gaji untuk beban atau tanggal mutasi untuk pembayaran."
	case "payroll_reversal":
		return "Jurnal gaji tidak dapat dibalik terpisah dari penggajian."
	case "payroll_statement":
		return "Pilih mutasi debit yang disetujui, belum digunakan dan sesuai dengan gaji neto."
	case "supplier_account_in_use":
		return "Akun masih digunakan oleh usulan pemasok, penerimaan yang belum difakturkan atau utang yang belum lunas."
	case "supplier_reversal_blocked":
		return "Jurnal pemasok dan koreksi harga tidak dapat dibalik terpisah dari dokumen asalnya."
	case "provider_fee_live_journal":
		return "Batalkan atau tarik jurnal biaya, atau balik posting yang sudah dibukukan sebelum mencabut grup."
	case "finance_coa_unposted_reference":
		return "Akun masih digunakan oleh transaksi yang belum dibukukan."
	default:
		return ""
	}
}

// A read-only review reports the current chart. Activation rechecks it under
// row locks and never changes an earlier transaction's account codes.
type coaReviewMapping struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
}
type coaReviewAccount struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	NormalBalance string `json:"normal_balance"`
	Status        string `json:"status"`
	Version       int64  `json:"version"`
}
type coaReviewEntry struct {
	Field       string            `json:"field"`
	Code        string            `json:"code"`
	MatchStatus string            `json:"match_status"`
	Issue       string            `json:"issue,omitempty"`
	Account     *coaReviewAccount `json:"account,omitempty"`
}
type coaReviewResponse struct {
	Mapping  coaReviewMapping `json:"mapping"`
	Accounts []coaReviewEntry `json:"accounts"`
}

func arCOAEntries(m Mapping) []coaReviewEntry {
	return []coaReviewEntry{{Field: "patient_ar_account", Code: m.PatientARAccount}, {Field: "payer_ar_account", Code: m.PayerARAccount}, {Field: "unbilled_revenue_account", Code: m.UnbilledRevenueAccount}}
}

func cashCOAEntries(m CashMapping) []coaReviewEntry {
	return []coaReviewEntry{{Field: "cash_account", Code: m.CashAccount}, {Field: "bank_account", Code: m.BankAccount}, {Field: "deposit_liability_account", Code: m.DepositLiabilityAccount}, {Field: "discount_account", Code: m.DiscountAccount}}
}

func mappingCOAIssue(entry coaReviewEntry) string {
	a := entry.Account
	if a == nil || a.Status != "active" {
		return "Pilih akun COA aktif di fasilitas ini."
	}
	if a.Code != entry.Code {
		return "Gunakan ejaan kode COA yang persis sama, termasuk huruf besar dan kecil."
	}
	return accountDimensionIssue(strings.TrimSuffix(entry.Field, "_account"), a.Category, a.NormalBalance)
}

func accountDimensionIssue(dimension, category, normal string) string {
	switch dimension {
	case "patient_ar", "payer_ar", "cash", "bank", "inventory", "fixed_asset":
		if category != "asset" || normal != "debit" {
			return "Gunakan akun aset dengan saldo normal debit."
		}
	case "unbilled_revenue":
		if category != "revenue" || normal != "credit" {
			return "Gunakan akun pendapatan dengan saldo normal kredit."
		}
	case "accumulated_depreciation":
		if category != "asset" || normal != "credit" {
			return "Gunakan akun akumulasi penyusutan aset dengan saldo normal kredit."
		}
	case "inventory_opening", "asset_opening":
		if category != "equity" || normal != "credit" {
			return "Gunakan akun ekuitas dengan saldo normal kredit."
		}
	case "deposit_liability", "purchase_clearing", "supplier_payable", "payroll_payable", "payroll_deduction", "payer_overpayment":
		if category != "liability" || normal != "credit" {
			return "Gunakan akun liabilitas dengan saldo normal kredit."
		}
	case "discount", "provider_fee", "cogs", "unit_expense", "stock_variance", "stock_loss", "depreciation_expense", "payroll_expense":
		if category != "expense" || normal != "debit" {
			return "Gunakan akun beban dengan saldo normal debit."
		}
	default:
		return "Jenis akun mapping tidak dikenal."
	}
	return ""
}

func reviewMappingEntries(entries []coaReviewEntry, accounts []Account) []coaReviewEntry {
	byCode := make(map[string]Account, len(accounts))
	for _, account := range accounts {
		byCode[strings.ToLower(account.Code)] = account
	}
	for i := range entries {
		entry := &entries[i]
		entry.MatchStatus = "missing"
		if account, found := byCode[strings.ToLower(entry.Code)]; found {
			entry.MatchStatus = account.Status
			entry.Account = &coaReviewAccount{ID: account.ID, Code: account.Code, Name: account.Name,
				Category: account.Category, NormalBalance: account.NormalBalance, Status: account.Status, Version: account.Version}
		}
		entry.Issue = mappingCOAIssue(*entry)
	}
	return entries
}

func readMappingCOA(tx *gorm.DB, facility string, entries []coaReviewEntry) ([]coaReviewEntry, error) {
	codes := make([]string, len(entries))
	for i, entry := range entries {
		codes[i] = strings.ToLower(entry.Code)
	}
	var accounts []Account
	if err := tx.Where("facility_id=? AND lower(code) IN ?", facility, codes).Order("lower(code), id").Find(&accounts).Error; err != nil {
		return nil, err
	}
	return reviewMappingEntries(entries, accounts), nil
}

func requireMappingCOA(tx *gorm.DB, facility string, entries []coaReviewEntry) error {
	rows, err := readMappingCOA(tx.Clauses(clause.Locking{Strength: "SHARE"}), facility, entries)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Issue != "" {
			return conflict("Akun " + row.Code + ". " + row.Issue)
		}
	}
	return nil
}

func (s *Service) reviewMappingCOA(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		id := r.PathValue("id")
		if !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		var result coaReviewResponse
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			switch kind {
			case "ar":
				var m Mapping
				if err := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&m).Error; err != nil {
					return err
				}
				result.Mapping = coaReviewMapping{ID: m.ID, Kind: kind, Code: m.Code, Name: m.Name, Status: m.Status, Version: m.Version}
				result.Accounts = arCOAEntries(m)
			case "cash":
				var m CashMapping
				if err := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&m).Error; err != nil {
					return err
				}
				result.Mapping = coaReviewMapping{ID: m.ID, Kind: kind, Code: m.Code, Name: m.Name, Status: m.Status, Version: m.Version}
				result.Accounts = cashCOAEntries(m)
			default:
				return gorm.ErrRecordNotFound
			}
			var err error
			result.Accounts, err = readMappingCOA(tx, p.FacilityID, result.Accounts)
			if err != nil {
				return err
			}
			return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID,
				Action: "finance.mapping.coa_review.read", ObjectType: "finance_mapping", ObjectID: id,
				RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, http.StatusOK, result)
	}
}
