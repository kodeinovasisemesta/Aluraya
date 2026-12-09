package api

import "time"

// VisitStatus projects the latest record from one owner without its contents.
// A nil projection means the caller cannot access this part of the encounter.
type VisitStatus struct {
	Status    string     `json:"status"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	ID        string     `json:"id,omitempty"`
}
