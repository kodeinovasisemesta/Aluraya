package frontdesk

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// The outpatient board is a read-only view of one service day: every doctor
// with a published schedule that day, the bookings on it and payer counts.
// It reads only booking/schedule snapshots; it records nothing.
const outpatientBoardLimit = 500

type BoardAge struct {
	Years  int `json:"years"`
	Months int `json:"months"`
	Days   int `json:"days"`
}

type BoardBooking struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
	// ArrivedAt is when the desk recorded that the patient came (I2).
	ArrivedAt           *time.Time `json:"arrived_at,omitempty"`
	PatientID           string     `json:"patient_id"`
	PatientName         string     `json:"patient_name"`
	MRN                 string     `json:"mrn"`
	Sex                 string     `json:"sex"`
	Age                 *BoardAge  `json:"age,omitempty"`
	UnitID              string     `json:"unit_id"`
	UnitName            string     `json:"unit_name"`
	Payer               string     `json:"payer"` // bpjs or other
	PayerName           string     `json:"payer_name"`
	SEPReference        string     `json:"sep_reference,omitempty"`
	SEPVerified         bool       `json:"sep_externally_verified"`
	Visit               string     `json:"visit"` // self, control or referral
	Status              string     `json:"status"`
	Priority            string     `json:"priority"`
	EncounterID         *string    `json:"encounter_id"`
	ScheduleStartsAt    time.Time  `json:"schedule_starts_at"`
	CreatedAt           time.Time  `json:"created_at"`
	VerificationPending bool       `json:"verification_pending"`
	// Queue is the visit's current queue ticket (A1), for calling from the board.
	Queue *BoardQueue `json:"queue,omitempty"`
	// Wait is where the patient waits now (I3); sent for today only.
	Wait *BoardWait `json:"wait,omitempty"`
	// Stages is the visit's progress (A2); absent before check-in.
	Stages *frontdeskapi.VisitStages `json:"stages,omitempty"`
	// Complaint is the latest chief complaint (A4), sent only on the nurse board.
	Complaint *BoardComplaint `json:"complaint,omitempty"`
}

type BoardComplaint struct {
	Names []string `json:"names"`
	Note  string   `json:"note"`
}

type BoardQueue struct {
	TicketID string `json:"ticket_id"`
	Stage    string `json:"stage"`
	Number   string `json:"number"`
	Status   string `json:"status"`
	Version  int64  `json:"version"`
}

// BoardStageReader fills clinical and payment stages of checked-in visits. It
// is wired by the application after the clinical modules exist.
type BoardStageReader func(ctx context.Context, tx *gorm.DB, facility string, encounters []string, stages map[string]*frontdeskapi.VisitStages) error

// SetBoardStages wires the stage reader for the outpatient board.
func (s *Service) SetBoardStages(fn BoardStageReader) { s.boardStages = fn }

// DutyUnitReader lists the units where a user is on care duty now (A3).
type DutyUnitReader func(ctx context.Context, tx *gorm.DB, facility, user string, now time.Time) ([]frontdeskapi.DutyUnit, error)

// SetDutyUnits wires the duty reader used by the nurse view of the board.
func (s *Service) SetDutyUnits(fn DutyUnitReader) { s.dutyUnits = fn }

var queueStageOrder = map[string]int{"registration": 0, "clinic": 1, "doctor": 2}

// boardQueue picks the ticket of the furthest stage; finished or cancelled
// tickets of an earlier stage give way to the next one.
func boardQueue(tickets []QueueTicket) *BoardQueue {
	best := furthestTicket(tickets)
	if best == nil {
		return nil
	}
	return &BoardQueue{TicketID: best.ID, Stage: best.Stage, Number: best.Number, Status: best.Status, Version: best.Version}
}

func furthestTicket(tickets []QueueTicket) *QueueTicket {
	var best *QueueTicket
	for i := range tickets {
		t := &tickets[i]
		if best == nil || queueStageOrder[t.Stage] > queueStageOrder[best.Stage] {
			best = t
		}
	}
	return best
}

type BoardDoctor struct {
	StaffID  string         `json:"doctor_staff_id"`
	Name     string         `json:"name"`
	Units    []string       `json:"units"`
	Quota    int            `json:"quota"`
	StartsAt time.Time      `json:"starts_at"`
	EndsAt   time.Time      `json:"ends_at"`
	Bookings []BoardBooking `json:"bookings"`
	Counts   BoardCounts    `json:"counts"`
}

