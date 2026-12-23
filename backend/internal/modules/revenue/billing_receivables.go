package revenue

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"

	financeapi "aluraya/backend/internal/modules/finance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// payerReceivable is one invoice a payer transfer can be matched with. Like
// financeapi.PayerInvoice it carries no patient identity.
type payerReceivable struct {
	Number         string           `json:"invoice_number"`
	IssuedAt       *time.Time       `json:"issued_at"`
	DueDate        string           `json:"due_date"`
	DaysOverdue    int              `json:"days_overdue"`
	Due            decimal.Decimal  `json:"due"`
	Reserved       decimal.Decimal  `json:"reserved"`
	Available      decimal.Decimal  `json:"available"`
	ClaimStatus    string           `json:"claim_status"`
	ClaimRemaining *decimal.Decimal `json:"claim_remaining,omitempty"`
	// Suggested is the most that can be allocated now; zero blocks the choice.
	Suggested decimal.Decimal `json:"suggested"`
}

// The limits must equal the ones the preview applies (remittancePreview.compare).
func suggestedAllocation(v financeapi.PayerInvoice) decimal.Decimal {
	switch {
	case v.ClaimStatus == "none":
		return v.Available
	case v.ClaimStatus != "accepted" || v.ClaimRemaining == nil:
		return decimal.Decimal{}
	case v.ClaimRemaining.Cmp(v.Available) < 0:
		return *v.ClaimRemaining
	}
	return v.Available
}

func (s *BillingService) payerReceivables(ctx context.Context, tx *gorm.DB, facility, code string, limit, offset int) ([]payerReceivable, bool, error) {
	var rows []struct {
		Number   string
		IssuedAt *time.Time
		DueDate  string
		Days     int
		Payer    decimal.Decimal
	}
	err := tx.WithContext(ctx).Raw(outstandingInvoices+`
 SELECT o.number, o.issued_at, o.due_date::text AS due_date, o.days, o.payer FROM outstanding o
 JOIN revenue.guarantors g ON g.id=o.guarantor_id AND g.facility_id=@facility AND lower(g.code)=lower(@code) AND g.kind IN ('bpjs','insurance','corporate')
 WHERE o.payer>0 ORDER BY o.due_date, o.number LIMIT @limit OFFSET @offset`,
		map[string]any{"facility": facility, "as_of": today(s.now()), "code": code, "limit": limit + 1, "offset": offset}).Scan(&rows).Error
	if err != nil {
		return nil, false, err
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	items := make([]payerReceivable, 0, len(rows))
	if len(rows) == 0 {
		return items, false, nil
	}
	numbers := make([]string, len(rows))
	for i, row := range rows {
		numbers[i] = row.Number
	}
	invoices, kind, err := s.remittanceInvoices(ctx, tx, facility, code, numbers, false)
	if err != nil {
		return nil, false, err
	}
	byNumber := make(map[string]BillingInvoice, len(invoices))
	for _, v := range invoices {
		byNumber[v.Number] = v
	}
	for _, row := range rows {
		v, ok := byNumber[row.Number]
		if !ok {
			continue
		}
		limits, err := s.remittanceEligibility(ctx, tx, v, kind)
		if err != nil {
			return nil, false, err
		}
		items = append(items, payerReceivable{Number: row.Number, IssuedAt: row.IssuedAt, DueDate: row.DueDate, DaysOverdue: max(row.Days, 0), Due: row.Payer,
			Reserved: limits.Reserved, Available: limits.Available, ClaimStatus: limits.ClaimStatus, ClaimRemaining: limits.ClaimRemaining, Suggested: suggestedAllocation(limits)})
	}
	return items, more, nil
}

func (s *BillingService) payerReceivablesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, err := chargePage(r)
	code := strings.TrimSpace(r.URL.Query().Get("guarantor_code"))
	if err == nil && !revCode.MatchString(code) {
		err = bInvalid("Pilih penjamin untuk melihat piutangnya.")
	}
	if err != nil {
		bFailure(w, err)
		return
	}
	ctx := r.Context()
	var items []payerReceivable
	var more bool
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); err != nil {
			return bForbidden("Akun petugas tidak aktif pada fasilitas ini.")
		}
		var err error
		if items, more, err = s.payerReceivables(ctx, tx, p.FacilityID, code, limit, offset); err != nil {
			return err
		}
		return s.event(ctx, tx, p, "payer_receivables_read", "receivable_aging", "", 0, nil, httpserver.RequestID(ctx))
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		bFailure(w, err)
		return
	}
	revRespond(w, http.StatusOK, map[string]any{"items": items, "has_more": more, "limit": limit, "offset": offset})
}
