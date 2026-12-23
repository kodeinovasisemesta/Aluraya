package frontdesk

import (
	"context"
	"net/http"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Waktu layanan rawat jalan (I2). Every time comes from a recorded action; a
// time nobody recorded stays empty and is reported as such, never estimated.

// VisitTimeReader adds the times owned by other modules (prescription,
// pharmacy, billing). It is wired by the application.
type VisitTimeReader func(ctx context.Context, tx *gorm.DB, facility string, encounters []string, times map[string]*frontdeskapi.VisitTimes) error

// SetVisitTimes wires the reader for times outside the front desk.
func (s *Service) SetVisitTimes(fn VisitTimeReader) { s.visitTimes = fn }

const (
	timeRecorded = "recorded"
	timePending  = "pending"
	timeMissing  = "missing"
	timeNone     = "none" // the step does not apply to this visit
)

type VisitPoint struct {
	Key   string     `json:"key"`
	State string     `json:"state"`
	At    *time.Time `json:"at,omitempty"`
}

type VisitSpan struct {
	Key     string `json:"key"`
	State   string `json:"state"`
	Minutes *int   `json:"minutes,omitempty"`
	seconds float64
}

type VisitTimeline struct {
	Points []VisitPoint `json:"points"`
	Waits  []VisitSpan  `json:"waits"`
}

// waitKeys is the display order of waits; the last one spans the whole visit.
var waitKeys = []string{"desk", "nurse", "doctor", "pharmacy", "medicine", "cashier", "total"}

// visitClosed reports whether missing queue times can no longer be recorded.
func visitClosed(serviceDate, today, administrative string) bool {
	return serviceDate < today || administrative != "registered"
}

func visitPoints(t frontdeskapi.VisitTimes, closed, past bool) []VisitPoint {
	queue := []VisitPoint{
		{Key: "arrived", At: t.ArrivedAt}, {Key: "registered", At: t.RegisteredAt},
		{Key: "desk_called", At: t.DeskCalledAt}, {Key: "desk_started", At: t.DeskStartedAt}, {Key: "desk_finished", At: t.DeskFinishedAt},
		{Key: "nurse_called", At: t.NurseCalledAt}, {Key: "nurse_started", At: t.NurseStartedAt}, {Key: "nurse_finished", At: t.NurseFinishedAt},
		{Key: "doctor_called", At: t.DoctorCalledAt}, {Key: "doctor_started", At: t.DoctorStartedAt}, {Key: "doctor_finished", At: t.DoctorFinishedAt},
	}
	// The queue is sequential: a later recorded step means this one was skipped.
	later := closed
	for i := len(queue) - 1; i >= 0; i-- {
		switch {
		case queue[i].At != nil:
			queue[i].State, later = timeRecorded, true
		case later:
			queue[i].State = timeMissing
		default:
			queue[i].State = timePending
		}
	}
	point := func(key string, at *time.Time, applies, lost bool) VisitPoint {
		switch {
		case !applies:
			return VisitPoint{Key: key, State: timeNone}
		case at != nil:
			return VisitPoint{Key: key, State: timeRecorded, At: at}
		case lost:
			return VisitPoint{Key: key, State: timeMissing}
		}
		return VisitPoint{Key: key, State: timePending}
	}
	rx := t.Prescriptions > 0
	handed := t.MedicineHandedAt
	if !t.PharmacyDone() {
		handed = nil // part of the medicine is still being prepared
	}
	cash := t.Payment == "awaiting_payment" || (t.Payment == "paid" && t.PaidAt != nil)
	return append(queue,
		point("prescribed", t.PrescribedAt, rx, false),
		point("pharmacy_accepted", t.PharmacyAcceptedAt, rx, past),
		// Every case cancelled: there is no medicine to wait for.
		point("medicine_handed", handed, rx && !(t.PharmacyDone() && t.MedicineHandedAt == nil), past),
		point("billed", t.BilledAt, t.BilledAt != nil, false),
		point("paid", t.PaidAt, cash, false),
	)
}

// visitTimeline derives the points and waits shown for one visit. closed means
// queue buttons can no longer be pressed; past means the service day is over.
func visitTimeline(t frontdeskapi.VisitTimes, serviceDate, today, administrative string) VisitTimeline {
	past := serviceDate < today
	points := visitPoints(t, visitClosed(serviceDate, today, administrative), past)
	at := map[string]VisitPoint{}
	for _, p := range points {
		at[p.Key] = p
	}
	span := func(key, from, to string) VisitSpan {
		a, b := at[from], at[to]
		out := VisitSpan{Key: key, State: timePending}
		switch {
		case a.State == timeNone || b.State == timeNone:
			out.State = timeNone
		case a.State == timeMissing || b.State == timeMissing:
			out.State = timeMissing
		case a.At != nil && b.At != nil:
			d := b.At.Sub(*a.At)
			if d < 0 {
				out.State = timeMissing
				break
			}
			m := int(d.Round(time.Minute) / time.Minute)
			out.State, out.Minutes, out.seconds = timeRecorded, &m, d.Seconds()
		}
		return out
	}
	cashier := span("cashier", "billed", "paid")
	// A bill settled on a later day is not time spent waiting at the cashier.
	if cashier.State == timeRecorded && wfDate(*t.PaidAt) != wfDate(*t.BilledAt) {
		cashier = VisitSpan{Key: "cashier", State: timeNone}
	}
	return VisitTimeline{Points: points, Waits: []VisitSpan{
		span("desk", "arrived", "desk_called"),
		span("nurse", "desk_finished", "nurse_called"),
		span("doctor", "nurse_finished", "doctor_called"),
		span("pharmacy", "prescribed", "pharmacy_accepted"),
		span("medicine", "pharmacy_accepted", "medicine_handed"),
		cashier,
		span("total", "arrived", "doctor_finished"),
	}}
}

// Incomplete reports whether any applicable wait cannot be computed.
func (t VisitTimeline) Incomplete() bool {
	for _, w := range t.Waits {
		if w.State == timeMissing {
			return true
		}
	}
	return false
}

// readVisitTimes loads the recorded times of outpatient visits.
func (s *Service) readVisitTimes(ctx context.Context, tx *gorm.DB, facility string, encounters []string) (map[string]*frontdeskapi.VisitTimes, error) {
	times := map[string]*frontdeskapi.VisitTimes{}
	if len(encounters) == 0 {
		return times, nil
	}
	tx = tx.WithContext(ctx)
	var visits []struct {
		ID           string
		RegisteredAt time.Time
		ArrivedAt    *time.Time
	}
	if e := tx.Raw(`SELECT e.id, e.registered_at, b.arrived_at FROM frontdesk.encounters e
		JOIN frontdesk.bookings b ON b.facility_id=e.facility_id AND b.id=e.booking_id
		WHERE e.facility_id=? AND e.id IN ?`, facility, encounters).Scan(&visits).Error; e != nil {
		return nil, e
	}
	for _, v := range visits {
		registered := v.RegisteredAt
		times[v.ID] = &frontdeskapi.VisitTimes{RegisteredAt: &registered, ArrivedAt: v.ArrivedAt}
	}
	// called_at and started_at are overwritten when a skipped patient is called
	// again, so the first call and start come from the history.
	var tickets []struct {
		EncounterID string
		Stage       string
		Called      *time.Time
		Started     *time.Time
		Finished    *time.Time
	}
	if e := tx.Raw(`SELECT t.encounter_id, t.stage, t.finished_at AS finished,
			min(h.occurred_at) FILTER (WHERE h.action='call') AS called,
			min(h.occurred_at) FILTER (WHERE h.action='start') AS started
		FROM frontdesk.queue_tickets t
		LEFT JOIN frontdesk.queue_history h ON h.facility_id=t.facility_id AND h.ticket_id=t.id AND h.action IN ('call','start')
		WHERE t.facility_id=? AND t.encounter_id IN ? GROUP BY t.id`, facility, encounters).Scan(&tickets).Error; e != nil {
		return nil, e
	}
	for _, q := range tickets {
		t := times[q.EncounterID]
		if t == nil {
			continue
		}
		switch q.Stage {
		case "registration":
			t.DeskCalledAt, t.DeskStartedAt, t.DeskFinishedAt = q.Called, q.Started, q.Finished
		case "clinic":
			t.NurseCalledAt, t.NurseStartedAt, t.NurseFinishedAt = q.Called, q.Started, q.Finished
		case "doctor":
			t.DoctorCalledAt, t.DoctorStartedAt, t.DoctorFinishedAt = q.Called, q.Started, q.Finished
		}
	}
	if s.visitTimes == nil {
		return times, nil
	}
	return times, s.visitTimes(ctx, tx, facility, encounters, times)
}

// arriveBooking records that the patient is at the hospital, before check-in.
// The time is the server's; it cannot be entered, changed or filled in later.
func (s *Service) arriveBooking(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in MutationInput, request string) (Booking, error) {
	item, e := s.lockBooking(ctx, tx, p.FacilityID, id)
	if e != nil {
		return Booking{}, e
	}
	if e = fdVersion(item.Version, in.Version); e != nil {
		return Booking{}, e
	}
	if item.Status != "booked" && item.Status != "confirmed" {
		return Booking{}, fdConflict("Kedatangan hanya dicatat untuk booking aktif sebelum check-in.")
	}
	if item.ArrivedAt != nil {
		return Booking{}, fdConflict("Jam datang pasien sudah tercatat dan tidak dapat diubah.")
	}
	now := s.now()
	if item.ServiceDate != wfDate(now) {
		return Booking{}, fdConflict("Kedatangan hanya dicatat pada tanggal layanan.")
	}
	if e = tx.Model(&item).Updates(map[string]any{"arrived_at": now, "arrived_by": p.ID, "version": item.Version + 1, "updated_by": p.ID, "updated_at": now}).Error; e != nil {
		return Booking{}, e
	}
	item = Booking{}
	if e = tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
		return Booking{}, e
	}
	if e = s.recordBooking(ctx, tx, item, "arrived", p.ID); e != nil {
		return Booking{}, e
	}
	return item, s.event(ctx, tx, p, "frontdesk.booking.arrived", "frontdesk_booking", item.ID, request)
}