type BoardCounts struct {
	Total            int `json:"total"`
	BPJS             int `json:"bpjs"`
	BPJSWithSEP      int `json:"bpjs_with_sep_reference"`
	BPJSWithoutSEP   int `json:"bpjs_without_sep_reference"`
	Other            int `json:"other"`
	Waiting          int `json:"waiting"`
	CheckedIn        int `json:"checked_in"`
	NoShowOrCanceled int `json:"no_show_or_cancelled"`
}

type boardFilter struct {
	Date   string
	Doctor string
	Payer  string
	Query  string
	// Scope "nurse" limits the board to units where the user is on duty (A3).
	Scope string
}

func parseBoardFilter(r *http.Request, today string) (boardFilter, error) {
	q := r.URL.Query()
	f := boardFilter{Date: q.Get("date"), Doctor: strings.ToLower(q.Get("doctor_staff_id")), Payer: q.Get("payer"), Query: strings.TrimSpace(q.Get("q")), Scope: q.Get("scope")}
	if f.Date == "" {
		f.Date = today
	}
	if d, e := time.Parse("2006-01-02", f.Date); e != nil || d.Format("2006-01-02") != f.Date {
		return f, fdInvalid("Tanggal papan tidak valid.")
	}
	if f.Doctor != "" && !fdUUID.MatchString(f.Doctor) {
		return f, fdInvalid("Dokter tidak valid.")
	}
	switch f.Payer {
	case "", "all":
		f.Payer = "all"
	case "bpjs", "other":
	default:
		return f, fdInvalid("Penjamin harus all, bpjs atau other.")
	}
	switch f.Scope {
	case "":
		f.Scope = "all"
	case "all", "nurse":
	default:
		return f, fdInvalid("Cakupan papan harus all atau nurse.")
	}
	if n := utf8.RuneCountInString(f.Query); n == 1 || n > 80 {
		return f, fdInvalid("Pencarian 2–80 karakter.")
	}
	return f, nil
}

// boardAge returns whole years, months and days between birth and the service day.
func boardAge(birth, on string) *BoardAge {
	b, e1 := time.Parse("2006-01-02", birth)
	d, e2 := time.Parse("2006-01-02", on)
	if e1 != nil || e2 != nil || b.After(d) {
		return nil
	}
	y, m, day := d.Year()-b.Year(), int(d.Month())-int(b.Month()), d.Day()-b.Day()
	if day < 0 {
		m--
		day += time.Date(d.Year(), d.Month(), 0, 0, 0, 0, 0, time.UTC).Day()
	}
	if m < 0 {
		y--
		m += 12
	}
	return &BoardAge{Years: y, Months: m, Days: day}
}

func boardVisit(kind string) string {
	switch kind {
	case "internal":
		return "control"
	case "external":
		return "referral"
	}
	return "self"
}

func (c *BoardCounts) add(b BoardBooking) {
	c.Total++
	if b.Payer == "bpjs" {
		c.BPJS++
		if b.SEPReference != "" {
			c.BPJSWithSEP++
		} else {
			c.BPJSWithoutSEP++
		}
	} else {
		c.Other++
	}
	switch b.Status {
	case "checked_in":
		c.CheckedIn++
	case "no_show", "cancelled":
		c.NoShowOrCanceled++
	default:
		c.Waiting++
	}
}

func boardBooking(row Booking, day string) BoardBooking {
	var patient struct {
		Canonical struct {
			ID, MRN, Sex, Name string
			BirthDate          string `json:"birth_date"`
		} `json:"canonical"`
	}
	var schedule struct {
		StartsAt     time.Time `json:"starts_at"`
		UnitSnapshot struct {
			Name string `json:"name"`
		} `json:"unit_snapshot"`
	}
	var coverage struct {
		Guarantor *struct {
			Kind, Name string
		} `json:"guarantor"`
	}
	_ = json.Unmarshal(row.PatientSnapshot, &patient)
	_ = json.Unmarshal(row.ScheduleSnapshot, &schedule)
	_ = json.Unmarshal(row.CoverageSnapshot, &coverage)
	b := BoardBooking{ID: row.ID, Version: row.Version, ArrivedAt: row.ArrivedAt, PatientID: row.CanonicalPatientID, PatientName: patient.Canonical.Name, MRN: patient.Canonical.MRN, Sex: patient.Canonical.Sex, Age: boardAge(patient.Canonical.BirthDate, day),
		UnitID: row.UnitID, UnitName: schedule.UnitSnapshot.Name, Payer: "other", PayerName: "Umum / pribadi", Visit: boardVisit(row.Referral.Kind), Status: row.Status, Priority: row.Priority,
		EncounterID: row.EncounterID, ScheduleStartsAt: schedule.StartsAt, CreatedAt: row.CreatedAt, VerificationPending: row.Verification.Status == "pending" || row.Verification.Status == ""}
	if coverage.Guarantor != nil {
		b.PayerName = coverage.Guarantor.Name
		if coverage.Guarantor.Kind == "bpjs" {
			b.Payer = "bpjs"
		}
	}
	// A SEP reference is only what staff recorded manually. No BPJS adapter
	// exists yet, so it is never reported as externally verified.
	if b.Payer == "bpjs" && row.Verification.Status == "manual" && strings.TrimSpace(row.Verification.Reference) != "" {
		b.SEPReference = row.Verification.Reference
	}
	return b
}

