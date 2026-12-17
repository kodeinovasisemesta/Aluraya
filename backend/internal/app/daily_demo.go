package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"aluraya/backend/internal/modules/care"
	careapi "aluraya/backend/internal/modules/care/api"
	"aluraya/backend/internal/modules/frontdesk"
	"aluraya/backend/internal/modules/identity"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/mpi"
	peopleapi "aluraya/backend/internal/modules/people/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

const dailyAction = "DEMO_CONSULT"

type dailyCheck struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Ready  bool   `json:"ready"`
	Detail string `json:"detail"`
}

type dailyDemo struct {
	Date         string        `json:"date"`
	ScheduleID   string        `json:"schedule_id,omitempty"`
	ScheduleCode string        `json:"schedule_code,omitempty"`
	PatientMRN   string        `json:"patient_mrn,omitempty"`
	BookingID    string        `json:"booking_id,omitempty"`
	EncounterID  string        `json:"encounter_id,omitempty"`
	Checks       []dailyCheck  `json:"checks"`
	Services     *demoServices `json:"services,omitempty"`
}

func (d *dailyDemo) check(key, label string, ready bool, yes, no string) {
	detail := yes
	if !ready {
		detail = no
	}
	d.Checks = append(d.Checks, dailyCheck{key, label, ready, detail})
}

func dailyDemoAllowed(p identityapi.Principal) bool {
	if p.RoleCode != "admin" || p.Role != "admin" || p.Email != "admin.test@aluraya.local" {
		return false
	}
	for _, grant := range []string{"frontdesk.schedule.write", "frontdesk.read", "frontdesk.write", "care.assign", "care.read", "emr.read", "mpi.read", "finance.read", "billing.read", "supply.read", "revenue.read"} {
		if !p.HasPermission(grant) {
			return false
		}
	}
	return true
}

// Local to the synthetic outpatient fixture. No caller-supplied IDs, dates,
// prices, cash, patient attributes or grants are accepted.
func registerDailyDemo(mux *http.ServeMux, db *gorm.DB, access identityapi.Access, cfg identity.Config) {
	if cfg.Environment != "development" || !cfg.LocalDemoPasswordOnly {
		return
	}
	mux.Handle("POST /api/v1/frontdesk/daily-demo", access.Require("frontdesk.schedule.write")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-store")
		fail := func(status int, code, msg string) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": msg}})
		}
		p, ok := identityapi.PrincipalFromContext(r.Context())
		if !ok || !dailyDemoAllowed(p) {
			fail(403, "DEMO_FORBIDDEN", "Persiapan demo hanya untuk administrator demo lokal dengan akses lengkap.")
			return
		}
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256))
		var params map[string]json.RawMessage
		if media != "application/json" || err != nil || json.Unmarshal(body, &params) != nil || params == nil || len(params) > 0 {
			fail(400, "DEMO_INPUT", "Kirim objek JSON kosong untuk menyiapkan demo hari ini.")
			return
		}
		demo, err := prepareDailyDemo(r.Context(), db, p, time.Now)
		if err != nil {
			var issue demoConflict
			if errors.As(err, &issue) {
				fail(409, "DEMO_CONFLICT", issue.Error())
			} else {
				fail(503, "DEMO_UNAVAILABLE", "Persiapan demo gagal. Periksa layanan lokal lalu ulangi.")
			}
			return
		}
		_ = json.NewEncoder(w).Encode(demo)
	})))
}

type demoConflict string

func (e demoConflict) Error() string { return string(e) }

var demoZone = time.FixedZone("WIB", 7*60*60)

func dailyWindow(now time.Time) (time.Time, time.Time) {
	now = now.In(demoZone)
	start := now.Add(15 * time.Second).Truncate(time.Second)
	end := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, demoZone)
	return start, end
}

type demoStaff struct{ DoctorID, NurseID, NurseUserID string }

