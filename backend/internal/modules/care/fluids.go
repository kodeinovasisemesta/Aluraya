package care

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	careapi "aluraya/backend/internal/modules/care/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// F2 Pemantauan cairan. A nurse on shift records each intake and output with
// its route and volume. Balance per shift and per fluid day is computed on read.
// Shifts follow the interim rule (deferred decision): pagi 07–14, sore 14–21,
// malam 21–07 WIB; a fluid day starts at 07:00 WIB.

var fluidZone = time.FixedZone("WIB", 7*3600)

var fluidRoutes = map[string]map[string]string{
	"intake": {"oral": "Oral / minum", "iv": "Infus (IV)", "enteral": "Sonde / NGT", "transfusion": "Transfusi darah", "other_in": "Lainnya"},
	"output": {"urine": "Urine", "vomit": "Muntah", "drain": "Drain", "stool": "BAB cair", "gastric": "Cairan lambung / NGT", "bleeding": "Perdarahan", "other_out": "Lainnya"},
}

var fluidVolume = regexp.MustCompile(`^\d{1,5}(?:\.\d)?$`)

type fluidShift struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Start int    `json:"start_hour"`
	End   int    `json:"end_hour"`
}

var fluidShifts = []fluidShift{{"pagi", "Pagi", 7, 14}, {"sore", "Sore", 14, 21}, {"malam", "Malam", 21, 7}}

type FluidEntry struct {
	ID                string     `json:"id"`
	FacilityID        string     `json:"-"`
	EncounterID       string     `json:"encounter_id"`
	OriginalPatientID string     `json:"original_patient_id"`
	Direction         string     `json:"direction"`
	Route             string     `json:"route"`
	VolumeML          string     `json:"volume_ml" gorm:"column:volume_ml;type:numeric(8,1)"`
	OccurredAt        time.Time  `json:"occurred_at"`
	LateReason        string     `json:"late_reason,omitempty"`
	Note              string     `json:"note,omitempty"`
	StaffID           string     `json:"staff_id"`
	AssignmentID      *string    `json:"assignment_id,omitempty"`
	Status            string     `json:"status"`
	CancelReason      string     `json:"cancel_reason,omitempty"`
	CancelledBy       *string    `json:"cancelled_by,omitempty"`
	CancelledAt       *time.Time `json:"cancelled_at,omitempty"`
	Version           int64      `json:"version"`
	CreatedBy         string     `json:"created_by"`
	CreatedAt         time.Time  `json:"created_at"`
}

func (FluidEntry) TableName() string { return "care.fluid_entries" }

type FluidInput struct {
	Action
	Direction  string    `json:"direction"`
	Route      string    `json:"route"`
	VolumeML   string    `json:"volume_ml"`
	OccurredAt time.Time `json:"occurred_at"`
	LateReason string    `json:"late_reason"`
	Note       string    `json:"note"`
}

// tenths parses a volume such as "250" or "12.5" into tenths of a millilitre.
func tenths(v string) (int64, bool) {
	if !fluidVolume.MatchString(v) {
		return 0, false
	}
	whole, frac, _ := strings.Cut(v, ".")
	n, e := strconv.ParseInt(whole, 10, 64)
	if e != nil {
		return 0, false
	}
	n *= 10
	if frac != "" {
		n += int64(frac[0] - '0')
	}
	return n, n > 0 && n <= 100000
}

func formatTenths(n int64) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	if n%10 == 0 {
		return sign + strconv.FormatInt(n/10, 10)
	}
	return sign + strconv.FormatInt(n/10, 10) + "." + strconv.FormatInt(n%10, 10)
}

// fluidDayStart returns 07:00 WIB of the fluid day containing t.
func fluidDayStart(t time.Time) time.Time {
	w := t.In(fluidZone)
	start := time.Date(w.Year(), w.Month(), w.Day(), 7, 0, 0, 0, fluidZone)
	if w.Before(start) {
		start = start.AddDate(0, 0, -1)
	}
	return start
}

func fluidShiftOf(t time.Time) string {
	h := t.In(fluidZone).Hour()
	switch {
	case h >= 7 && h < 14:
		return "pagi"
	case h >= 14 && h < 21:
		return "sore"
	}
	return "malam"
}

