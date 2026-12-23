package finance

import (
	"context"
	"database/sql"
	"net/http"
	"regexp"
	"strings"

	financeapi "aluraya/backend/internal/modules/finance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type remittanceItem struct {
	Number string `json:"invoice_number"`
	Amount string `json:"amount"`
}
type remittanceInput struct {
	Version       int64            `json:"version"`
	GuarantorCode string           `json:"guarantor_code"`
	Items         []remittanceItem `json:"items"`
	// The liability account that holds what the guarantor paid beyond the invoices.
	OverpaymentAccountID string `json:"overpayment_account_id,omitempty"`
}
type previewItem struct {
	Line           int              `json:"line"`
	Amount         decimal.Decimal  `json:"amount"`
	Available      *decimal.Decimal `json:"available,omitempty"`
	Reserved       *decimal.Decimal `json:"reserved,omitempty"`
	ClaimStatus    string           `json:"claim_status,omitempty"`
	ClaimRemaining *decimal.Decimal `json:"claim_remaining,omitempty"`
	Status         string           `json:"status"`
}
type remittancePreview struct {
	Items           []previewItem   `json:"items"`
	StatementAmount decimal.Decimal `json:"statement_amount"`
	Total           decimal.Decimal `json:"total"`
	Difference      decimal.Decimal `json:"difference"`
	Overpayment     decimal.Decimal `json:"overpayment"`
	Matches         bool            `json:"matches"`
}

var remittanceCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)

func (in *remittanceInput) validate() (remittancePreview, []string, error) {
	var result remittancePreview
	in.GuarantorCode = strings.TrimSpace(in.GuarantorCode)
	in.OverpaymentAccountID = strings.ToLower(in.OverpaymentAccountID)
	if in.OverpaymentAccountID != "" && !finUUID.MatchString(in.OverpaymentAccountID) {
		return result, nil, invalid("Pilih akun titipan lebih bayar.")
	}
	// A single invoice is only matched here when part of the money is held.
	fewest := 2
	if in.OverpaymentAccountID != "" {
		fewest = 1
	}
	if in.Version < 1 || !remittanceCode.MatchString(in.GuarantorCode) || len(in.Items) < fewest || len(in.Items) > 50 {
		return result, nil, invalid("Pilih mutasi, kode penjamin dan 2–50 invoice.")
	}
	numbers := make([]string, len(in.Items))
	seen := make(map[string]bool, len(in.Items))
	for i, item := range in.Items {
		n := strings.ToUpper(strings.TrimSpace(item.Number))
		if !remittanceCode.MatchString(n) || seen[n] {
			return result, nil, invalid("Periksa nomor invoice. Setiap nomor harus sah dan hanya boleh dipakai sekali.")
		}
		numbers[i], seen[n] = n, true
		amount, err := decimal.Parse(strings.TrimSpace(item.Amount))
		if err != nil || amount.Sign() <= 0 || !amount.IsInteger() {
			return result, nil, invalid("Isi setiap alokasi dalam rupiah bulat positif.")
		}
		result.Total, err = result.Total.Add(amount)
		if err != nil {
			return result, nil, invalid("Total alokasi melampaui batas nominal.")
		}
		result.Items = append(result.Items, previewItem{Line: i + 1, Amount: amount})
	}
	return result, numbers, nil
}

// Money may only be held once every chosen invoice takes all it can.
func (result *remittancePreview) compare(numbers []string, rows map[string]financeapi.PayerInvoice, hold bool) error {
	diff, err := result.StatementAmount.Sub(result.Total)
	if err != nil {
		return err
	}
	result.Difference = diff
	result.Matches = diff.IsZero() && !hold
	if hold && diff.Sign() > 0 {
		result.Matches, result.Overpayment = true, diff
	}
	for i, n := range numbers {
		item := &result.Items[i]
		row, found := rows[n]
		if found {
			item.Available, item.Reserved = &row.Available, &row.Reserved
			item.ClaimStatus, item.ClaimRemaining = row.ClaimStatus, row.ClaimRemaining
		}
		switch {
		case !found:
			item.Status = "ineligible"
		case row.ClaimStatus != "none" && (row.ClaimStatus != "accepted" || row.ClaimRemaining == nil):
			item.Status = "check_claim"
		case item.Amount.Cmp(row.Available) > 0:
			item.Status = "exceeds_due"
		case row.ClaimRemaining != nil && item.Amount.Cmp(*row.ClaimRemaining) > 0:
			item.Status = "exceeds_claim"
		case hold && item.Amount.Cmp(row.Available) != 0 && (row.ClaimRemaining == nil || item.Amount.Cmp(*row.ClaimRemaining) != 0):
			item.Status = "allocate_first"
		default:
			item.Status = "within_limit"
		}
		if item.Status != "within_limit" {
			result.Matches = false
		}
	}
	return nil
}