func prepareDailyDemo(ctx context.Context, db *gorm.DB, p identityapi.Principal, clock func() time.Time) (dailyDemo, error) {
	var d dailyDemo
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Follow Care's lock order, which also serializes schedule changes and
		// check-ins. Every creation uses the owning service in this transaction.
		if err := careapi.LockFacility(ctx, tx, p.FacilityID); err != nil {
			return err
		}
		now := clock().In(demoZone)
		d.Date = now.Format(time.DateOnly)
		d.ScheduleCode = "DEMO_" + now.Format("20060102")
		var staff demoStaff
		q := tx.Raw(`SELECT doc.id AS doctor_id, nurse.id AS nurse_id, nurse.user_id AS nurse_user_id
			FROM people.staff doc
			JOIN people.staff nurse ON nurse.facility_id=doc.facility_id
			JOIN iam.users du ON du.facility_id=doc.facility_id AND du.id=doc.user_id
			JOIN iam.users nu ON nu.facility_id=nurse.facility_id AND nu.id=nurse.user_id
			WHERE doc.facility_id=? AND doc.employee_code='DEMO_DOC' AND doc.active
			AND nurse.employee_code='DEMO_NURSE' AND nurse.active
			AND du.email='dokter.test@aluraya.local' AND nu.email='perawat.test@aluraya.local'
			AND du.active AND nu.active`, p.FacilityID).Scan(&staff)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return demoConflict("Periksa akun serta tautan staf DEMO_DOC dan DEMO_NURSE di data demo rawat jalan.")
		}

		desk := frontdesk.New(tx, frontdesk.Ports{ResolveUnit: resolveFrontdeskUnit, ResolveDoctor: resolveFrontdeskDoctor})
		schedule, err := d.ensureSchedule(ctx, tx, p, staff, desk, now)
		if err != nil {
			return err
		}
		d.ScheduleID = schedule.ID
		d.check("schedule", "Jadwal dokter", true, d.ScheduleCode+" terbit hingga "+schedule.EndsAt.Add(-time.Second).In(demoZone).Format("15:04")+" WIB.", "")

		if err = ensureDemoNurse(ctx, tx, p, staff, desk, now, schedule.EndsAt); err != nil {
			return err
		}
		d.check("nurse", "Shift perawat", true, "Penugasan perawat aktif untuk sesi konsultasi.", "")
		if err = d.choosePatient(tx, p, schedule); err != nil {
			return err
		}
		if err = d.readiness(tx, p, now); err != nil {
			return err
		}
		if !clock().Before(schedule.EndsAt) {
			return demoConflict("Sesi berakhir saat persiapan. Ulangi untuk tanggal WIB yang baru.")
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "frontdesk.daily_demo.prepared", ObjectType: "frontdesk.schedule", ObjectID: schedule.ID, RequestID: httpserver.RequestID(ctx), Outcome: "success"})
	})
	if err != nil {
		return dailyDemo{}, err
	}
	return d, nil
}

