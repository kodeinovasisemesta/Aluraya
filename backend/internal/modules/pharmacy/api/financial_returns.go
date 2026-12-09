package api

import "time"

// FinancialReturnRef identifies an undecided return without exposing clinical content.
type FinancialReturnRef struct {
	ID         string    `json:"id"`
	ReturnedAt time.Time `json:"returned_at"`
}
