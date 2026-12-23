package finance

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/printing"
	"gorm.io/gorm"
)

// maxStatementAccounts bounds one report. A larger chart is refused rather
// than cut, because a partial statement would still look complete.
const maxStatementAccounts = 2000

type statementPair struct {
	Current  decimal.Decimal `json:"current"`
	Previous decimal.Decimal `json:"previous"`
}
type statementLine struct {
	AccountID   string `json:"account_id"`
	AccountCode string `json:"account_code"`
	AccountName string `json:"account_name"`
	statementPair
}
type financialStatement struct {
	Period           movementPeriod  `json:"period"`
	Previous         *movementPeriod `json:"previous_period"`
	CheckedAt        time.Time       `json:"checked_at"`
	DocumentCount    int64           `json:"document_count"`
	UnpostedJournals int64           `json:"unposted_journals"`
	Revenue          []statementLine `json:"revenue"`
	Expense          []statementLine `json:"expense"`
	Assets           []statementLine `json:"assets"`
	Liabilities      []statementLine `json:"liabilities"`
	Equity           []statementLine `json:"equity"`
	Totals           struct {
		Revenue     statementPair `json:"revenue"`
		Expense     statementPair `json:"expense"`
		NetIncome   statementPair `json:"net_income"`
		Assets      statementPair `json:"assets"`
		Liabilities statementPair `json:"liabilities"`
		// Income is not moved to equity when a period closes, so earlier
		// results are shown apart from the equity accounts.
		EarlierIncome        statementPair `json:"earlier_income"`
		Equity               statementPair `json:"equity"`
		LiabilitiesAndEquity statementPair `json:"liabilities_and_equity"`
	} `json:"totals"`
}

type balanceAccount struct {
	AccountID   string          `json:"account_id"`
	AccountCode string          `json:"account_code"`
	AccountName string          `json:"account_name"`
	Category    string          `json:"category"`
	TotalDR     decimal.Decimal `json:"total_dr"`
	TotalCR     decimal.Decimal `json:"total_cr"`
	ClosingDR   decimal.Decimal `json:"closing_dr"`
	ClosingCR   decimal.Decimal `json:"closing_cr"`
}
type balanceTotals struct {
	Revenue       decimal.Decimal `json:"revenue"`
	Expense       decimal.Decimal `json:"expense"`
	NetIncome     decimal.Decimal `json:"net_income"`
	Assets        decimal.Decimal `json:"assets"`
	Liabilities   decimal.Decimal `json:"liabilities"`
	Equity        decimal.Decimal `json:"equity"`
	UnclosedTotal decimal.Decimal `json:"unclosed_income"`
}

// statementAmount shows each category on its natural side: a contra account,
// such as accumulated depreciation, becomes a negative line.
func (a balanceAccount) statementAmount() (decimal.Decimal, error) {
	switch a.Category {
	case "revenue":
		return a.TotalCR.Sub(a.TotalDR)
	case "expense":
		return a.TotalDR.Sub(a.TotalCR)
	case "asset":
		return a.ClosingDR.Sub(a.ClosingCR)
	default:
		return a.ClosingCR.Sub(a.ClosingDR)
	}
}