func (b BoardBooking) matches(f boardFilter) bool {
	if f.Payer != "all" && b.Payer != f.Payer {
		return false
	}
	if f.Query == "" {
		return true
	}
	q := strings.ToLower(f.Query)
	return strings.Contains(strings.ToLower(b.PatientName), q) || strings.Contains(strings.ToLower(b.MRN), q)
}

func (s *Service) outpatientBoardHTTP(w http.ResponseWriter, r *http.Request) {
	s.boardHTTP(w, r, false)
}

// nurseBoardHTTP serves the board to care staff; the scope is forced to the
// units where the caller is on duty now, whatever the query says (A3).
func (s *Service) nurseBoardHTTP(w http.ResponseWriter, r *http.Request) { s.boardHTTP(w, r, true) }

func (s *Service) boardHTTP(w http.ResponseWriter, r *http.Request, nurse bool) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	f, e := parseBoardFilter(r, wfDate(s.now()))
	if e != nil {
		fdFailure(w, e)
		return
	}
	if nurse {
		f.Scope = "nurse"
	}
	result, e := s.OutpatientBoard(r.Context(), p.FacilityID, p.ID, f)
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, result)
}

func (s *Service) OutpatientBoard(ctx context.Context, facility, user string, f boardFilter) (map[string]any, error) {
	day, _ := time.ParseInLocation("2006-01-02", f.Date, workflowZone)
	var schedules []Schedule
	var bookings []Booking
	var duty []frontdeskapi.DutyUnit
	queues := map[string]*BoardQueue{}
	stages := map[string]*frontdeskapi.VisitStages{}
	waits := map[string]*BoardWait{}
	today := f.Date == wfDate(s.now())
	complaints := map[string]ChiefComplaint{}
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var units []string
		if f.Scope == "nurse" {
			if s.dutyUnits == nil {
				return fdInvalid("Papan perawat belum tersedia.")
			}
			var e error
			if duty, e = s.dutyUnits(ctx, tx, facility, user, s.now()); e != nil || len(duty) == 0 {
				return e
			}
			for _, u := range duty {
				units = append(units, u.ID)
			}
		}
		q := tx.Where("facility_id=? AND status='published' AND starts_at<? AND ends_at>?", facility, day.Add(24*time.Hour), day)
		if f.Doctor != "" {
			q = q.Where("doctor_staff_id=?", f.Doctor)
		}
		if units != nil {
			q = q.Where("unit_id IN ?", units)
		}
		if e := q.Order("starts_at,id").Limit(outpatientBoardLimit + 1).Find(&schedules).Error; e != nil {
			return e
		}
		b := tx.Where("facility_id=? AND service_date=?", facility, f.Date)
		if f.Doctor != "" {
			b = b.Where("doctor_staff_id=?", f.Doctor)
		}
		if units != nil {
			b = b.Where("unit_id IN ?", units)
		}
		if e := b.Order("created_at,id").Limit(outpatientBoardLimit + 1).Find(&bookings).Error; e != nil || len(bookings) > outpatientBoardLimit {
			return e
		}
		if e := s.boardProgress(ctx, tx, facility, bookings, queues, stages, waits, today); e != nil || f.Scope != "nurse" {
			return e
		}
		encounters := []string{}
		for _, b := range bookings {
			if b.EncounterID != nil {
				encounters = append(encounters, *b.EncounterID)
			}
		}
		var e error
		complaints, e = LatestComplaints(ctx, tx, facility, encounters)
		return e
	})
	if e != nil {
		return nil, e
	}
	if len(schedules) > outpatientBoardLimit || len(bookings) > outpatientBoardLimit {
		return nil, fdInvalid("Data hari ini melebihi 500; pilih dokter untuk mempersempit papan.")
	}
	doctors := map[string]*BoardDoctor{}
	order := []string{}
	doctorOf := func(id string) *BoardDoctor {
		d := doctors[id]
		if d == nil {
			d = &BoardDoctor{StaffID: id, Bookings: []BoardBooking{}, Units: []string{}}
			doctors[id] = d
			order = append(order, id)
		}
		return d
	}
	for _, sc := range schedules {
		var doc struct{ Name string }
		var unit struct{ Name string }
		_ = json.Unmarshal(sc.DoctorSnapshot, &doc)
		_ = json.Unmarshal(sc.UnitSnapshot, &unit)
		d := doctorOf(sc.DoctorStaffID)
		if d.Name == "" {
			d.Name = doc.Name
		}
		if unit.Name != "" && !boardHas(d.Units, unit.Name) {
			d.Units = append(d.Units, unit.Name)
		}
		d.Quota += sc.Quota
		if d.StartsAt.IsZero() || sc.StartsAt.Before(d.StartsAt) {
			d.StartsAt = sc.StartsAt
		}
		if sc.EndsAt.After(d.EndsAt) {
			d.EndsAt = sc.EndsAt
		}
	}
	var summary BoardCounts
	for _, row := range bookings {
		b := boardBooking(row, f.Date)
		if row.EncounterID != nil {
			b.Queue, b.Stages, b.Wait = queues[*row.EncounterID], stages[*row.EncounterID], waits[*row.EncounterID]
			if c, ok := complaints[*row.EncounterID]; ok {
				b.Complaint = &BoardComplaint{Names: []string{}, Note: c.Note}
				for _, item := range c.Items {
					b.Complaint.Names = append(b.Complaint.Names, item.Name)
				}
			}
		}
		if today && row.EncounterID == nil && row.ArrivedAt != nil && (row.Status == "booked" || row.Status == "confirmed") {
			b.Wait = &BoardWait{Stage: "checkin", State: "waiting", Since: *row.ArrivedAt}
		}
		summary.add(b)
		d := doctorOf(row.DoctorStaffID)
		if d.Name == "" {
			var sc struct {
				DoctorSnapshot struct{ Name string } `json:"doctor_snapshot"`
			}
			_ = json.Unmarshal(row.ScheduleSnapshot, &sc)
			d.Name = sc.DoctorSnapshot.Name
		}
		if b.UnitName != "" && !boardHas(d.Units, b.UnitName) {
			d.Units = append(d.Units, b.UnitName)
		}
		d.Counts.add(b)
		if b.matches(f) {
			d.Bookings = append(d.Bookings, b)
		}
	}
	list := make([]BoardDoctor, 0, len(order))
	for _, id := range order {
		d := doctors[id]
		sort.SliceStable(d.Bookings, func(i, j int) bool { return boardRank(d.Bookings[i]) < boardRank(d.Bookings[j]) })
		list = append(list, *d)
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	if f.Scope == "nurse" && duty == nil {
		duty = []frontdeskapi.DutyUnit{}
	}
	return map[string]any{"date": f.Date, "payer": f.Payer, "q": f.Query, "scope": f.Scope, "duty_units": duty, "summary": summary, "doctors": list,
		"sep_source": "manual_reference", "sep_note": "Referensi SEP dicatat petugas; belum ada koneksi VClaim BPJS."}, nil
}

