package people

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) registerAttendance(mux *http.ServeMux, access identityapi.Access) {
	route := func(method, path, permission string, handler func(http.ResponseWriter, *http.Request, identityapi.Principal)) {
		mux.Handle(method+" /api/v1/people/"+path, access.Require("people.attendance."+permission)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := principal(w, r)
			if !ok {
				return
			}
			if !p.HasPermission("people.attendance.read") || !p.MFAEnabled || !p.MFAAuthenticated {
				failure(w, attendanceDenied("Gunakan akun SDM atau payroll dengan verifikasi dua langkah."))
				return
			}
			handler(w, r, p)
		})))
	}
	for _, resource := range []string{"attendance-assignments", "shifts", "shifts/{id}/history"} {
		route("GET", resource, "read", func(w http.ResponseWriter, r *http.Request, p identityapi.Principal) {
			s.listAttendance(w, r, p, resource)
		})
	}
	route("POST", "shifts", "write", s.changeShift("request"))
	route("POST", "shifts/{id}/record", "write", s.changeShift("record"))
	for _, action := range []string{"approve", "reject"} {
		route("POST", "shifts/{id}/"+action, "review", s.changeShift(action))
	}
}

func attendanceDenied(message string) error { return &problem{403, "ATTENDANCE_FORBIDDEN", message} }

type attendanceAssignment struct {
	AssignmentID   string     `json:"assignment_id"`
	StaffID        string     `json:"staff_id"`
	EmployeeCode   string     `json:"employee_code"`
	StaffName      string     `json:"staff_name"`
	UnitID         string     `json:"unit_id"`
	UnitName       string     `json:"unit_name"`
	EffectiveFrom  time.Time  `json:"effective_from"`
	EffectiveUntil *time.Time `json:"effective_until"`
}

// ShiftHistory carries the time values effective at one immutable decision.
type ShiftHistory struct {
	Version          int64      `json:"version"`
	ActorID          string     `json:"actor_id"`
	Action           string     `json:"action"`
	Status           string     `json:"status"`
	AttendanceStatus string     `json:"attendance_status"`
	ClockIn          *time.Time `json:"clock_in"`
	ClockOut         *time.Time `json:"clock_out"`
	PaidMinutes      int        `json:"paid_minutes"`
	OvertimeMinutes  int        `json:"overtime_minutes"`
	Reason           string     `json:"reason"`
	EvidenceRef      string     `json:"evidence_ref"`
	CreatedAt        time.Time  `json:"created_at"`
}

type shiftRow struct {
	ShiftHistory
	ID           string    `json:"id"`
	StaffID      string    `json:"staff_id"`
	EmployeeCode string    `json:"employee_code"`
	StaffName    string    `json:"staff_name"`
	AssignmentID string    `json:"assignment_id"`
	UnitID       string    `json:"unit_id"`
	UnitName     string    `json:"unit_name"`
	StartsAt     time.Time `json:"starts_at"`
	EndsAt       time.Time `json:"ends_at"`
	CreatedBy    string    `json:"created_by"`
	Locked       bool      `json:"locked"`
	SubmittedBy  string    `json:"submitted_by,omitempty" gorm:"-"`
	CanReview    bool      `json:"can_review" gorm:"-"`
	CanRecord    bool      `json:"can_record" gorm:"-"`
	StaffUserID  string    `json:"-"`
}

func (row *shiftRow) permissions(p identityapi.Principal) {
	if row.Status == "pending" || row.Status == "requested" {
		row.SubmittedBy = row.ActorID
		row.CanReview = !row.Locked && p.HasPermission("people.attendance.review") && row.ActorID != p.ID && row.StaffUserID != p.ID
	}
	row.CanRecord = !row.Locked && p.HasPermission("people.attendance.write") && (row.Status == "published" || row.Status == "approved")
}

const shiftHistoryColumns = `e.version,e.actor_id,e.action,e.status,e.attendance_status,e.clock_in,e.clock_out,
 e.paid_minutes,e.overtime_minutes,e.reason,e.evidence_ref,e.created_at`
const attendanceNames = `st.employee_code,st.name AS staff_name,n.name AS unit_name`