// buildStatement arranges trial balances into both statements. Totals come from
// the trial balance itself, so the reports cannot disagree with it.
func buildStatement(current balanceReport, previous *balanceReport) (financialStatement, error) {
	out := financialStatement{Period: current.Period, CheckedAt: current.CheckedAt, DocumentCount: current.DocumentCount, UnpostedJournals: current.UnpostedJournals,
		Revenue: []statementLine{}, Expense: []statementLine{}, Assets: []statementLine{}, Liabilities: []statementLine{}, Equity: []statementLine{}}
	groups := map[string]*[]statementLine{"revenue": &out.Revenue, "expense": &out.Expense, "asset": &out.Assets, "liability": &out.Liabilities, "equity": &out.Equity}
	type entry struct {
		statementLine
		category string
	}
	lines := map[string]*entry{}
	read := func(report balanceReport, set func(*statementPair) *decimal.Decimal) error {
		var accounts []balanceAccount
		if err := json.Unmarshal(report.Accounts, &accounts); err != nil {
			return err
		}
		if int64(len(accounts)) != report.AccountCount {
			return conflict("Jumlah akun melebihi batas satu laporan. Gunakan Neraca saldo.")
		}
		for _, a := range accounts {
			amount, err := a.statementAmount()
			if err != nil {
				return err
			}
			line := lines[a.AccountID]
			if line == nil {
				line = &entry{statementLine: statementLine{AccountID: a.AccountID, AccountCode: a.AccountCode, AccountName: a.AccountName}, category: a.Category}
				lines[a.AccountID] = line
			}
			*set(&line.statementPair) = amount
		}
		var t balanceTotals
		if err := json.Unmarshal(report.Totals, &t); err != nil {
			return err
		}
		earlier, err := t.UnclosedTotal.Sub(t.NetIncome)
		if err != nil {
			return err
		}
		equity, err := t.Equity.Add(t.UnclosedTotal)
		if err != nil {
			return err
		}
		both, err := t.Liabilities.Add(equity)
		if err != nil {
			return err
		}
		if both.Cmp(t.Assets) != 0 {
			return conflict("Posisi keuangan tidak seimbang. Periksa rekonsiliasi buku besar.")
		}
		*set(&out.Totals.Revenue), *set(&out.Totals.Expense), *set(&out.Totals.NetIncome) = t.Revenue, t.Expense, t.NetIncome
		*set(&out.Totals.Assets), *set(&out.Totals.Liabilities), *set(&out.Totals.EarlierIncome) = t.Assets, t.Liabilities, earlier
		*set(&out.Totals.Equity), *set(&out.Totals.LiabilitiesAndEquity) = equity, both
		return nil
	}
	if err := read(current, func(p *statementPair) *decimal.Decimal { return &p.Current }); err != nil {
		return out, err
	}
	if previous != nil {
		out.Previous = &previous.Period
		if err := read(*previous, func(p *statementPair) *decimal.Decimal { return &p.Previous }); err != nil {
			return out, err
		}
	}
	for _, line := range lines {
		group := groups[line.category]
		if group == nil {
			return out, conflict("Kategori akun tidak dikenal. Periksa daftar akun.")
		}
		if !line.Current.IsZero() || !line.Previous.IsZero() {
			*group = append(*group, line.statementLine)
		}
	}
	for _, group := range groups {
		rows := *group
		sort.Slice(rows, func(i, j int) bool { return rows[i].AccountCode < rows[j].AccountCode })
	}
	return out, nil
}

func (s *Service) financialStatements(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	periodID, _, _, err := movementParams(r)
	if err != nil {
		failure(w, err)
		return
	}
	var report financialStatement
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		current, e := readTrialBalance(tx, p.FacilityID, periodID, maxStatementAccounts, 0)
		if e != nil {
			return e
		}
		var previous *balanceReport
		var ids []string
		if e = tx.Raw(`SELECT p.id FROM finance.periods p JOIN finance.periods t ON t.facility_id=p.facility_id
 WHERE t.facility_id=? AND t.id=? AND p.status IN ('open','closed') AND p.end_date<t.start_date ORDER BY p.end_date DESC LIMIT 1`, p.FacilityID, periodID).Scan(&ids).Error; e != nil {
			return e
		}
		if len(ids) == 1 {
			row, e := readTrialBalance(tx, p.FacilityID, ids[0], maxStatementAccounts, 0)
			if e != nil {
				return e
			}
			previous = &row
		}
		if report, e = buildStatement(current, previous); e != nil {
			return e
		}
		return ledgerAudit(r, tx, p, "finance.financial_statements.read", periodID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"item": report})
}

// reportPrints maps a report to its print kind and the table that owns the
// printed object.
var reportPrints = map[string]struct{ kind, table string }{
	"income-statement": {"income_statement", "finance.periods"},
	"balance-sheet":    {"balance_sheet", "finance.periods"},
	"journal-report":   {"journal_report", "finance.periods"},
	"account-ledger":   {"account_ledger", "finance.accounts"},
}

// printReport numbers and audits one print; the page is rendered by the web.
func (s *Service) printReport(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	report, ok := reportPrints[r.PathValue("kind")]
	id := r.PathValue("id")
	if !ok || !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	copies, err := printing.DecodeCopies(r)
	if errors.Is(err, printing.ErrCopies) {
		failure(w, invalid("Jumlah salinan 1–20."))
		return
	}
	var receipt printing.Receipt
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var found int64
		if e := tx.Table(report.table).Where("facility_id=? AND id=?", p.FacilityID, id).Count(&found).Error; e != nil {
			return e
		}
		if found == 0 {
			return gorm.ErrRecordNotFound
		}
		var e error
		receipt, e = printing.Record(r.Context(), tx, p.FacilityID, p.ID, report.kind, id, httpserver.RequestID(r.Context()), copies, s.now())
		return e
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusCreated, receipt)
}