func (d *dailyDemo) ensureSchedule(ctx context.Context, tx *gorm.DB, p identityapi.Principal, staff demoStaff, desk *frontdesk.Service, now time.Time) (frontdesk.Schedule, error) {
	start, end := dailyWindow(now)
	var item frontdesk.Schedule
	query := tx.Where("facility_id=? AND lower(code)=lower(?)", p.FacilityID, d.ScheduleCode).Limit(1).Find(&item)
	if query.Error != nil {
		return item, query.Error
	}
	if query.RowsAffected > 0 {
		// A suspended or cancelled schedule is a deliberate decision. Never
		// republish, overwrite or replace it from the demo shortcut.
		if item.DoctorStaffID != staff.DoctorID || item.UnitID != p.UnitID || item.ActionCode != dailyAction || item.Status != "published" || item.StartsAt.In(demoZone).Format(time.DateOnly) != d.Date || item.EndsAt.After(end) || !item.EndsAt.After(now) {
			return item, demoConflict("Kode jadwal demo sudah digunakan atau sesi telah berakhir. Periksa Jadwal & cuti.")
		}
		if _, err := resolveFrontdeskDoctor(ctx, tx, p.FacilityID, staff.DoctorID, p.UnitID, dailyAction, item.StartsAt, item.EndsAt); err != nil {
			return item, demoConflict("Periksa kewenangan dokter dan masa berlaku tindakan DEMO_CONSULT.")
		}
		var leaves int64
		if err := tx.Model(&frontdesk.Leave{}).Where("facility_id=? AND doctor_staff_id=? AND status='active' AND starts_at<? AND ends_at>?", p.FacilityID, staff.DoctorID, item.EndsAt, item.StartsAt).Count(&leaves).Error; err != nil {
			return item, err
		}
		if leaves != 0 {
			return item, demoConflict("Dokter sedang cuti pada sesi demo. Periksa Jadwal & cuti.")
		}
		return item, nil
	}
	if end.Sub(now) < time.Minute {
		return item, demoConflict("Hari pelayanan hampir berakhir. Siapkan demo kembali setelah pukul 00.00 WIB.")
	}
	const reason = "Persiapan sesi rawat jalan sintetis untuk demo lokal."
	req := httpserver.RequestID(ctx)
	item, err := desk.CreateSchedule(ctx, p, frontdesk.ScheduleInput{Code: d.ScheduleCode, Name: "DEMO Poli Rawat Jalan", DoctorStaffID: staff.DoctorID, UnitID: p.UnitID, ActionCode: dailyAction, StartsAt: start, EndsAt: end, Quota: 50, Reason: reason}, req)
	if err != nil {
		return item, demoConflict("Jadwal gagal dibuat. Periksa unit, tindakan DEMO_CONSULT dan kewenangan dokter.")
	}
	item, err = desk.TransitionSchedule(ctx, p, item.ID, "publish", frontdesk.ScheduleAction{Version: item.Version, Reason: reason}, req)
	if err != nil {
		return item, demoConflict("Jadwal belum dapat diterbitkan. Periksa jadwal dokter yang bertumpuk atau cuti.")
	}
	return item, nil
}

func ensureDemoNurse(ctx context.Context, tx *gorm.DB, p identityapi.Principal, staff demoStaff, desk *frontdesk.Service, now, end time.Time) error {
	var shifts []care.Assignment
	if err := tx.Where("facility_id=? AND unit_id=? AND user_id=? AND shift_end>? AND shift_start<?", p.FacilityID, p.UnitID, staff.NurseUserID, now, end).Find(&shifts).Error; err != nil {
		return err
	}
	for _, v := range shifts {
		if v.Status == "active" && v.StaffID == staff.NurseID && v.ActionCode == dailyAction && !v.ShiftStart.After(now) && !v.ShiftEnd.Before(end) {
			if _, err := peopleapi.ValidateCareNurse(ctx, tx, p.FacilityID, v.UserID, v.StaffID, p.UnitID, dailyAction, now); err != nil {
				return demoConflict("Periksa kewenangan perawat demo untuk konsultasi rawat jalan.")
			}
			return nil
		}
	}
	if len(shifts) > 0 {
		return demoConflict("Shift perawat bertumpuk, dicabut atau tidak mencakup sesi. Periksa Penugasan shift dan kewenangan.")
	}
	patients := mpi.New(tx)
	nursing := care.New(tx, care.Ports{Encounters: desk, MPIIdentitySnapshots: patients, MPIReferences: patients, AuthorizeNurse: peopleapi.ValidateCareNurse, AuthorizeDoctor: peopleapi.ValidateClinicalDoctor})
	key, err := audit.NewID()
	if err != nil {
		return err
	}
	_, _, err = nursing.CreateAssignment(ctx, p, care.AssignmentInput{Action: care.Action{IdempotencyKey: key, Reason: "Penugasan perawat demo rawat jalan lokal.", EvidenceRef: "DEMO-" + now.Format("20060102")}, UserID: staff.NurseUserID, StaffID: staff.NurseID, UnitID: p.UnitID, ActionCode: dailyAction, ShiftStart: now, ShiftEnd: end})
	if err != nil {
		return demoConflict("Shift belum dapat dibuat. Periksa penugasan dan kewenangan perawat demo.")
	}
	return nil
}
