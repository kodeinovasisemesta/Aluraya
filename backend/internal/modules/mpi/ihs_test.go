package mpi

import (
	"errors"
	"testing"
	"time"
)

func TestIHSViewRequiresCurrentIdentityAndCompletedMatch(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	st := ihsState{
		mode: "sandbox", patient: ihsSource{ID: "patient", Version: 3, Status: "active"},
		nik: Identifier{ID: "active-id", Value: "9271060312000001"}, nikCount: 1, boundID: "P00000000001",
		check: ihsCheck{Revision: 2, PatientVersion: 3, IdentifierID: "active-id", Status: "matched", CheckedAt: &now},
	}
	for _, test := range []struct {
		name                      string
		change                    func(*ihsState)
		status                    string
		allowed, showID, showTime bool
	}{
		{"confirmed", func(*ihsState) {}, "matched", true, true, true},
		{"archived sandbox check", func(s *ihsState) { s.mode = "disabled" }, "matched", false, true, true},
		{"lookup disabled", func(s *ihsState) { s.mode = "disabled"; s.check = ihsCheck{} }, "unchecked", false, false, false},
		{"never attempted", func(s *ihsState) { s.check = ihsCheck{} }, "unchecked", true, false, false},
		{"ambiguous local identifier", func(s *ihsState) { s.nikCount = 2 }, "multiple_nik", false, false, false},
		{"no NIK", func(s *ihsState) { s.nikCount = 0 }, "no_nik", false, false, false},
		{"outside sandbox", func(s *ihsState) { s.nik.Value = "1111111111111111" }, "sandbox_only", false, false, false},
		{"reassigned identifier", func(s *ihsState) { s.nik.ID = "other-id" }, "stale", true, false, false},
		{"MPI amended", func(s *ihsState) { s.patient.Version++ }, "stale", true, false, false},
		{"merged", func(s *ihsState) { s.patient.Status = "merged" }, "merged", false, false, false},
		{"active lease", func(s *ihsState) { s.check.Status = "in_progress"; s.check.StartedAt = now }, "in_progress", false, false, false},
		{"expired lease", func(s *ihsState) { s.check.Status = "in_progress"; s.check.StartedAt = now.Add(-ihsLease) }, "unavailable", true, false, false},
		{"no confirmed response", func(s *ihsState) { s.check.Status = "unavailable" }, "unavailable", true, false, true},
		{"conflict", func(s *ihsState) { s.check.Status = "needs_review" }, "needs_review", true, false, true},
		{"no partner record", func(s *ihsState) { s.check.Status = "not_found" }, "not_found", true, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := st
			test.change(&state)
			got := state.view(now)
			if got.Status != test.status || got.CanLookup != test.allowed || (got.IHSID != "") != test.showID || (got.CheckedAt != nil) != test.showTime {
				t.Fatalf("incorrect status or evidence: %+v", got)
			}
		})
	}
}

func TestIHSOutcomeSuppressesUnconfirmedIdentifiers(t *testing.T) {
	for _, test := range []struct {
		status, id         string
		err                error
		wantStatus, wantID string
	}{
		{"matched", "P00000000001", nil, "matched", "P00000000001"},
		{"matched", "", nil, "unavailable", ""},
		{"matched", "multiple strings", nil, "unavailable", ""},
		{"matched", "P00000000001", errors.New("untrusted payload"), "unavailable", ""},
		{"not_found", "P00000000001", nil, "not_found", ""},
		{"needs_review", "P00000000001", nil, "needs_review", ""},
		{"unexpected", "P00000000001", nil, "unavailable", ""},
	} {
		status, id := ihsOutcome(test.status, test.id, test.err)
		if status != test.wantStatus || id != test.wantID {
			t.Errorf("status=%s id=%s", status, id)
		}
	}
}
