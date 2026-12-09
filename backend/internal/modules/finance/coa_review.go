package finance

import (
	"database/sql"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// A review is a point-in-time lookup of current COA records, not a validation
// of accounting policy or of historical intent snapshots.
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
	Account     *coaReviewAccount `json:"account,omitempty"`
}
type coaReviewResponse struct {
	Mapping  coaReviewMapping `json:"mapping"`
	Accounts []coaReviewEntry `json:"accounts"`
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
	}
	return entries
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
				result.Accounts = []coaReviewEntry{{Field: "patient_ar_account", Code: m.PatientARAccount}, {Field: "payer_ar_account", Code: m.PayerARAccount}, {Field: "unbilled_revenue_account", Code: m.UnbilledRevenueAccount}}
			case "cash":
				var m CashMapping
				if err := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&m).Error; err != nil {
					return err
				}
				result.Mapping = coaReviewMapping{ID: m.ID, Kind: kind, Code: m.Code, Name: m.Name, Status: m.Status, Version: m.Version}
				result.Accounts = []coaReviewEntry{{Field: "cash_account", Code: m.CashAccount}, {Field: "bank_account", Code: m.BankAccount}, {Field: "deposit_liability_account", Code: m.DepositLiabilityAccount}, {Field: "discount_account", Code: m.DiscountAccount}}
			default:
				return gorm.ErrRecordNotFound
			}
			codes := make([]string, len(result.Accounts))
			for i, entry := range result.Accounts {
				codes[i] = strings.ToLower(entry.Code)
			}
			var accounts []Account
			if err := tx.Where("facility_id=? AND lower(code) IN ?", p.FacilityID, codes).Find(&accounts).Error; err != nil {
				return err
			}
			result.Accounts = reviewMappingEntries(result.Accounts, accounts)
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
