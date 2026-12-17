package finance

import "gorm.io/gorm"

// Keep the settlement state separate from posting and reversal evidence.
type bankGroupFeeSource struct {
	ID            string  `json:"id"`
	Status        string  `json:"status"`
	BankCode      string  `json:"bank_code"`
	JournalID     *string `json:"journal_id"`
	JournalStatus *string `json:"journal_status"`
	EntryID       *string `json:"entry_id"`
	ReversalID    *string `json:"reversal_id"`
}

func groupFeeSource(tx *gorm.DB, facility, groupID string) (*bankGroupFeeSource, error) {
	var fee bankGroupFeeSource
	result := tx.Raw(`
		SELECT s.id,s.status,s.mapping_snapshot->>'bank_account' AS bank_code,
			j.id AS journal_id,j.status AS journal_status,e.id AS entry_id,r.id AS reversal_id
		FROM finance.settlement_intents s
		LEFT JOIN finance.journals j ON j.facility_id=s.facility_id AND j.source_kind='settlement'
			AND j.source_id=s.id AND j.status NOT IN ('cancelled','withdrawn')
		LEFT JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.journal_id=j.id
		LEFT JOIN finance.native_ledger_reversals r ON r.facility_id=e.facility_id AND r.original_entry_id=e.id
		WHERE s.facility_id=? AND s.kind='provider_fee' AND s.source_id=?`, facility, groupID).Scan(&fee)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &fee, nil
}