func (s *Service) arriveBookingHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in MutationInput
	if !fdDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.wfHTTP(w, r, p, "booking."+id+".arrive", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		return s.arriveBooking(r.Context(), tx, p, id, in, requestID(r))
	})
}

// BoardWait is where the patient is now and since when (I3). Minutes are left
// to the reader's clock; no threshold or judgement is attached.
type BoardWait struct {
	Stage string    `json:"stage"` // checkin, desk, nurse, doctor, pharmacy or cashier
	State string    `json:"state"` // waiting, called, serving or skipped
	Since time.Time `json:"since"`
}

var queueStageWait = map[string]string{"registration": "desk", "clinic": "nurse", "doctor": "doctor"}

// currentWait picks one step. A patient who is being called or served is there.
// Otherwise a prescription or bill in progress wins over a queue ticket nobody
// moved, because it is the later recorded fact.
func currentWait(t frontdeskapi.VisitTimes, ticket *QueueTicket) *BoardWait {
	since := func(stage, state string, at *time.Time) *BoardWait {
		if at == nil {
			return nil
		}
		return &BoardWait{Stage: stage, State: state, Since: *at}
	}
	if ticket != nil {
		stage := queueStageWait[ticket.Stage]
		switch ticket.Status {
		case "called":
			return since(stage, "called", ticket.CalledAt)
		case "serving":
			return since(stage, "serving", ticket.StartedAt)
		}
	}
	switch {
	case t.PrescribedAt != nil && !t.PharmacyDone():
		if t.PharmacyAcceptedAt == nil {
			return since("pharmacy", "waiting", t.PrescribedAt)
		}
		return since("pharmacy", "serving", t.PharmacyAcceptedAt)
	case t.Payment == "awaiting_payment":
		return since("cashier", "waiting", t.BilledAt)
	case t.Payment != "" || t.PharmacyDone() || ticket == nil:
		return nil
	}
	stage := queueStageWait[ticket.Stage]
	switch ticket.Status {
	case "skipped":
		return since(stage, "skipped", ticket.SkippedAt)
	case "waiting":
		// The desk wait began when the patient came, if that was recorded.
		if ticket.Stage == "registration" && t.ArrivedAt != nil {
			return since(stage, "waiting", t.ArrivedAt)
		}
		return since(stage, "waiting", &ticket.CreatedAt)
	}
	return nil
}

// boardWaits fills the current wait of today's active visits.
func (s *Service) boardWaits(ctx context.Context, tx *gorm.DB, facility string, encounters []string, tickets map[string][]QueueTicket) (map[string]*BoardWait, error) {
	var active []string
	if len(encounters) > 0 {
		if e := tx.WithContext(ctx).Model(&Encounter{}).Where("facility_id=? AND id IN ? AND administrative_status='registered'", facility, encounters).Pluck("id", &active).Error; e != nil {
			return nil, e
		}
	}
	times, e := s.readVisitTimes(ctx, tx, facility, active)
	if e != nil {
		return nil, e
	}
	out := map[string]*BoardWait{}
	for id, t := range times {
		out[id] = currentWait(*t, furthestTicket(tickets[id]))
	}
	return out, nil
}
