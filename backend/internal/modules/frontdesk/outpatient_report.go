package frontdesk

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"aluraya/backend/internal/platform/printing"
	"gorm.io/gorm"
)

// Laporan harian rawat jalan (I4): counts per clinic, doctor and payer, and
// waits per stage. It carries no patient name, record number or clinical data.
const (
	outpatientReportDays  = 31
	outpatientReportLimit = 10000
)

type ReportCounts struct {
	Bookings   int `json:"bookings"`
	Visits     int `json:"visits"`     // checked in and not cancelled
	Finished   int `json:"finished"`   // of those, finished by the doctor
	Cancelled  int `json:"cancelled"`  // booking or visit cancelled
	NoShow     int `json:"no_show"`    // marked absent
	NotCome    int `json:"not_come"`   // no check-in, not cancelled or absent
	Incomplete int `json:"incomplete"` // visits with a wait that cannot be computed
}

type ReportGroup struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Counts ReportCounts `json:"counts"`
}

// ReportWait summarises one wait. Missing visits are counted, never averaged.
type ReportWait struct {
	Key     string `json:"key"`
	Count   int    `json:"count"`
	Average *int   `json:"average_minutes,omitempty"`
	Median  *int   `json:"median_minutes,omitempty"`
	Longest *int   `json:"longest_minutes,omitempty"`
	Missing int    `json:"missing"`
	Pending int    `json:"pending"`
}

type ReportVisit struct {
	Date        string         `json:"date"`
	Unit        string         `json:"unit"`
	Doctor      string         `json:"doctor"`
	Payer       string         `json:"payer"`
	Status      string         `json:"status"` // visit, cancelled, no_show or not_come
	EncounterID string         `json:"encounter_id,omitempty"`
	Timeline    *VisitTimeline `json:"timeline,omitempty"`
}

type OutpatientReport struct {
	From        string        `json:"from"`
	To          string        `json:"to"`
	GeneratedAt time.Time     `json:"generated_at"`
	Totals      ReportCounts  `json:"totals"`
	Units       []ReportGroup `json:"units"`
	Doctors     []ReportGroup `json:"doctors"`
	Payers      []ReportGroup `json:"payers"`
	Waits       []ReportWait  `json:"waits"`
	Visits      []ReportVisit `json:"visits"`
}

type reportRow struct {
	ServiceDate    string
	UnitID         string
	UnitName       string
	DoctorID       string
	DoctorName     string
	PayerID        string
	PayerName      string
	Status         string
	EncounterID    *string
	Administrative *string
}

func reportStatus(r reportRow) string {
	switch {
	case r.Status == "cancelled" || (r.Administrative != nil && *r.Administrative == "cancelled"):
		return "cancelled"
	case r.EncounterID != nil:
		return "visit"
	case r.Status == "no_show":
		return "no_show"
	}
	return "not_come"
}

func (c *ReportCounts) add(status string, line *VisitTimeline, finished bool) {
	c.Bookings++
	switch status {
	case "visit":
		c.Visits++
		if finished {
			c.Finished++
		}
		if line != nil && line.Incomplete() {
			c.Incomplete++
		}
	case "cancelled":
		c.Cancelled++
	case "no_show":
		c.NoShow++
	default:
		c.NotCome++
	}
}

type reportGroups struct {
	rows  map[string]*ReportGroup
	order []string
}

func (g *reportGroups) add(id, name, status string, line *VisitTimeline, finished bool) {
	if g.rows == nil {
		g.rows = map[string]*ReportGroup{}
	}
	row := g.rows[id]
	if row == nil {
		row = &ReportGroup{ID: id}
		g.rows[id] = row
		g.order = append(g.order, id)
	}
	if name != "" {
		row.Name = name // the latest name used in the period
	}
	row.Counts.add(status, line, finished)
}

