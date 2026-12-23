package frontdesk

import (
	"net/http/httptest"
	"testing"
)

func TestReportRange(t *testing.T) {
	parse := func(query string) (string, string, error) {
		return parseReportRange(httptest.NewRequest("GET", "/x?"+query, nil), "2026-12-24")
	}
	for query, want := range map[string][2]string{
		"":                              {"2026-12-24", "2026-12-24"},
		"from=2026-12-20":               {"2026-12-20", "2026-12-20"},
		"from=2026-11-24&to=2026-12-24": {"2026-11-24", "2026-12-24"},
	} {
		if from, to, e := parse(query); e != nil || from != want[0] || to != want[1] {
			t.Errorf("%q: %s %s %v", query, from, to, e)
		}
	}
	for _, query := range []string{"from=24-12-2026", "from=2026-12-24&to=2026-12-23", "from=2026-12-25", "from=2026-11-23&to=2026-12-24", "to=2026-02-30"} {
		if _, _, e := parse(query); e == nil {
			t.Errorf("%q accepted", query)
		}
	}
}

func TestSummariseWait(t *testing.T) {
	got := summariseWait("doctor", []float64{3600, 60, 600, 1200}, 3, 1)
	if got.Count != 4 || *got.Average != 23 || *got.Median != 15 || *got.Longest != 60 || got.Missing != 3 || got.Pending != 1 {
		t.Fatalf("even: %+v", got)
	}
	if got = summariseWait("doctor", []float64{600, 60, 120}, 0, 0); *got.Median != 2 {
		t.Fatalf("odd median: %d", *got.Median)
	}
	// Nothing recorded: no average at all, instead of zero minutes.
	if got = summariseWait("doctor", nil, 5, 0); got.Average != nil || got.Median != nil || got.Longest != nil || got.Missing != 5 {
		t.Fatalf("empty: %+v", got)
	}
}

func TestReportStatusAndIdentity(t *testing.T) {
	id, cancelled, registered := "e1", "cancelled", "registered"
	for want, row := range map[string]reportRow{
		"visit":     {Status: "checked_in", EncounterID: &id, Administrative: &registered},
		"cancelled": {Status: "checked_in", EncounterID: &id, Administrative: &cancelled},
		"no_show":   {Status: "no_show"},
		"not_come":  {Status: "needs_reschedule"},
	} {
		if got := reportStatus(row); got != want {
			t.Errorf("%+v: %s want %s", row, got, want)
		}
	}
	a, b := reportObjectID("F1", "2026-12-24", "2026-12-24"), reportObjectID("f1", "2026-12-24", "2026-12-24")
	if a != b || !fdUUID.MatchString(a) || a == reportObjectID("f1", "2026-12-23", "2026-12-24") {
		t.Fatalf("report identity: %s %s", a, b)
	}
}
