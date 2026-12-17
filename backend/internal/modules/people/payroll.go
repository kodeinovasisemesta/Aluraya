package people

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

// IDR-MIN-1 uses whole rupiah and the exact approved minutes, no floats or
// implicit tax, overtime multipliers or deductions. Rates are entered by Payroll.
const payrollFormula = "IDR-MIN-1"
const payrollMax int64 = 9_999_999_999_999_999
const payrollLimit = 1000

type PayAttendance struct {
	StaffID         string `json:"staff_id"`
	EmployeeCode    string `json:"employee_code"`
	StaffName       string `json:"staff_name"`
	ShiftCount      int    `json:"shift_count"`
	OpenCount       int    `json:"open_count"`
	PaidMinutes     int64  `json:"paid_minutes"`
	OvertimeMinutes int64  `json:"overtime_minutes"`
	ShiftVersions   string `json:"-"`
}
type PayParts struct {
	BasePay      string `json:"base_pay"`
	MinuteRate   string `json:"minute_rate"`
	OvertimeRate string `json:"overtime_rate"`
	ServiceFee   string `json:"service_fee"`
	ServiceRef   string `json:"service_ref"`
	Deductions   string `json:"deductions"`
}
type payrollEntry struct {
	StaffID string `json:"staff_id"`
	PayParts
}
type payrollLine struct {
	PayAttendance `gorm:"embedded"`
	PayParts      `gorm:"embedded"`
	Gross         string `json:"gross"`
	Net           string `json:"net"`
}
type payrollDraft struct {
	RequestKey  string         `json:"request_key"`
	Period      string         `json:"period"`
	Version     int64          `json:"version"`
	InputHash   string         `json:"input_hash"`
	EvidenceRef string         `json:"evidence_ref"`
	Lines       []payrollEntry `json:"lines"`
}
type payrollDecision struct {
	RequestKey string `json:"request_key"`
	Version    int64  `json:"version"`
	ReviewRef  string `json:"review_ref"`
}
type payrollRun struct {
	ID             string     `json:"id"`
	RunNumber      string     `json:"run_number"`
	Period         string     `json:"period"`
	Version        int64      `json:"version"`
	Status         string     `json:"status"`
	StaffCount     int        `json:"staff_count"`
	FormulaVersion string     `json:"formula_version"`
	Gross          string     `json:"gross"`
	Deductions     string     `json:"deductions"`
	Net            string     `json:"net"`
	EvidenceRef    string     `json:"evidence_ref"`
	ReviewRef      string     `json:"review_ref,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	ApprovedAt     *time.Time `json:"approved_at,omitempty"`
	Mine           bool       `json:"mine"`
}

func payPeriod(period string, now time.Time) (string, error) {
	first, e := time.Parse("2006-01", period)
	if e != nil || first.Year() < 1900 || period >= now.In(time.FixedZone("WIB", 7*3600)).Format("2006-01") {
		return "", invalid("Pilih bulan yang sudah berakhir menurut waktu Jakarta.")
	}
	return first.Format(time.DateOnly), nil
}

func payHash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func readPayInputs(tx *gorm.DB, facility, first string) ([]PayAttendance, string, error) {
	items := []PayAttendance{}
	err := tx.Raw(`SELECT a.staff_id,s.employee_code,s.name AS staff_name,
  count(*) AS shift_count,count(*) FILTER(WHERE NOT a.ready) AS open_count,
  sum(a.paid_minutes) AS paid_minutes,sum(a.overtime_minutes) AS overtime_minutes,
  jsonb_agg(jsonb_build_array(a.shift_id,a.version) ORDER BY a.shift_id)::text AS shift_versions
 FROM people.payroll_attendance a
 JOIN people.staff s ON s.facility_id=a.facility_id AND s.id=a.staff_id
 WHERE a.facility_id=? AND a.work_date>=?::date AND a.work_date<(?::date+interval '1 month')
 GROUP BY a.staff_id,s.employee_code,s.name ORDER BY s.employee_code,a.staff_id LIMIT ?`,
		facility, first, first, payrollLimit+1).Scan(&items).Error
	if err != nil {
		return nil, "", err
	}
	if len(items) > payrollLimit {
		return nil, "", conflict("Jumlah staf melebihi kapasitas satu periode payroll.")
	}
	versions := make([]string, len(items))
	for i := range items {
		versions[i] = items[i].ShiftVersions
	}
	return items, payHash([]any{facility, first, items, versions}), nil
}

func payrollQuery(tx *gorm.DB, facility, actor string) *gorm.DB {
	return tx.Table("people.payroll_runs AS r").Where("r.facility_id=?", facility).
		Select(`r.id,r.run_number,to_char(r.period_start,'YYYY-MM') AS period,r.version,r.status,r.staff_count,r.formula_version,
 r.gross::text AS gross,r.deductions::text AS deductions,r.net::text AS net,r.evidence_ref,r.review_ref,r.created_at,
 CASE WHEN r.status='approved' THEN r.reviewed_at END AS approved_at,
 EXISTS(SELECT FROM people.payroll_runs earlier WHERE earlier.facility_id=r.facility_id AND
 earlier.period_start=r.period_start AND earlier.created_by=?) AS mine`, actor)
}

// Normalize all inputs and check both multiplication and total overflow before
// performing the operation. Staying below numeric(16,0) preserves exact IDR.
func (entry *payrollEntry) calculate(hours PayAttendance) (int64, int64, error) {
	var gross, cut int64
	for _, term := range []struct {
		amount  *string
		minutes int64
	}{
		{&entry.BasePay, 1}, {&entry.MinuteRate, hours.PaidMinutes}, {&entry.OvertimeRate, hours.OvertimeMinutes}, {&entry.ServiceFee, 1}, {&entry.Deductions, 1},
	} {
		raw := *term.amount
		n, e := strconv.ParseUint(raw, 10, 64)
		if e != nil || len(raw) > 16 || n > uint64(payrollMax) || term.minutes < 0 {
			return 0, 0, invalid("Gunakan angka rupiah utuh nonnegatif untuk setiap komponen.")
		}
		*term.amount = strconv.FormatUint(n, 10)
		if term.amount == &entry.Deductions {
			cut = int64(n)
			continue
		}
		if term.minutes > 0 && int64(n) > (payrollMax-gross)/term.minutes {
			return 0, 0, invalid("Nilai komponen melebihi batas payroll.")
		}
		gross += int64(n) * term.minutes
	}
	if gross <= cut {
		return 0, 0, invalid("Gaji bersih tiap staf harus positif. Periksa komponen dan potongan.")
	}
	entry.ServiceRef = strings.ToUpper(strings.TrimSpace(entry.ServiceRef))
	if (entry.ServiceFee == "0" && entry.ServiceRef != "") || (entry.ServiceFee != "0" && (len(entry.ServiceRef) < 3 || !codePattern.MatchString(entry.ServiceRef))) {
		return 0, 0, invalid("Cantumkan nomor rekap unik 3–64 karakter hanya bila ada jasa pelayanan.")
	}
	return gross, cut, nil
}

type calculatedPay struct {
	Entry payrollEntry
	Input PayAttendance
	Gross int64
}

func buildPayRows(inputs []PayAttendance, entries []payrollEntry) ([]calculatedPay, int64, int64, error) {
	if len(entries) == 0 || len(inputs) != len(entries) {
		return nil, 0, 0, invalid("Lengkapi komponen untuk setiap staf yang memiliki shift.")
	}
	byStaff := map[string]payrollEntry{}
	for _, entry := range entries {
		byStaff[strings.ToLower(entry.StaffID)] = entry
	}
	refs := map[string]bool{}
	var gross, cut int64
	rows := make([]calculatedPay, 0, len(inputs))
	for _, input := range inputs {
		if input.OpenCount != 0 {
			return nil, 0, 0, conflict("Selesaikan seluruh pemeriksaan shift dan presensi terlebih dahulu.")
		}
		entry, ok := byStaff[input.StaffID]
		if !ok {
			return nil, 0, 0, invalid("Daftar staf ganda atau tidak sesuai presensi.")
		}
		g, c, err := entry.calculate(input)
		if err != nil {
			return nil, 0, 0, err
		}
		if gross > payrollMax-g {
			return nil, 0, 0, invalid("Total periode melebihi batas payroll.")
		}
		if entry.ServiceRef != "" {
			if refs[entry.ServiceRef] {
				return nil, 0, 0, conflict("Nomor rekap jasa pelayanan digunakan lebih dari sekali.")
			}
			refs[entry.ServiceRef] = true
		}
		gross += g
		cut += c
		rows = append(rows, calculatedPay{entry, input, g})
	}
	return rows, gross, cut, nil
}

func (s *Service) draftPayroll(tx *gorm.DB, facility, actor string, d payrollDraft) (string, error) {
	first, err := payPeriod(d.Period, s.now())
	if err != nil {
		return "", err
	}
	d.EvidenceRef = strings.TrimSpace(d.EvidenceRef)
	if n := utf8.RuneCountInString(d.EvidenceRef); n < 10 || n > 200 || strings.ContainsRune(d.EvidenceRef, 0) {
		return "", invalid("Referensi perhitungan wajib diisi 10–200 karakter.")
	}
	var last struct {
		ID, Status string
		Version    int64
	}
	if err = tx.Table("people.payroll_runs").Select("id,status,version").Where("facility_id=? AND period_start=? AND status<>'superseded'", facility, first).Scan(&last).Error; err != nil {
		return "", err
	}
	if last.Version != d.Version || last.Status == "approved" {
		return "", conflict("Payroll telah berubah atau sudah final. Muat ulang.")
	}
	inputs, digest, err := readPayInputs(tx, facility, first)
	if err != nil {
		return "", err
	}
	if digest != d.InputHash {
		return "", conflict("Presensi atau data staf berubah. Muat ulang sebelum menghitung.")
	}
	rows, gross, cut, err := buildPayRows(inputs, d.Lines)
	if err != nil {
		return "", err
	}
	if last.ID != "" {
		if err = tx.Exec("UPDATE people.payroll_runs SET status='superseded' WHERE id=?", last.ID).Error; err != nil {
			return "", err
		}
	}
	if err = tx.Exec("INSERT INTO people.payroll_locks(facility_id,period_start) VALUES (?,?) ON CONFLICT DO NOTHING", facility, first).Error; err != nil {
		return "", err
	}
	rid, err := auditID()
	if err != nil {
		return "", err
	}
	number := fmt.Sprintf("PAY-%s-%03d", strings.ReplaceAll(d.Period, "-", ""), d.Version+1)
	if err = tx.Exec(`INSERT INTO people.payroll_runs(id,facility_id,period_start,run_number,version,input_hash,formula_version,staff_count,gross,deductions,evidence_ref,created_by)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, rid, facility, first, number, d.Version+1, digest, payrollFormula, len(rows), gross, cut, d.EvidenceRef, actor).Error; err != nil {
		return "", err
	}
	for _, row := range rows {
		in, e := row.Input, row.Entry
		if err = tx.Exec(`INSERT INTO people.payroll_lines(facility_id,run_id,staff_id,employee_code,staff_name,shift_count,shift_versions,paid_minutes,overtime_minutes,base_pay,minute_rate,overtime_rate,service_fee,service_ref,deductions,gross)
   VALUES(?,?,?,?,?,?,?::jsonb,?,?,?,?,?,?,?,?,?)`, facility, rid, in.StaffID, in.EmployeeCode, in.StaffName, in.ShiftCount, in.ShiftVersions, in.PaidMinutes, in.OvertimeMinutes, e.BasePay, e.MinuteRate, e.OvertimeRate, e.ServiceFee, e.ServiceRef, e.Deductions, row.Gross).Error; err != nil {
			return "", err
		}
	}
	var reused bool
	if err = tx.Raw(`SELECT EXISTS (SELECT FROM people.payroll_lines l JOIN people.payroll_lines prior
   ON l.facility_id=prior.facility_id AND l.service_ref=prior.service_ref AND l.service_ref<>''
   JOIN people.payroll_runs r ON prior.run_id=r.id WHERE l.run_id=? AND prior.run_id<>l.run_id AND r.status IN ('draft','approved'))`, rid).Scan(&reused).Error; err != nil {
		return "", err
	}
	if reused {
		return "", conflict("Rekap jasa pelayanan telah digunakan pada periode lain.")
	}
	return rid, nil
}