func (g *reportGroups) list() []ReportGroup {
	out := make([]ReportGroup, 0, len(g.order))
	for _, id := range g.order {
		out = append(out, *g.rows[id])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Counts.Bookings != out[j].Counts.Bookings {
			return out[i].Counts.Bookings > out[j].Counts.Bookings
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func summariseWait(key string, seconds []float64, missing, pending int) ReportWait {
	out := ReportWait{Key: key, Count: len(seconds), Missing: missing, Pending: pending}
	if len(seconds) == 0 {
		return out
	}
	sort.Float64s(seconds)
	sum := 0.0
	for _, v := range seconds {
		sum += v
	}
	minutes := func(v float64) *int { m := int(math.Round(v / 60)); return &m }
	n := len(seconds)
	middle := seconds[n/2]
	if n%2 == 0 {
		middle = (seconds[n/2-1] + middle) / 2
	}
	out.Average, out.Median, out.Longest = minutes(sum/float64(n)), minutes(middle), minutes(seconds[n-1])
	return out
}

func parseReportRange(r *http.Request, today string) (string, string, error) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if from == "" {
		from = today
	}
	if to == "" {
		to = from
	}
	a, e1 := time.Parse("2006-01-02", from)
	b, e2 := time.Parse("2006-01-02", to)
	if e1 != nil || e2 != nil {
		return "", "", fdInvalid("Tanggal laporan harus YYYY-MM-DD.")
	}
	if b.Before(a) {
		return "", "", fdInvalid("Tanggal akhir tidak boleh sebelum tanggal awal.")
	}
	if to > today {
		return "", "", fdInvalid("Tanggal laporan tidak boleh melewati hari ini.")
	}
	if b.Sub(a) >= outpatientReportDays*24*time.Hour {
		return "", "", fdInvalid("Rentang laporan paling lama 31 hari.")
	}
	return from, to, nil
}

func (s *Service) OutpatientReport(ctx context.Context, tx *gorm.DB, facility, from, to string) (OutpatientReport, error) {
	today := wfDate(s.now())
	out := OutpatientReport{From: from, To: to, GeneratedAt: s.now(), Waits: []ReportWait{}, Visits: []ReportVisit{}}
	var rows []reportRow
	if e := tx.WithContext(ctx).Raw(`SELECT b.service_date, b.unit_id, COALESCE(b.schedule_snapshot #>> '{unit_snapshot,name}', '') AS unit_name,
			b.doctor_staff_id AS doctor_id, COALESCE(b.schedule_snapshot #>> '{doctor_snapshot,name}', '') AS doctor_name,
			COALESCE(b.coverage_snapshot #>> '{guarantor,id}', '') AS payer_id,
			COALESCE(NULLIF(b.coverage_snapshot #>> '{guarantor,name}', ''), 'Umum / pribadi') AS payer_name,
			b.status, b.encounter_id, e.administrative_status AS administrative
		FROM frontdesk.bookings b
		LEFT JOIN frontdesk.encounters e ON e.facility_id=b.facility_id AND e.id=b.encounter_id
		WHERE b.facility_id=? AND b.service_date BETWEEN ? AND ?
		ORDER BY b.service_date, b.created_at, b.id LIMIT ?`, facility, from, to, outpatientReportLimit+1).Scan(&rows).Error; e != nil {
		return out, e
	}
	if len(rows) > outpatientReportLimit {
		return out, fdInvalid("Data melebihi 10.000 booking; persempit rentang tanggal.")
	}
	ids := []string{}
	for _, r := range rows {
		if reportStatus(r) == "visit" {
			ids = append(ids, *r.EncounterID)
		}
	}
	times, e := s.readVisitTimes(ctx, tx, facility, ids)
	if e != nil {
		return out, e
	}
	var units, doctors, payers reportGroups
	seconds, missing, pending := map[string][]float64{}, map[string]int{}, map[string]int{}
	for _, r := range rows {
		status := reportStatus(r)
		visit := ReportVisit{Date: r.ServiceDate, Unit: r.UnitName, Doctor: r.DoctorName, Payer: r.PayerName, Status: status}
		finished := false
		if status == "visit" {
			visit.EncounterID = *r.EncounterID
			if t := times[*r.EncounterID]; t != nil {
				line := visitTimeline(*t, r.ServiceDate, today, *r.Administrative)
				visit.Timeline, finished = &line, t.DoctorFinishedAt != nil
				for _, w := range line.Waits {
					switch w.State {
					case timeRecorded:
						seconds[w.Key] = append(seconds[w.Key], w.seconds)
					case timeMissing:
						missing[w.Key]++
					case timePending:
						pending[w.Key]++
					}
				}
			}
		}
		out.Totals.add(status, visit.Timeline, finished)
		units.add(r.UnitID, r.UnitName, status, visit.Timeline, finished)
		doctors.add(r.DoctorID, r.DoctorName, status, visit.Timeline, finished)
		payers.add(r.PayerID, r.PayerName, status, visit.Timeline, finished)
		out.Visits = append(out.Visits, visit)
	}
	for _, key := range waitKeys {
		out.Waits = append(out.Waits, summariseWait(key, seconds[key], missing[key], pending[key]))
	}
	out.Units, out.Doctors, out.Payers = units.list(), doctors.list(), payers.list()
	return out, nil
}

// reportObjectID gives one report range a stable identity, so prints of the
// same range share one numbering.
func reportObjectID(facility, from, to string) string {
	sum := sha256.Sum256([]byte("outpatient_report:" + strings.ToLower(facility) + ":" + from + ":" + to))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x80
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func (s *Service) outpatientReportHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	from, to, e := parseReportRange(r, wfDate(s.now()))
	if e != nil {
		fdFailure(w, e)
		return
	}
	var report OutpatientReport
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		if report, e = s.OutpatientReport(r.Context(), tx, p.FacilityID, from, to); e != nil {
			return e
		}
		return s.event(r.Context(), tx, p, "frontdesk.outpatient_report.read", "outpatient_report", reportObjectID(p.FacilityID, from, to), requestID(r))
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, http.StatusOK, report)
}

func (s *Service) printOutpatientReportHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	from, to, e := parseReportRange(r, wfDate(s.now()))
	if e != nil {
		fdFailure(w, e)
		return
	}
	copies, e := printing.DecodeCopies(r)
	if errors.Is(e, printing.ErrCopies) {
		fdFailure(w, fdInvalid("Jumlah salinan 1–20."))
		return
	}
	var receipt printing.Receipt
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		receipt, e = printing.Record(r.Context(), tx, p.FacilityID, p.ID, "outpatient_report", reportObjectID(p.FacilityID, from, to), requestID(r), copies, s.now())
		return e
	})
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, http.StatusCreated, receipt)
}
