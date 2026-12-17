package supply

import (
	"context"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

type equipmentCandidate struct {
	AssetID       string `json:"asset_id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	SerialNumber  string `json:"serial_number"`
	PoNumber      string `json:"po_number"`
	ReceiptNumber string `json:"receipt_number"`
}

type EquipmentDetails struct {
	Version        int64      `json:"version"`
	LocationCode   string     `json:"location_code"`
	Responsible    string     `json:"responsible"`
	MaintenanceDue string     `json:"maintenance_due"`
	CalibrationDue string     `json:"calibration_due"`
	TicketNumber   string     `json:"ticket_number"`
	WorkNumber     string     `json:"work_number"`
	WorkKind       string     `json:"work_kind"`
	Technician     string     `json:"technician"`
	StartsAt       *time.Time `json:"starts_at"`
	EndsAt         *time.Time `json:"ends_at"`
	StartedAt      *time.Time `json:"started_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	NextDue        string     `json:"next_due,omitempty"`
	Reason         string     `json:"reason"`
	EvidenceRef    string     `json:"evidence_ref"`
	CreatedAt      time.Time  `json:"created_at"`
}

type equipmentItem struct {
	EquipmentDetails `gorm:"embedded"`
	ID               string    `json:"id"`
	AssetID          string    `json:"asset_id"`
	Code             string    `json:"code"`
	Name             string    `json:"name"`
	SerialNumber     string    `json:"serial_number"`
	Modality         string    `json:"modality"`
	LocationID       string    `json:"location_id"`
	Status           string    `json:"status"`
	Available        bool      `json:"available"`
	DueSoon          bool      `json:"due_soon"`
	CanReview        bool      `json:"can_review"`
	ScheduleCount    int64     `json:"schedule_count"`
	BlockedSchedules int64     `json:"blocked_schedules"`
	StudyCount       int64     `json:"study_count"`
	BlockedStudies   int64     `json:"blocked_studies"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type equipmentEvent struct {
	EquipmentDetails `gorm:"embedded"`
	ActorID          string `json:"actor_id"`
	Action           string `json:"action"`
	Passed           *bool  `json:"passed,omitempty"`
	Approved         *bool  `json:"approved,omitempty"`
}

const detailsColumns = `version,location_code,responsible,maintenance_due::text AS maintenance_due,
 calibration_due::text AS calibration_due,ticket_number,work_number,work_kind,technician,
 starts_at,ends_at,started_at,completed_at,next_due::text AS next_due,reason,evidence_ref,created_at`

func equipmentQuery(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	// Read only aggregate impact. The equipment queue must not disclose
	// patient, case, practitioner, or visit identifiers to technicians.
	return tx.Table("supply.equipment_register e").
		Joins(`CROSS JOIN LATERAL (
   SELECT count(*) AS schedule_count,count(*) FILTER(WHERE s.equipment_blocked) AS blocked_schedules
   FROM frontdesk.schedule_info s WHERE s.facility_id=e.facility_id AND s.equipment_id=e.id
     AND s.status='published' AND s.ends_at>statement_timestamp()
 ) slots`).
		Joins(`CROSS JOIN LATERAL (
   SELECT count(*) AS study_count,count(*) FILTER(WHERE NOT supply.equipment_available(b.facility_id,b.equipment_id,b.starts_at,b.ends_at)) AS blocked_studies
   FROM diagnostics.equipment_bookings b WHERE b.facility_id=e.facility_id AND b.equipment_id=e.id AND b.ends_at>statement_timestamp()
 ) studies`).
		Select(detailsColumns+`,id,asset_id,code,name,serial_number,modality,
 location_id,status,available,due_soon,updated_at,schedule_count,blocked_schedules,study_count,blocked_studies,
 (? AND status='review' AND supply.equipment_independent(id,work_number,updated_by,?)) AS can_review`,
			p.HasPermission("supply.equipment.review"), p.ID).Where("facility_id=?", p.FacilityID)
}

func equipmentList(tx *gorm.DB, p identityapi.Principal, kind, query, equipmentID, assetID, status string, limit, offset int) (any, error) {
	if !purchaseText(query, 0, 120) || (equipmentID != "" && !uuidRE.MatchString(equipmentID)) || (assetID != "" && !uuidRE.MatchString(assetID)) {
		return nil, invalid("Periksa ID alat, ID aset dan panjang pencarian.")
	}
	if kind == "equipment/history" {
		if equipmentID == "" {
			return nil, invalid("Pilih alat.")
		}
		var exists bool
		if err := tx.Raw("SELECT EXISTS(SELECT FROM supply.equipment WHERE id=? AND facility_id=?)", equipmentID, p.FacilityID).Scan(&exists).Error; err != nil {
			return nil, err
		}
		if !exists {
			return nil, gorm.ErrRecordNotFound
		}
		rows := []equipmentEvent{}
		err := tx.Table("supply.equipment_events").Select(detailsColumns+",actor_id,action,passed,approved").
			Where("facility_id=? AND equipment_id=?", p.FacilityID, equipmentID).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error
		return rows, err
	}
	if kind == "equipment-assets" {
		q := tx.Table("supply.equipment_candidates").Where("facility_id=?", p.FacilityID)
		if assetID != "" {
			q = q.Where("asset_id=?", assetID)
		}
		if query != "" {
			q = q.Where("strpos(lower(concat_ws(' ',code,name,serial_number,po_number,receipt_number)),lower(?))>0", query)
		}
		rows := []equipmentCandidate{}
		err := q.Order("code,asset_id").Limit(limit).Offset(offset).Find(&rows).Error
		return rows, err
	}
	q := equipmentQuery(tx, p)
	if equipmentID != "" {
		q = q.Where("id=?", equipmentID)
	}
	if assetID != "" {
		q = q.Where("asset_id=?", assetID)
	}
	if query != "" {
		q = q.Where("strpos(lower(concat_ws(' ',code,name,serial_number,location_code,responsible,modality,ticket_number,work_number,technician)),lower(?))>0", query)
	}
	switch status {
	case "", "all":
	case "attention":
		q = q.Where("(NOT available OR due_soon OR status='planned')")
	case "due":
		q = q.Where("due_soon")
	case "available":
		q = q.Where("available")
	case "overdue":
		q = q.Where("least(calibration_due,maintenance_due)<=(now() AT TIME ZONE 'Asia/Jakarta')::date")
	case "review", "damaged", "working", "planned":
		q = q.Where("status=?", status)
	default:
		return nil, invalid("Filter status alat tidak dikenal.")
	}
	rows := []equipmentItem{}
	err := q.Order("available,least(maintenance_due,calibration_due),code,id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

// Validate every field against its command. In particular a repair must never
// extend calibration, and a review cannot change the submitted test result.
type equipmentCommand struct {
	IdempotencyKey string     `json:"idempotency_key"`
	Version        int64      `json:"version"`
	AssetID        string     `json:"asset_id"`
	SerialNumber   string     `json:"serial_number"`
	Modality       string     `json:"modality"`
	LocationID     string     `json:"location_id"`
	Responsible    string     `json:"responsible"`
	MaintenanceDue string     `json:"maintenance_due"`
	CalibrationDue string     `json:"calibration_due"`
	Reason         string     `json:"reason"`
	EvidenceRef    string     `json:"evidence_ref"`
	TicketNumber   string     `json:"ticket_number"`
	WorkNumber     string     `json:"work_number"`
	WorkKind       string     `json:"work_kind"`
	Technician     string     `json:"technician"`
	StartsAt       *time.Time `json:"starts_at"`
	EndsAt         *time.Time `json:"ends_at"`
	Passed         *bool      `json:"passed"`
	Approved       *bool      `json:"approved"`
	NextDue        string     `json:"next_due"`
}

func (in *equipmentCommand) validate(action string, now time.Time) error {
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	in.Reason = strings.TrimSpace(in.Reason)
	in.Responsible = strings.TrimSpace(in.Responsible)
	in.Technician = strings.TrimSpace(in.Technician)
	in.SerialNumber = strings.TrimSpace(in.SerialNumber)
	in.Modality = strings.ToUpper(strings.TrimSpace(in.Modality))
	in.WorkNumber = strings.ToUpper(strings.TrimSpace(in.WorkNumber))
	in.TicketNumber = strings.ToUpper(strings.TrimSpace(in.TicketNumber))
	if !purchaseText(in.EvidenceRef, 10, 200) {
		return invalid("Isi referensi bukti 10–200 karakter.")
	}
	future := func(s string) bool { return dateValid(s) && s > day(now) }
	if action == "register" {
		if in.Version != 0 || in.Reason != "" || !uuidRE.MatchString(in.AssetID) || !purchaseText(in.SerialNumber, 1, 100) || (in.Modality != "" && !codeRE.MatchString(in.Modality)) || !future(in.MaintenanceDue) || !future(in.CalibrationDue) {
			return invalid("Pilih kartu aset, periksa serial dan modalitas, serta isi dua tanggal jatuh tempo setelah hari ini (WIB).")
		}
		in.Reason = "Registrasi alat dan bukti kelayakan awal"
	} else if in.Version < 1 || !purchaseText(in.Reason, 10, 200) || in.AssetID != "" || in.SerialNumber != "" || in.Modality != "" || in.MaintenanceDue != "" || in.CalibrationDue != "" {
		return invalid("Periksa versi dan isi alasan 10–200 karakter. Identitas aset tidak dapat diubah.")
	}
	if action == "register" || action == "reassign" {
		if !uuidRE.MatchString(in.LocationID) || !purchaseText(in.Responsible, 2, 120) {
			return invalid("Pilih lokasi dan isi penanggung jawab 2–120 karakter.")
		}
	} else if in.LocationID != "" || in.Responsible != "" {
		return invalid("Perubahan lokasi hanya untuk penempatan alat.")
	}
	if action == "damage" {
		if !codeRE.MatchString(in.TicketNumber) {
			return invalid("Isi nomor tiket kerusakan yang valid.")
		}
	} else if in.TicketNumber != "" {
		return invalid("Nomor tiket hanya untuk laporan kerusakan.")
	}
	if action == "plan" {
		if !codeRE.MatchString(in.WorkNumber) || (in.WorkKind != "maintenance" && in.WorkKind != "calibration" && in.WorkKind != "repair") {
			return invalid("Periksa nomor dan jenis perintah kerja.")
		}
	} else if in.WorkNumber != "" || in.WorkKind != "" {
		return invalid("Nomor dan jenis perintah kerja sudah ditetapkan.")
	}
	if action == "plan" || action == "reschedule" {
		if !purchaseText(in.Technician, 2, 120) || in.StartsAt == nil || in.EndsAt == nil || !in.EndsAt.After(*in.StartsAt) || day(*in.StartsAt) < day(now) || !in.EndsAt.After(now) {
			return invalid("Isi teknisi dan interval kerja mulai hari ini atau sesudahnya, dengan akhir setelah waktu sekarang.")
		}
	} else if in.Technician != "" || in.StartsAt != nil || in.EndsAt != nil {
		return invalid("Jadwal hanya dapat diisi saat perencanaan.")
	}
	if (action == "review") != (in.Approved != nil) || (action == "complete") != (in.Passed != nil) ||
		(in.NextDue != "" && (in.Passed == nil || !*in.Passed || !future(in.NextDue))) {
		return invalid("Periksa keputusan, hasil uji dan tanggal jatuh tempo berikutnya.")
	}
	return nil
}

func (s *Service) applyEquipment(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, obj string, in equipmentCommand, req string) (any, error) {
	if err := in.validate(action, s.now()); err != nil {
		return nil, err
	}
	if action == "register" {
		obj = id()
	} else {
		if !uuidRE.MatchString(obj) {
			return nil, invalid("Periksa ID alat.")
		}
		var row equipmentItem
		if err := equipmentQuery(tx, p).Where("id=?", obj).Take(&row).Error; err != nil {
			return nil, err
		}
		if err := version(row.Version, in.Version); err != nil {
			return nil, err
		}
		if action == "review" && row.Status == "review" && !row.CanReview {
			return nil, forbidden("Pemeriksa harus berbeda dari pengaju dan pelaksana pekerjaan.")
		}
		if action == "complete" && (*in.Passed && row.WorkKind != "repair") != (in.NextDue != "") {
			return nil, invalid("Tanggal berikutnya hanya wajib untuk pemeliharaan atau kalibrasi yang lulus uji.")
		}
	}
	if in.LocationID != "" {
		if _, err := s.location(ctx, tx, p.FacilityID, in.LocationID, true); err != nil {
			return nil, err
		}
	}
	err := tx.Exec(`INSERT INTO supply.equipment_events
   (equipment_id,facility_id,version,action,actor_id,reason,evidence_ref,
    asset_id,serial_number,modality,location_id,responsible,maintenance_due,calibration_due,
    ticket_number,work_number,work_kind,technician,starts_at,ends_at,passed,approved,next_due)
   VALUES (?,?,?,?,?,?,?,nullif(?,'')::uuid,nullif(?,''),nullif(?,''),nullif(?,'')::uuid,
           nullif(?,''),nullif(?,'')::date,nullif(?,'')::date,
           nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,''),?,?,?,?,nullif(?,'')::date)`,
		obj, p.FacilityID, in.Version+1, action, p.ID, in.Reason, in.EvidenceRef, in.AssetID, in.SerialNumber, in.Modality,
		in.LocationID, in.Responsible, in.MaintenanceDue, in.CalibrationDue, in.TicketNumber, in.WorkNumber, in.WorkKind,
		in.Technician, in.StartsAt, in.EndsAt, in.Passed, in.Approved, in.NextDue).Error
	if err != nil {
		return nil, err
	}
	var row equipmentItem
	if err = equipmentQuery(tx, p).Where("id=?", obj).Take(&row).Error; err != nil {
		return nil, err
	}
	err = s.history(ctx, tx, p, "equipment", obj, row.Version, "equipment_"+action, row, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": row}, err
}