func assignmentQuery(tx *gorm.DB, facility string) *gorm.DB {
	return tx.Table("people.assignments AS a").
		Select("a.id AS assignment_id,a.staff_id,a.unit_id,a.effective_from,a.effective_until,"+attendanceNames).
		Joins("JOIN people.staff st ON st.facility_id=a.facility_id AND st.id=a.staff_id").
		Joins("JOIN master.organization_nodes n ON n.facility_id=a.facility_id AND n.id=a.unit_id").
		Where("a.facility_id=? AND st.active AND a.active AND n.active AND n.kind='unit'", facility)
}

func shiftQuery(tx *gorm.DB, facility string, historical bool) *gorm.DB {
	table := "people.current_shifts AS e"
	if historical {
		table = "people.shift_events AS e"
	}
	return tx.Table(table).
		Select(shiftHistoryColumns+","+attendanceNames+`,e.shift_id AS id,e.staff_id,e.assignment_id,e.unit_id,e.starts_at,e.ends_at,
   e.created_by,st.user_id AS staff_user_id,l.facility_id IS NOT NULL AS locked`).
		Joins("JOIN people.staff st ON st.facility_id=e.facility_id AND st.id=e.staff_id").
		Joins("JOIN master.organization_nodes n ON n.facility_id=e.facility_id AND n.id=e.unit_id").
		Joins("LEFT JOIN people.payroll_locks l ON l.facility_id=e.facility_id AND l.period_start=date_trunc('month',e.work_date::timestamp)::date").
		Where("e.facility_id=?", facility)
}

func (s *Service) listAttendance(w http.ResponseWriter, r *http.Request, p identityapi.Principal, resource string) {
	q := r.URL.Query()
	limit, offset := 50, 0
	var err error
	if q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
	}
	if err == nil && q.Has("offset") {
		offset, err = strconv.Atoi(q.Get("offset"))
	}
	term, staff := strings.TrimSpace(q.Get("q")), q.Get("staff_id")
	id, status, month := q.Get("id"), q.Get("status"), q.Get("month")
	if resource == "shifts/{id}/history" {
		id = r.PathValue("id")
	}
	if err != nil || limit < 1 || limit > 100 || offset < 0 || offset > 100000 || len(term) > 120 || strings.ContainsRune(term, 0) ||
		staff != "" && !uuid.MatchString(staff) || id != "" && !uuid.MatchString(id) {
		failure(w, invalid("Periksa filter, nomor halaman dan pencarian data shift."))
		return
	}
	var from time.Time
	if month != "" {
		if from, err = time.Parse("2006-01", month); err != nil || from.Year() < 1 {
			failure(w, invalid("Gunakan bulan dengan format YYYY-MM."))
			return
		}
	}
	switch status {
	case "", "all", "requested", "published", "pending", "approved", "rejected":
	default:
		failure(w, invalid("Status shift tidak dikenal."))
		return
	}
	var items any
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if resource == "shifts/{id}/history" {
			rows := []ShiftHistory{}
			err := tx.Table("people.shift_events AS e").Select(shiftHistoryColumns).
				Where("e.facility_id=? AND e.shift_id=?", p.FacilityID, id).Order("e.version DESC").Limit(limit).Offset(offset).Find(&rows).Error
			if err != nil {
				return err
			}
			if len(rows) == 0 && offset == 0 {
				return gorm.ErrRecordNotFound
			}
			items = rows
		} else {
			var db *gorm.DB
			if resource == "attendance-assignments" {
				db = assignmentQuery(tx, p.FacilityID).Order("st.name,n.name,a.id")
				if id != "" {
					db = db.Where("a.id=?", id)
				}
			} else {
				db = shiftQuery(tx, p.FacilityID, false).Order("e.starts_at DESC,e.shift_id")
				if id != "" {
					db = db.Where("e.shift_id=?", id)
				}
				if month != "" {
					db = db.Where("e.work_date>=? AND e.work_date<?", from.Format(time.DateOnly), from.AddDate(0, 1, 0).Format(time.DateOnly))
				}
				if status != "" && status != "all" {
					db = db.Where("e.status=?", status)
				}
			}
			if staff != "" {
				db = db.Where("st.id=?", staff)
			}
			if term != "" {
				db = db.Where("strpos(lower(concat_ws(' ',st.employee_code,st.name,n.name)),lower(?))>0", term)
			}
			db = db.Limit(limit).Offset(offset)
			if resource == "attendance-assignments" {
				rows := []attendanceAssignment{}
				if e := db.Find(&rows).Error; e != nil {
					return e
				}
				items = rows
			} else {
				rows := []shiftRow{}
				if e := db.Find(&rows).Error; e != nil {
					return e
				}
				for i := range rows {
					rows[i].permissions(p)
				}
				items = rows
			}
		}
		return s.event(r, tx, p, "people.attendance.read", strings.SplitN(resource, "/", 2)[0], id)
	})
	if err != nil {
		failure(w, err)
		return
	}
	response(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}

