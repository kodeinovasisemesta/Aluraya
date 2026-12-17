package app

import (
	"time"

	"aluraya/backend/internal/modules/frontdesk"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Never create a duplicate booking or expose a patient found via fuzzy search.
// Resume an open simulation first, then offer another known synthetic patient.
// An earlier visit remains accessible in the normal queue and visit history.
func (d *dailyDemo) choosePatient(tx *gorm.DB, p identityapi.Principal, schedule frontdesk.Schedule) error {
	var choice struct{ MRN, BookingID, EncounterID string }
	q := tx.Raw(`SELECT pt.mrn, b.id AS booking_id, b.encounter_id
		FROM mpi.patients pt
		LEFT JOIN frontdesk.bookings b ON b.facility_id=pt.facility_id AND b.canonical_patient_id=pt.id
		  AND b.doctor_staff_id=? AND b.unit_id=? AND b.service_date=?
		  AND b.status IN ('booked','confirmed','needs_reschedule','checked_in')
		LEFT JOIN frontdesk.encounters e ON e.facility_id=b.facility_id AND e.id=b.encounter_id
		LEFT JOIN emr.outpatient_completions c ON c.facility_id=e.facility_id AND c.encounter_id=e.id
		WHERE pt.facility_id=? AND pt.status='active' AND pt.merged_into IS NULL
		  AND pt.name IN ('DEMO Pasien Uji Anda','DEMO Pasien Harian 01','DEMO Pasien Harian 02','DEMO Pasien Harian 03','DEMO Pasien Verifikasi')
		  AND (b.id IS NULL OR (b.schedule_id=? AND b.status<>'needs_reschedule'
		      AND (b.encounter_id IS NULL OR (e.administrative_status='registered' AND c.id IS NULL))))
		ORDER BY (b.id IS NULL), b.created_at DESC, pt.mrn, pt.id LIMIT 1`,
		schedule.DoctorStaffID, schedule.UnitID, d.Date, p.FacilityID, schedule.ID).Scan(&choice)
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected == 0 {
		d.check("patient", "Pasien simulasi", false, "", "Pasien contoh tidak tersedia atau sudah digunakan. Tambah pasien sintetis lain untuk mengulang pendaftaran.")
		return nil
	}
	if choice.BookingID == "" {
		var used int64
		if err := tx.Model(&frontdesk.Booking{}).Where("facility_id=? AND schedule_id=? AND status IN ('booked','confirmed','needs_reschedule','checked_in')", p.FacilityID, schedule.ID).Count(&used).Error; err != nil {
			return err
		}
		if used >= int64(schedule.Quota) {
			d.check("patient", "Pasien simulasi", false, "", "Kuota sesi penuh. Tinjau kuota di Jadwal & cuti.")
			return nil
		}
	}
	d.PatientMRN, d.BookingID, d.EncounterID = choice.MRN, choice.BookingID, choice.EncounterID
	detail := "Cari RM " + choice.MRN + " untuk mendaftar sebagai pasien umum."
	if d.EncounterID != "" {
		detail = "Lanjutkan kunjungan RM " + choice.MRN + " yang sedang berjalan."
	} else if d.BookingID != "" {
		detail = "Lanjutkan check-in untuk RM " + choice.MRN + " yang sudah dipesan."
	}
	d.check("patient", "Pasien simulasi", true, detail, "")
	return nil
}

// Readiness is read-only. No opening balances, stock movements, cash shifts,
// accounting decisions, journal approvals or postings are simulated here.
func (d *dailyDemo) readiness(tx *gorm.DB, p identityapi.Principal, now time.Time) error {
	var ready struct{ Tariff, Stock, Cashier, Coa, Cash, Period, Owner bool }
	err := tx.Raw(`WITH
		scope AS (SELECT ?::uuid AS facility_id, ?::date AS day, ?::timestamptz AS at_time),
		mapping AS (
		  SELECT ar.*, cm.cash_account, cm.bank_account, cm.deposit_liability_account, cm.discount_account
		  FROM finance.mappings ar JOIN finance.cash_mappings cm USING(facility_id) JOIN scope s USING(facility_id)
		  WHERE ar.status='active' AND cm.status='active' AND ar.effective_at<=s.at_time AND cm.effective_at<=s.at_time
		),
		codes AS (
		  SELECT m.facility_id, v.dimension, v.code FROM mapping m CROSS JOIN LATERAL (VALUES
		     ('patient_ar',m.patient_ar_account),('payer_ar',m.payer_ar_account),('unbilled_revenue',m.unbilled_revenue_account),
		     ('cash',m.cash_account),('bank',m.bank_account),('deposit_liability',m.deposit_liability_account),('discount',m.discount_account)
		  ) AS v(dimension,code)
		),
		accounts AS (
		  SELECT a.id,a.facility_id,a.code,c.dimension FROM finance.accounts a JOIN codes c USING(facility_id,code)
		  WHERE a.status='active' AND finance.coa_matches_dimension(c.dimension,a.category,a.normal_balance)
		),
		cashier AS (
		  SELECT u.facility_id,u.id FROM iam.users u JOIN scope USING(facility_id)
		  WHERE u.email IN ('kasir.test@aluraya.local','admin.test@aluraya.local') AND u.active
		  ORDER BY u.email='kasir.test@aluraya.local' DESC LIMIT 1
		)
		SELECT
		EXISTS(SELECT 1 FROM revenue.tariffs t JOIN scope s USING(facility_id)
		  WHERE t.code='DEMO_CONSULT_PRICE' AND t.service_kind='procedure' AND t.service_code='DEMO_CONSULT'
		    AND t.contract_id IS NULL AND t.service_class_id IS NULL AND t.currency='IDR' AND t.price=75000
		    AND t.status='active' AND t.effective_from<=s.day AND (t.effective_until IS NULL OR t.effective_until>=s.day)
		    AND (t.superseded_from IS NULL OR t.superseded_from>s.day)) AS tariff,
		EXISTS(SELECT 1 FROM supply.balances v JOIN scope s USING(facility_id)
		  JOIN supply.items i ON i.facility_id=v.facility_id AND i.id=v.item_id
		  JOIN supply.batches b ON b.facility_id=v.facility_id AND b.id=v.batch_id AND b.item_id=v.item_id
		  JOIN supply.locations l ON l.facility_id=v.facility_id AND l.id=v.location_id
		  WHERE i.code='DEMO_FAKE_DRUG_ITEM' AND i.active AND l.active AND l.code='DEMO_PHARM_SHELF'
		    AND b.code='DEMO_PHARM_BATCH' AND b.status='released' AND (b.expires_on IS NULL OR b.expires_on>=s.day)
		    AND v.on_hand-v.reserved>=1) AS stock,
		EXISTS(SELECT 1 FROM revenue.billing_shifts t JOIN cashier u ON u.facility_id=t.facility_id AND u.id=t.opened_by WHERE t.status='open') AS cashier,
		(SELECT count(*)=7 AND count(DISTINCT code)=7 FROM accounts) AS coa,
		EXISTS(SELECT 1 FROM accounts a JOIN finance.cash_bank_accounts b ON b.facility_id=a.facility_id AND b.coa_account_id=a.id
		  JOIN finance.cash_bank_cutoffs c ON c.facility_id=b.facility_id AND c.account_id=b.id
		  JOIN scope s ON s.facility_id=b.facility_id WHERE a.dimension='cash' AND b.kind='cash' AND b.status='active'
		    AND c.status='approved' AND c.cutoff_at<=s.at_time) AS cash,
		EXISTS(SELECT 1 FROM finance.periods pr JOIN scope s USING(facility_id) WHERE pr.status='open' AND s.day BETWEEN pr.start_date AND pr.end_date) AS period,
		EXISTS(SELECT 1 FROM finance.gl_owner_decisions o JOIN scope USING(facility_id) WHERE o.mode='native' AND o.status='approved') AS owner`,
		p.FacilityID, d.Date, now).Scan(&ready).Error
	if err != nil {
		return err
	}
	d.check("tariff", "Tarif konsultasi", ready.Tariff, "Tarif umum Rp75.000 berlaku hari ini.", "Periksa DEMO_CONSULT_PRICE di master tarif.")
	d.check("stock", "Stok farmasi", ready.Stock, "Tersedia obat simulasi untuk latihan resep.", "Jika menguji resep, periksa saldo dan masa berlaku DEMO_PHARM_BATCH.")
	d.check("cashier", "Shift kasir", ready.Cashier, "Shift kasir demo terbuka.", "Masuk sebagai kasir demo lalu buka shift di Billing & kasir.")
	d.check("coa", "Pemetaan akun", ready.Coa, "Tujuh akun aktif sesuai pemetaan piutang dan kas.", "Tinjau COA, Mapping akun dan Mapping kas di Akuntansi.")
	d.check("cash", "Kas penerimaan", ready.Cash, "Kas aktif dan batas waktu saldo awal sudah berlaku.", "Periksa kas, pemetaan dan persetujuan batas waktu di Kas & Bank.")
	d.check("period", "Periode akuntansi", ready.Period, "Periode hari ini terbuka.", "Minta petugas Finance memeriksa periode hari ini.")
	d.check("owner", "Pemilik buku besar", ready.Owner, "Buku besar Aluraya sudah disetujui.", "Periksa keputusan pemilik buku besar sebelum membukukan jurnal.")
	return d.extendedReadiness(tx, p)
}

// Keep optional four-service data separate from the ten original readiness
// checks. The standard pharmacy batch cannot fulfil a DEMO_S2_DRUG order.
type demoServices struct {
	Lab       bool `json:"lab"`
	Radiology bool `json:"radiology"`
	Pharmacy  bool `json:"pharmacy"`
}

func (d *dailyDemo) extendedReadiness(tx *gorm.DB, p identityapi.Principal) error {
	var row demoServices
	q := tx.Raw(`WITH settings AS (SELECT ?::uuid AS facility_id,?::date AS day,?::uuid AS unit_id),
    rates AS (
        SELECT t.service_kind,t.service_code,t.price,t.code FROM revenue.tariffs t JOIN settings s USING(facility_id)
        WHERE t.contract_id IS NULL AND t.service_class_id IS NULL AND t.currency='IDR'
        AND t.status='active' AND t.effective_from<=s.day AND (t.effective_until IS NULL OR t.effective_until>=s.day)
        AND (t.superseded_from IS NULL OR t.superseded_from>s.day)
    ), exams AS (
        SELECT a.kind,a.code,r.price,r.code AS rate,a.examination_code FROM diagnostics.profiles a
        JOIN settings s USING(facility_id,unit_id)
        JOIN rates r ON r.service_kind='examination' AND r.service_code=a.examination_code
        WHERE a.status='active'
    )
    SELECT EXISTS(SELECT 1 FROM exams WHERE kind='lab' AND code='DEMO_S2_LAB_PROFILE'
        AND examination_code='DEMO_S2_LAB_TEST' AND rate='DEMO_S2_LAB_TARIFF' AND price=100000) AS lab,
        EXISTS(SELECT 1 FROM exams WHERE kind='radiology' AND code='DEMO_S2_RAD_PROFILE'
        AND examination_code='DEMO_S2_RAD_TEST' AND rate='DEMO_S2_RAD_TARIFF' AND price=150000) AS radiology,
        EXISTS(SELECT 1 FROM rates WHERE code='DEMO_S2_DRUG_PRICE' AND service_kind='drug'
          AND service_code='DEMO_S2_DRUG' AND price=25000)
        AND EXISTS(SELECT 1 FROM pharmacy.dispensing_policies p JOIN settings s USING(facility_id,unit_id)
          WHERE p.status='active' AND p.code='DEMO_PHARM_POLICY')
        AND EXISTS(SELECT 1 FROM supply.balances b JOIN settings s USING(facility_id)
          JOIN supply.locations l ON l.facility_id=b.facility_id AND l.id=b.location_id
          JOIN supply.batches ba ON ba.facility_id=b.facility_id AND ba.id=b.batch_id AND ba.item_id=b.item_id
          JOIN supply.items i ON i.facility_id=b.facility_id AND i.id=b.item_id
          JOIN pharmacy.formulary f ON f.facility_id=b.facility_id AND f.id::text=i.source_snapshot->>'id'
          WHERE l.code='DEMO_PHARM_SHELF' AND l.active AND i.active AND i.code='DEMO_S2_DRUG_ITEM'
            AND ba.code='DEMO_S2_DRUG_BATCH' AND ba.status='released' AND ba.expires_on>=s.day
            AND f.code='DEMO_S2_DRUG' AND f.status='active' AND f.effective_from<=s.day
            AND (f.effective_to IS NULL OR f.effective_to>=s.day) AND b.on_hand-b.reserved>=1) AS pharmacy
    WHERE EXISTS(SELECT 1 FROM revenue.tariffs t JOIN settings s USING(facility_id)
       WHERE t.code IN ('DEMO_S2_DRUG_PRICE','DEMO_S2_RAD_TARIFF','DEMO_S2_LAB_TARIFF'))`, p.FacilityID, d.Date, p.UnitID).Scan(&row)
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected == 1 {
		d.Services = &row
	}
	return nil
}