type fluidTotals struct {
	Intake  string `json:"intake_ml"`
	Output  string `json:"output_ml"`
	Balance string `json:"balance_ml"`
	Entries int    `json:"entries"`
}

type FluidSummary struct {
	DayStart time.Time              `json:"day_start"`
	DayEnd   time.Time              `json:"day_end"`
	Shifts   map[string]fluidTotals `json:"shifts"`
	Day      fluidTotals            `json:"day"`
}

// summarizeFluids totals recorded entries of the fluid day per shift and day.
// Cancelled entries never count.
func summarizeFluids(entries []FluidEntry, dayStart time.Time) FluidSummary {
	type acc struct {
		in, out int64
		n       int
	}
	shifts := map[string]*acc{"pagi": {}, "sore": {}, "malam": {}}
	day := &acc{}
	end := dayStart.Add(24 * time.Hour)
	for _, e := range entries {
		if e.Status != "recorded" || e.OccurredAt.Before(dayStart) || !e.OccurredAt.Before(end) {
			continue
		}
		v, ok := tenths(e.VolumeML)
		if !ok {
			continue
		}
		for _, a := range []*acc{shifts[fluidShiftOf(e.OccurredAt)], day} {
			a.n++
			if e.Direction == "intake" {
				a.in += v
			} else {
				a.out += v
			}
		}
	}
	total := func(a *acc) fluidTotals {
		return fluidTotals{Intake: formatTenths(a.in), Output: formatTenths(a.out), Balance: formatTenths(a.in - a.out), Entries: a.n}
	}
	out := FluidSummary{DayStart: dayStart, DayEnd: end, Shifts: map[string]fluidTotals{}, Day: total(day)}
	for code, a := range shifts {
		out.Shifts[code] = total(a)
	}
	return out
}

func (s *Service) registerFluids(mux *http.ServeMux, auth identityapi.Access) {
	mux.Handle("GET /api/v1/care/encounters/{id}/fluids", auth.Require("care.read")(http.HandlerFunc(s.fluidsHTTP)))
	mux.Handle("POST /api/v1/care/encounters/{id}/fluids", auth.Require("care.write")(mutation(s, s.RecordFluid)))
	mux.Handle("POST /api/v1/care/fluids/{id}/cancel", auth.Require("care.write")(mutation(s, s.CancelFluid)))
}

func (s *Service) fluidsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	start := fluidDayStart(s.now())
	if v := r.URL.Query().Get("day"); v != "" {
		d, e := time.ParseInLocation("2006-01-02", v, fluidZone)
		if e != nil {
			failure(w, invalid("Hari cairan wajib YYYY-MM-DD."))
			return
		}
		start = d.Add(7 * time.Hour)
	}
	result := map[string]any{}
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		c, e := s.ResolveContext(r.Context(), tx, p, r.PathValue("id"))
		if e != nil {
			return e
		}
		if !acuteKind(c.Encounter.EncounterKind) {
			return invalid("Pemantauan cairan dicatat pada episode IGD atau rawat inap.")
		}
		items := []FluidEntry{}
		if e = tx.Where("facility_id=? AND encounter_id=? AND occurred_at>=? AND occurred_at<?", p.FacilityID, c.Encounter.ID, start, start.Add(24*time.Hour)).
			Order("occurred_at,id").Limit(500).Find(&items).Error; e != nil {
			return e
		}
		result["items"], result["summary"], result["shifts"], result["routes"] = items, summarizeFluids(items, start), fluidShifts, fluidRoutes
		result["can_record"] = c.Profession != "doctor" && p.HasPermission("care.write")
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}