func (s *Service) previewPayerRemittance(ctx context.Context, facility, account, line string, in remittanceInput, billing financeapi.PayerInvoices) (remittancePreview, error) {
	result, numbers, err := in.validate()
	if err != nil {
		return result, err
	}
	if !finUUID.MatchString(account) || !finUUID.MatchString(line) {
		return result, gorm.ErrRecordNotFound
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var src BankStatementLine
		if e := tx.Table("finance.bank_statement_lines AS l").Select("l.amount, l.version, l.direction, l.status, l.binding_kind").
			Joins("JOIN finance.cash_bank_accounts b ON b.id=l.account_id AND b.facility_id=l.facility_id AND b.kind='bank' AND b.status='active'").
			Where("l.facility_id=? AND l.account_id=? AND l.id=?", facility, account, line).Take(&src).Error; e != nil {
			return e
		}
		if src.Version != in.Version || src.Direction != "in" || src.Status != "approved" || src.BindingKind != "none" {
			return conflict("Pilih mutasi masuk yang disetujui, masih terkini dan belum dikaitkan.")
		}
		var bound int64
		if e := tx.Table("finance.bank_statement_uses").Where("facility_id=? AND statement_id=?", facility, line).Count(&bound).Error; e != nil {
			return e
		}
		if bound != 0 {
			return conflict("Mutasi ini sudah dipakai dalam grup rekonsiliasi atau transfer penjamin.")
		}
		result.StatementAmount, err = decimal.Parse(src.Amount)
		if err != nil || !result.StatementAmount.IsInteger() {
			return conflict("Pratinjau memerlukan mutasi dalam rupiah bulat.")
		}
		rows, e := billing.LookupPayerInvoices(ctx, tx, facility, in.GuarantorCode, numbers)
		if e != nil {
			return e
		}
		if in.OverpaymentAccountID != "" {
			if _, e = overpaymentAccount(tx, facility, in.OverpaymentAccountID); e != nil {
				return e
			}
		}
		return result.compare(numbers, rows, in.OverpaymentAccountID != "")
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return result, err
}

func overpaymentAccount(tx *gorm.DB, facility, id string) (Account, error) {
	var row Account
	q := tx.Where(`facility_id=? AND id=? AND status='active' AND finance.coa_matches_dimension('payer_overpayment',category,normal_balance)
 AND NOT EXISTS (SELECT FROM finance.cash_mappings m WHERE m.facility_id=accounts.facility_id AND m.status='active' AND lower(m.deposit_liability_account)=lower(accounts.code))`, facility, id).Limit(1).Find(&row)
	if q.Error == nil && q.RowsAffected == 0 {
		return row, conflict("Akun titipan harus akun liabilitas aktif bersaldo normal kredit dan bukan akun deposit pasien.")
	}
	return row, q.Error
}

type remittanceBilling interface {
	financeapi.PayerInvoices
	financeapi.PayerBankReceiver
}

func (s *Service) RegisterPayerRemittances(mux *http.ServeMux, a identityapi.Access, billing remittanceBilling) {
	s.registerPayerTransfers(mux, a, billing)
	// Preview never reserves a statement, updates a claim, or creates a receipt.
	// Only the read audit is written after the consistent, read-only snapshot.
	mux.Handle("POST /api/v1/finance/cash-bank-accounts/{id}/statement-lines/{line_id}/payer-remittance-preview", a.Require("finance.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		var in remittanceInput
		if !decode(w, r, &in) {
			return
		}
		account, line := statementIDs(r)
		result, err := s.previewPayerRemittance(r.Context(), p.FacilityID, account, line, in, billing)
		if err == nil {
			err = statementAudit(r, s.db, p, "payer_remittance_preview", line)
		}
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, http.StatusOK, result)
	})))
}