type shiftInput struct {
	IdempotencyKey   string     `json:"idempotency_key"`
	Reason           string     `json:"reason"`
	EvidenceRef      string     `json:"evidence_ref"`
	AssignmentID     string     `json:"assignment_id"`
	StartsAt         time.Time  `json:"starts_at"`
	EndsAt           time.Time  `json:"ends_at"`
	Version          int64      `json:"version"`
	AttendanceStatus string     `json:"attendance_status"`
	ClockIn          *time.Time `json:"clock_in"`
	ClockOut         *time.Time `json:"clock_out"`
}

func shiftInterval(start, end time.Time) bool {
	return start.Year() >= 1 && end.Year() <= 9999 && !start.IsZero() && end.After(start) && end.Sub(start) <= 24*time.Hour &&
		start.Equal(start.Truncate(time.Minute)) && end.Equal(end.Truncate(time.Minute))
}

func (in *shiftInput) validate(action, id string) error {
	in.Reason = strings.TrimSpace(in.Reason)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	for _, value := range []string{in.Reason, in.EvidenceRef} {
		if n := utf8.RuneCountInString(value); n < 10 || n > 200 || strings.ContainsRune(value, 0) {
			return invalid("Alasan dan referensi bukti harus 10–200 karakter.")
		}
	}
	if !text(in.IdempotencyKey, 8, 128) || strings.ContainsRune(in.IdempotencyKey, 0) {
		return invalid("Kunci idempotensi tidak valid.")
	}
	if action == "request" {
		if !uuid.MatchString(in.AssignmentID) || !shiftInterval(in.StartsAt, in.EndsAt) || in.Version != 0 {
			return invalid("Pilih penugasan dan jam shift sampai menit, paling lama 24 jam.")
		}
	} else if !uuid.MatchString(id) || in.Version < 1 || in.AssignmentID != "" || !in.StartsAt.IsZero() || !in.EndsAt.IsZero() {
		return invalid("ID dan versi shift diperlukan. Jadwal tidak dapat diubah di sini.")
	}
	if action != "record" {
		if in.AttendanceStatus != "" || in.ClockIn != nil || in.ClockOut != nil {
			return invalid("Masukkan jam hadir saat mencatat presensi.")
		}
		return nil
	}
	switch in.AttendanceStatus {
	case "present":
		if in.ClockIn == nil || in.ClockOut == nil || !shiftInterval(*in.ClockIn, *in.ClockOut) {
			return invalid("Jam masuk dan keluar harus sampai menit dan berjarak maksimal 24 jam.")
		}
	case "leave", "absent":
		if in.ClockIn != nil || in.ClockOut != nil {
			return invalid("Kosongkan jam masuk dan keluar untuk izin, cuti atau tidak hadir.")
		}
	default:
		return invalid("Pilih status kehadiran.")
	}
	return nil
}

func shiftFailure(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.ConstraintName {
		case "attendance_locked":
			err = conflict("Periode sudah dikunci untuk payroll.")
		case "attendance_assignment":
			err = conflict("Staf dan penugasan harus aktif serta mencakup seluruh jam shift dan lembur.")
		case "attendance_overlap":
			err = conflict("Shift atau lembur bertabrakan dengan jadwal lain staf ini.")
		}
	}
	failure(w, err)
}

