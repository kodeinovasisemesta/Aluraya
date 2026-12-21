package frontdesk

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBoardAge(t *testing.T) {
	for _, c := range []struct {
		birth, on string
		want      *BoardAge
	}{
		{"2000-12-18", "2026-12-18", &BoardAge{26, 0, 0}},
		{"2000-12-19", "2026-12-18", &BoardAge{25, 11, 29}},
		{"2026-11-30", "2026-12-18", &BoardAge{0, 0, 18}},
		{"2024-02-29", "2026-03-01", &BoardAge{2, 0, 0}}, // lahir 29 Februari: genap umur pada 1 Maret tahun biasa
		{"2024-02-29", "2026-02-28", &BoardAge{1, 11, 30}},
		{"2026-12-19", "2026-12-18", nil},
		{"", "2026-12-18", nil},
	} {
		got := boardAge(c.birth, c.on)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s on %s: got %+v want %+v", c.birth, c.on, got, c.want)
		}
	}
}

func TestBoardFilter(t *testing.T) {
	ok := func(query string) boardFilter {
		t.Helper()
		f, e := parseBoardFilter(httptest.NewRequest("GET", "/x?"+query, nil), "2026-12-18")
		if e != nil {
			t.Fatalf("%s: %v", query, e)
		}
		return f
	}
	if f := ok(""); f.Date != "2026-12-18" || f.Payer != "all" || f.Scope != "all" {
		t.Fatalf("defaults wrong: %+v", f)
	}
	if f := ok("date=2026-12-01&payer=bpjs&q=Ayu&doctor_staff_id=2209CD7E-3335-418E-A383-B2023D97C568"); f.Payer != "bpjs" || f.Query != "Ayu" || f.Doctor != "2209cd7e-3335-418e-a383-b2023d97c568" {
		t.Fatalf("filter wrong: %+v", f)
	}
	if f := ok("scope=nurse"); f.Scope != "nurse" {
		t.Fatalf("nurse scope (A3): %+v", f)
	}
	for _, bad := range []string{"scope=doctor", "date=2026-02-30", "date=18-12-2026", "payer=asuransi", "q=A", "doctor_staff_id=dr-budi"} {
		if _, e := parseBoardFilter(httptest.NewRequest("GET", "/x?"+bad, nil), "2026-12-18"); e == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestBoardBookingPayerSEPAndVisit(t *testing.T) {
	raw := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	base := Booking{ID: "b1", CanonicalPatientID: "p1", Status: "booked", CreatedAt: time.Now(),
		PatientSnapshot:  raw(map[string]any{"canonical": map[string]any{"id": "p1", "name": "DEMO Uji", "mrn": "AR-1", "sex": "female", "birth_date": "1990-06-01"}}),
		ScheduleSnapshot: raw(map[string]any{"unit_snapshot": map[string]any{"name": "DEMO Poli"}}),
	}
	bpjs := raw(map[string]any{"guarantor": map[string]any{"kind": "bpjs", "name": "BPJS Kesehatan"}})

	self := boardBooking(base, "2026-12-18")
	if self.Payer != "other" || self.PayerName != "Umum / pribadi" || self.Visit != "self" || self.Age == nil || self.Age.Years != 36 || self.UnitName != "DEMO Poli" || !self.VerificationPending {
		t.Fatalf("self-pay booking wrong: %+v", self)
	}

	withSEP := base
	withSEP.CoverageSnapshot = bpjs
	withSEP.Referral = Referral{Kind: "external"}
	withSEP.Verification = Verification{Status: "manual", Reference: "SYN-SEP-1"}
	b := boardBooking(withSEP, "2026-12-18")
	if b.Payer != "bpjs" || b.SEPReference != "SYN-SEP-1" || b.SEPVerified || b.Visit != "referral" || b.VerificationPending {
		t.Fatalf("BPJS with SEP reference wrong: %+v", b)
	}

	// A manual reference on a self-pay booking is not a SEP.
	notBPJS := base
	notBPJS.Verification = Verification{Status: "manual", Reference: "KARTU-123"}
	if got := boardBooking(notBPJS, "2026-12-18"); got.SEPReference != "" {
		t.Fatal("self-pay reference counted as SEP")
	}
	// Failed or pending verification never counts as SEP.
	failed := withSEP
	failed.Verification = Verification{Status: "failed", Reference: "SYN-SEP-2"}
	if got := boardBooking(failed, "2026-12-18"); got.SEPReference != "" {
		t.Fatal("failed verification counted as SEP")
	}

	var c BoardCounts
	control := base
	control.Referral = Referral{Kind: "internal"}
	control.Status = "checked_in"
	for _, x := range []BoardBooking{self, b, boardBooking(failed, "2026-12-18"), boardBooking(control, "2026-12-18")} {
		c.add(x)
	}
	if c != (BoardCounts{Total: 4, BPJS: 2, BPJSWithSEP: 1, BPJSWithoutSEP: 1, Other: 2, Waiting: 3, CheckedIn: 1}) {
		t.Fatalf("counts wrong: %+v", c)
	}
	if boardBooking(control, "2026-12-18").Visit != "control" {
		t.Fatal("internal referral must be a control visit")
	}

	f := boardFilter{Payer: "bpjs"}
	if self.matches(f) || !b.matches(f) {
		t.Fatal("payer filter wrong")
	}
	if !self.matches(boardFilter{Payer: "all", Query: "ar-1"}) || self.matches(boardFilter{Payer: "all", Query: "zzz"}) {
		t.Fatal("text filter wrong")
	}
}

func TestBoardQueuePicksFurthestStage(t *testing.T) {
	if boardQueue(nil) != nil {
		t.Fatal("no ticket expected")
	}
	q := boardQueue([]QueueTicket{
		{ID: "reg", Stage: "registration", Number: "A001", Status: "finished", Version: 3},
		{ID: "doc", Stage: "doctor", Number: "D002", Status: "waiting", Version: 1},
		{ID: "cli", Stage: "clinic", Number: "P003", Status: "finished", Version: 4},
	})
	if q == nil || q.TicketID != "doc" || q.Number != "D002" || q.Status != "waiting" || q.Version != 1 {
		t.Fatalf("queue %+v", q)
	}
}
