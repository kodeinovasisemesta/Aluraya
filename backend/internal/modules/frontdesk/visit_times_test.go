package frontdesk

import (
	"testing"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
)

func minuteAt(n int) *time.Time {
	v := time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC).Add(time.Duration(n) * time.Minute)
	return &v
}

func completeVisit() frontdeskapi.VisitTimes {
	return frontdeskapi.VisitTimes{ArrivedAt: minuteAt(0), RegisteredAt: minuteAt(4),
		DeskCalledAt: minuteAt(6), DeskStartedAt: minuteAt(7), DeskFinishedAt: minuteAt(10),
		NurseCalledAt: minuteAt(20), NurseStartedAt: minuteAt(21), NurseFinishedAt: minuteAt(30),
		DoctorCalledAt: minuteAt(60), DoctorStartedAt: minuteAt(61), DoctorFinishedAt: minuteAt(75)}
}

func waitsOf(v VisitTimeline) map[string]VisitSpan {
	out := map[string]VisitSpan{}
	for _, w := range v.Waits {
		out[w.Key] = w
	}
	return out
}

func TestVisitTimelineWaits(t *testing.T) {
	v := completeVisit()
	v.PrescribedAt, v.Prescriptions = minuteAt(74), 2
	v.PharmacyAcceptedAt, v.Cases, v.MedicineHandedAt = minuteAt(80), 2, minuteAt(105)
	v.BilledAt, v.PaidAt, v.Payment = minuteAt(82), minuteAt(90), "paid"
	line := visitTimeline(v, "2026-12-24", "2026-12-24", "registered")
	got := waitsOf(line)
	for key, want := range map[string]int{"desk": 6, "nurse": 10, "doctor": 30, "pharmacy": 6, "medicine": 25, "cashier": 8, "total": 75} {
		if w := got[key]; w.State != timeRecorded || w.Minutes == nil || *w.Minutes != want {
			t.Errorf("%s: %+v want %d", key, w, want)
		}
	}
	if line.Incomplete() || len(line.Waits) != len(waitKeys) {
		t.Fatalf("complete visit reported incomplete: %+v", line)
	}
	for i, key := range waitKeys {
		if line.Waits[i].Key != key {
			t.Fatalf("wait order: %+v", line.Waits)
		}
	}
	// One of two prescriptions still open: the medicine is not complete yet.
	v.OpenCases = 1
	if w := waitsOf(visitTimeline(v, "2026-12-24", "2026-12-24", "registered"))["medicine"]; w.State != timePending {
		t.Fatalf("partial medicine: %+v", w)
	}
}

func TestVisitTimelineNeverGuesses(t *testing.T) {
	// No arrival, no prescription, no bill.
	v := completeVisit()
	v.ArrivedAt = nil
	line := visitTimeline(v, "2026-12-24", "2026-12-24", "registered")
	got := waitsOf(line)
	if got["desk"].State != timeMissing || got["total"].State != timeMissing || got["desk"].Minutes != nil || !line.Incomplete() {
		t.Fatalf("missing arrival hidden: %+v", got)
	}
	if got["nurse"].State != timeRecorded || got["pharmacy"].State != timeNone || got["cashier"].State != timeNone {
		t.Fatalf("other waits: %+v", got)
	}

	// Still in progress today: pending, not missing. The same visit is
	// incomplete once the day is over or administration closed it.
	v = frontdeskapi.VisitTimes{ArrivedAt: minuteAt(0), RegisteredAt: minuteAt(4)}
	if line = visitTimeline(v, "2026-12-24", "2026-12-24", "registered"); line.Incomplete() || waitsOf(line)["desk"].State != timePending {
		t.Fatalf("running visit: %+v", line)
	}
	if !visitTimeline(v, "2026-12-24", "2026-12-25", "registered").Incomplete() || !visitTimeline(v, "2026-12-24", "2026-12-24", "completed").Incomplete() {
		t.Fatal("unused queue buttons were not reported")
	}

	// Impossible order is never shown as a negative or zero wait.
	v = completeVisit()
	v.NurseCalledAt = minuteAt(5)
	if w := waitsOf(visitTimeline(v, "2026-12-24", "2026-12-24", "registered"))["nurse"]; w.State != timeMissing {
		t.Fatalf("negative wait: %+v", w)
	}

	// Cancelled prescriptions, deposit settlement and later-day payment do not wait.
	v = completeVisit()
	v.PrescribedAt, v.Prescriptions, v.PharmacyAcceptedAt, v.Cases = minuteAt(70), 1, minuteAt(72), 1
	v.BilledAt, v.Payment = minuteAt(80), "paid"
	got = waitsOf(visitTimeline(v, "2026-12-24", "2026-12-25", "completed"))
	if got["medicine"].State != timeNone || got["cashier"].State != timeNone {
		t.Fatalf("not applicable: %+v", got)
	}
	v.PaidAt = minuteAt(80 + 24*60)
	if w := waitsOf(visitTimeline(v, "2026-12-24", "2026-12-26", "completed"))["cashier"]; w.State != timeNone {
		t.Fatalf("later-day payment counted as waiting: %+v", w)
	}
}