func (s *Service) RecordFluid(ctx context.Context, p identityapi.Principal, encounter string, in FluidInput) (json.RawMessage, bool, error) {
	in.Direction, in.Route, in.VolumeML = strings.TrimSpace(in.Direction), strings.TrimSpace(in.Route), strings.TrimSpace(in.VolumeML)
	in.Note, in.LateReason = strings.TrimSpace(in.Note), strings.TrimSpace(in.LateReason)
	if _, ok := fluidRoutes[in.Direction][in.Route]; !ok {
		return nil, false, invalid("Arah dan jalur cairan tidak sah.")
	}
	if _, ok := tenths(in.VolumeML); !ok {
		return nil, false, invalid("Volume cairan 0,1–10.000 ml dengan paling banyak satu desimal.")
	}
	if len(in.Note) > 500 || len(in.LateReason) > 1000 {
		return nil, false, invalid("Catatan paling banyak 500 karakter.")
	}
	in.OccurredAt = in.OccurredAt.UTC().Truncate(time.Microsecond)
	if e := s.event(in.OccurredAt, in.LateReason); e != nil {
		return nil, false, e
	}
	return s.operation(ctx, p, "fluid.record", encounter, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if c.Profession == "doctor" {
			return nil, forbidden("Cairan dicatat oleh perawat/bidan yang sedang bertugas.")
		}
		if !acuteKind(c.Encounter.EncounterKind) {
			return nil, invalid("Pemantauan cairan dicatat pada episode IGD atau rawat inap.")
		}
		if s.procedures.ValidateEncounter != nil {
			if e := s.procedures.ValidateEncounter(ctx, tx, p.FacilityID, c.Encounter.ID); e != nil {
				return nil, e
			}
		}
		if in.OccurredAt.Before(c.Encounter.RegisteredAt) {
			return nil, invalid("Waktu pencatatan tidak boleh sebelum pasien terdaftar.")
		}
		row := FluidEntry{ID: newID(), FacilityID: p.FacilityID, EncounterID: c.Encounter.ID, OriginalPatientID: c.Encounter.OriginalPatientID,
			Direction: in.Direction, Route: in.Route, VolumeML: in.VolumeML, OccurredAt: in.OccurredAt, LateReason: in.LateReason, Note: in.Note,
			StaffID: c.StaffID, Status: "recorded", Version: 1, CreatedBy: p.ID, CreatedAt: s.now()}
		if c.AssignmentID != "" {
			row.AssignmentID = &c.AssignmentID
		}
		if e := tx.Create(&row).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "fluid_entry", row.ID, "fluid-recorded", 1, row, in.Action, c.Encounter.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": row}, nil
	})
}

func (s *Service) CancelFluid(ctx context.Context, p identityapi.Principal, id string, in Action) (json.RawMessage, bool, error) {
	if !validID(id) {
		return nil, false, invalid("Catatan cairan wajib UUID.")
	}
	if !text(in.Reason, 10, 1000) {
		return nil, false, invalid("Alasan pembatalan 10–1000 karakter.")
	}
	var encounter string
	if e := s.db.WithContext(ctx).Model(&FluidEntry{}).Select("encounter_id").Where("facility_id=? AND id=?", p.FacilityID, id).Scan(&encounter).Error; e != nil {
		return nil, false, e
	}
	if encounter == "" {
		return nil, false, gorm.ErrRecordNotFound
	}
	return s.operation(ctx, p, "fluid.cancel:"+id, encounter, in, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if c.Profession == "doctor" {
			return nil, forbidden("Pembatalan catatan cairan dilakukan oleh perawat/bidan yang bertugas.")
		}
		var row FluidEntry
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=? AND encounter_id=?", p.FacilityID, id, c.Encounter.ID).Take(&row).Error; e != nil {
			return nil, e
		}
		if row.Status != "recorded" || row.Version != in.Version {
			return nil, conflict("Catatan cairan sudah dibatalkan atau versinya berubah; muat ulang.")
		}
		now := s.now()
		row.Status, row.CancelReason, row.CancelledBy, row.CancelledAt, row.Version = "cancelled", strings.TrimSpace(in.Reason), &p.ID, &now, row.Version+1
		if e := tx.Model(&FluidEntry{}).Where("facility_id=? AND id=? AND version=?", p.FacilityID, row.ID, in.Version).
			Updates(map[string]any{"status": row.Status, "cancel_reason": row.CancelReason, "cancelled_by": p.ID, "cancelled_at": now, "version": row.Version}).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "fluid_entry", row.ID, "fluid-cancelled", row.Version, row, in, c.Encounter.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": row}, nil
	})
}