func (s *Service) changeShift(action string) func(http.ResponseWriter, *http.Request, identityapi.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p identityapi.Principal) {
		var in shiftInput
		if !decode(w, r, &in) {
			return
		}
		id := r.PathValue("id")
		if err := in.validate(action, id); err != nil {
			failure(w, err)
			return
		}
		payload, err := json.Marshal([]any{action, id, in})
		if err != nil {
			failure(w, invalid("Data shift tidak valid."))
			return
		}
		digest := sha256.Sum256(payload)
		var result shiftRow
		replay := false
		err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended('people-payroll:'||?::text,0))", p.FacilityID).Error; e != nil {
				return e
			}
			var prior struct {
				ShiftID     string
				Version     int64
				PayloadHash []byte
			}
			found := tx.Table("people.shift_events").Select("shift_id,version,payload_hash").Where(
				"facility_id=? AND actor_id=? AND idempotency_key=?", p.FacilityID, p.ID, in.IdempotencyKey).Limit(1).Find(&prior)
			if found.Error != nil {
				return found.Error
			}
			if found.RowsAffected == 1 {
				if !bytes.Equal(prior.PayloadHash, digest[:]) {
					return conflict("Kunci sudah dipakai untuk permintaan lain.")
				}
				replay = true
				return shiftQuery(tx, p.FacilityID, true).Where("e.shift_id=? AND e.version=?", prior.ShiftID, prior.Version).Take(&result).Error
			}
			var row shiftRow
			if action == "request" {
				var assignment attendanceAssignment
				if e := assignmentQuery(tx, p.FacilityID).Where("a.id=?", in.AssignmentID).Take(&assignment).Error; e != nil {
					return e
				}
				shiftID, e := auditID()
				if e != nil {
					return e
				}
				row = shiftRow{ID: shiftID, AssignmentID: assignment.AssignmentID, StaffID: assignment.StaffID,
					UnitID: assignment.UnitID, StartsAt: in.StartsAt, EndsAt: in.EndsAt, CreatedBy: p.ID}
			} else {
				// Keep staff-to-login linkage stable while checking independent review.
				if e := shiftQuery(tx, p.FacilityID, false).Where("e.shift_id=?", id).
					Clauses(clause.Locking{Strength: "SHARE", Table: clause.Table{Name: "st"}}).Take(&row).Error; e != nil {
					return e
				}
				if e := checkVersion(row.Version, in.Version); e != nil {
					return e
				}
				if row.Locked {
					return conflict("Periode sudah dikunci untuk payroll.")
				}
				if action == "record" {
					if row.Status != "published" && row.Status != "approved" {
						return conflict("Presensi memerlukan shift terbit tanpa usulan yang tertunda.")
					}
					if in.AttendanceStatus == "present" &&
						(in.ClockOut.After(s.now()) || !in.ClockIn.Before(row.EndsAt) || !in.ClockOut.After(row.StartsAt)) {
						return invalid("Jam hadir harus beririsan dengan shift dan tidak boleh di masa mendatang.")
					}
					if in.AttendanceStatus == "absent" && row.EndsAt.After(s.now()) {
						return invalid("Catat ketidakhadiran setelah shift berakhir.")
					}
				} else {
					if row.Status != "requested" && row.Status != "pending" {
						return conflict("Tidak ada usulan yang menunggu pemeriksaan.")
					}
					if row.ActorID == p.ID || row.StaffUserID == p.ID {
						return attendanceDenied("Pemeriksa harus berbeda dari pengaju dan staf terkait.")
					}
				}
			}
			err := tx.Exec(`INSERT INTO people.shift_events (shift_id,facility_id,version,assignment_id,staff_id,unit_id,
     starts_at,ends_at,action,created_by,actor_id,reason,evidence_ref,idempotency_key,payload_hash,
     attendance_status,clock_in,clock_out) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				row.ID, p.FacilityID, row.Version+1, row.AssignmentID, row.StaffID, row.UnitID, row.StartsAt, row.EndsAt,
				action, row.CreatedBy, p.ID, in.Reason, in.EvidenceRef, in.IdempotencyKey, digest[:], in.AttendanceStatus, in.ClockIn, in.ClockOut).Error
			if err != nil {
				return err
			}
			if err = shiftQuery(tx, p.FacilityID, false).Where("e.shift_id=?", row.ID).Take(&result).Error; err != nil {
				return err
			}
			return s.event(r, tx, p, "people.shift."+action, "shift", row.ID)
		})
		if err != nil {
			shiftFailure(w, err)
			return
		}
		result.permissions(p)
		status := http.StatusCreated
		if replay {
			status = http.StatusOK
		}
		response(w, status, map[string]any{"item": result, "replayed": replay})
	}
}