func TestCurrentWait(t *testing.T) {
	ticket := func(stage, status string) *QueueTicket {
		return &QueueTicket{Stage: stage, Status: status, CreatedAt: *minuteAt(10), CalledAt: minuteAt(12), StartedAt: minuteAt(13), SkippedAt: minuteAt(14)}
	}
	arrived := frontdeskapi.VisitTimes{ArrivedAt: minuteAt(2)}
	rx := frontdeskapi.VisitTimes{PrescribedAt: minuteAt(40), Prescriptions: 1}
	accepted := rx
	accepted.PharmacyAcceptedAt, accepted.Cases, accepted.OpenCases = minuteAt(45), 1, 1
	handed := accepted
	handed.OpenCases, handed.MedicineHandedAt = 0, minuteAt(60)
	owing := handed
	owing.Payment, owing.BilledAt = "awaiting_payment", minuteAt(61)
	paid := owing
	paid.Payment = "paid"
	for name, c := range map[string]struct {
		times  frontdeskapi.VisitTimes
		ticket *QueueTicket
		want   *BoardWait
	}{
		"desk since arrival":      {arrived, ticket("registration", "waiting"), &BoardWait{"desk", "waiting", *minuteAt(2)}},
		"desk since check-in":     {frontdeskapi.VisitTimes{}, ticket("registration", "waiting"), &BoardWait{"desk", "waiting", *minuteAt(10)}},
		"nurse called":            {arrived, ticket("clinic", "called"), &BoardWait{"nurse", "called", *minuteAt(12)}},
		"doctor waiting":          {arrived, ticket("doctor", "waiting"), &BoardWait{"doctor", "waiting", *minuteAt(10)}},
		"doctor skipped":          {arrived, ticket("doctor", "skipped"), &BoardWait{"doctor", "skipped", *minuteAt(14)}},
		"doctor finished":         {arrived, ticket("doctor", "finished"), nil},
		"still with doctor":       {rx, ticket("doctor", "serving"), &BoardWait{"doctor", "serving", *minuteAt(13)}},
		"pharmacy waiting":        {rx, ticket("doctor", "finished"), &BoardWait{"pharmacy", "waiting", *minuteAt(40)}},
		"unmoved ticket":          {accepted, ticket("registration", "waiting"), &BoardWait{"pharmacy", "serving", *minuteAt(45)}},
		"cashier":                 {owing, ticket("doctor", "finished"), &BoardWait{"cashier", "waiting", *minuteAt(61)}},
		"finished, ticket unused": {paid, ticket("registration", "waiting"), nil},
	} {
		got := currentWait(c.times, c.ticket)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: got %+v want %+v", name, got, c.want)
		}
	}
}