// Waiting patients first, then those already checked in, then the rest.
func boardRank(b BoardBooking) int {
	switch b.Status {
	case "booked", "confirmed", "needs_reschedule":
		return 0
	case "checked_in":
		return 1
	}
	return 2
}

func boardHas(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// boardProgress reads queue tickets and visit stages of checked-in bookings.
func (s *Service) boardProgress(ctx context.Context, tx *gorm.DB, facility string, bookings []Booking, queues map[string]*BoardQueue, stages map[string]*frontdeskapi.VisitStages, waits map[string]*BoardWait, today bool) error {
	ids := []string{}
	for _, row := range bookings {
		if row.EncounterID != nil {
			ids = append(ids, *row.EncounterID)
			st := frontdeskapi.NewVisitStages()
			stages[*row.EncounterID] = &st
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var tickets []QueueTicket
	if e := tx.WithContext(ctx).Where("facility_id=? AND encounter_id IN ?", facility, ids).Find(&tickets).Error; e != nil {
		return e
	}
	byEncounter := map[string][]QueueTicket{}
	for _, t := range tickets {
		byEncounter[t.EncounterID] = append(byEncounter[t.EncounterID], t)
	}
	for id, list := range byEncounter {
		queues[id] = boardQueue(list)
	}
	if today {
		current, e := s.boardWaits(ctx, tx, facility, ids, byEncounter)
		if e != nil {
			return e
		}
		for id, w := range current {
			waits[id] = w
		}
	}
	if s.boardStages == nil {
		return nil
	}
	return s.boardStages(ctx, tx, facility, ids, stages)
}
