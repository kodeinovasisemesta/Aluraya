package people

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/outbox"
	"gorm.io/gorm"
)

func (s *Service) registerPayroll(mux *http.ServeMux, access identityapi.Access) {
	const base = "/api/v1/people/payroll-runs"
	route := func(method, path, perm, op string) {
		mux.Handle(method+" "+base+path, access.Require("people.payroll."+perm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := principal(w, r)
			if !ok {
				return
			}
			if !p.HasPermission("people.payroll.read") || !p.MFAEnabled || !p.MFAAuthenticated {
				failure(w, &problem{403, "PAYROLL_DENIED", "Gunakan akun payroll dengan verifikasi dua langkah."})
				return
			}
			if method == http.MethodGet {
				s.readPayroll(w, r, p, op)
				return
			}
			s.writePayroll(w, r, p, op)
		})))
	}
	route("GET", "", "read", "list")
	route("GET", "/inputs", "read", "inputs")
	route("GET", "/{id}", "read", "detail")
	route("POST", "", "write", "draft")
	route("POST", "/{id}/approve", "review", "approve")
	route("POST", "/{id}/return", "review", "return")
}

func (s *Service) readPayroll(w http.ResponseWriter, r *http.Request, p identityapi.Principal, op string) {
	id := r.PathValue("id")
	args := r.URL.Query()
	var result any
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		q := payrollQuery(tx, p.FacilityID, p.ID)
		switch op {
		case "list":
			limit, offset := 50, 0
			for key, field := range map[string]*int{"limit": &limit, "offset": &offset} {
				if args.Has(key) {
					v, e := strconv.Atoi(args.Get(key))
					if e != nil {
						return invalid("Batas daftar payroll tidak valid.")
					}
					*field = v
				}
			}
			if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
				return invalid("Batas daftar payroll tidak valid.")
			}
			rows := []payrollRun{}
			if err := q.Order("r.period_start DESC,r.version DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
				return err
			}
			result = map[string]any{"items": rows, "limit": limit, "offset": offset}
		case "inputs":
			first, e := payPeriod(args.Get("period"), s.now())
			if e != nil {
				return e
			}
			items, digest, e := readPayInputs(tx, p.FacilityID, first)
			if e != nil {
				return e
			}
			var locked bool
			if e = tx.Raw("SELECT EXISTS (SELECT FROM people.payroll_locks WHERE facility_id=? AND period_start=?)", p.FacilityID, first).Scan(&locked).Error; e != nil {
				return e
			}
			result = map[string]any{"items": items, "input_hash": digest, "locked": locked}
		case "detail":
			if !uuid.MatchString(id) {
				return invalid("ID payroll tidak valid.")
			}
			var item payrollRun
			if err := q.Where("r.id=?", id).Take(&item).Error; err != nil {
				return err
			}
			lines := []payrollLine{}
			if err := tx.Table("people.payroll_lines").Where("facility_id=? AND run_id=?", p.FacilityID, id).
				Order("employee_code,staff_id").Find(&lines).Error; err != nil {
				return err
			}
			result = map[string]any{"item": item, "lines": lines}
		}
		return s.event(r, tx, p, "people.payroll_"+op, "payroll_run", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	response(w, 200, result)
}

func (s *Service) writePayroll(w http.ResponseWriter, r *http.Request, p identityapi.Principal, op string) {
	id := r.PathValue("id")
	var draft payrollDraft
	var decision payrollDecision
	var key string
	if op == "draft" {
		if !decodeLimit(w, r, &draft, 1<<20) {
			return
		}
		key = draft.RequestKey
	} else {
		if !uuid.MatchString(id) {
			failure(w, invalid("ID payroll tidak valid."))
			return
		}
		if !decode(w, r, &decision) {
			return
		}
		key = decision.RequestKey
	}
	if !text(key, 8, 128) || strings.ContainsRune(key, 0) || key != strings.TrimSpace(key) {
		failure(w, invalid("Kunci permintaan payroll tidak valid."))
		return
	}
	hash := payHash([]any{op, id, draft, decision})
	replay := false
	var item payrollRun
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended('people-payroll:'||?::text,0))", p.FacilityID).Error; err != nil {
			return err
		}
		var saved struct{ RunID, PayloadHash string }
		if err := tx.Table("people.payroll_requests").Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, key).Scan(&saved).Error; err != nil {
			return err
		}
		if saved.RunID != "" {
			if saved.PayloadHash != hash {
				return conflict("Kunci permintaan sudah digunakan untuk data lain.")
			}
			id = saved.RunID
			replay = true
		} else {
			if op == "draft" {
				var err error
				id, err = s.draftPayroll(tx, p.FacilityID, p.ID, draft)
				if err != nil {
					return err
				}
			} else if err := s.decidePayroll(tx, p, id, decision, op); err != nil {
				return err
			}
			if err := tx.Exec(`INSERT INTO people.payroll_requests(facility_id,actor_id,request_key,payload_hash,run_id) VALUES(?,?,?,?,?)`,
				p.FacilityID, p.ID, key, hash, id).Error; err != nil {
				return err
			}
		}
		if err := payrollQuery(tx, p.FacilityID, p.ID).Where("r.id=?", id).Take(&item).Error; err != nil {
			return err
		}
		action := "people.payroll_" + op
		if replay {
			action = "people.payroll_replay"
		}
		return s.event(r, tx, p, action, "payroll_run", id)
	})
	if err != nil {
		failure(w, err)
		return
	}
	status := 200
	if op == "draft" && !replay {
		status = 201
	}
	response(w, status, map[string]any{"item": item, "replayed": replay})
}

func (s *Service) decidePayroll(tx *gorm.DB, p identityapi.Principal, id string, in payrollDecision, op string) error {
	ref := strings.TrimSpace(in.ReviewRef)
	if n := utf8.RuneCountInString(ref); n < 10 || n > 200 || strings.ContainsRune(ref, 0) {
		return invalid("Masukkan alasan atau bukti pemeriksaan 10–200 karakter.")
	}
	var run payrollRun
	if err := payrollQuery(tx, p.FacilityID, p.ID).Where("r.id=?", id).Take(&run).Error; err != nil {
		return err
	}
	if run.Mine {
		return &problem{403, "PAYROLL_DENIED", "Perhitungan harus diperiksa petugas lain."}
	}
	if run.Status != "draft" || run.Version != in.Version {
		return conflict("Versi payroll ini tidak lagi menunggu pemeriksaan.")
	}
	first := run.Period + "-01"
	status := "returned"
	if op == "approve" {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended('finance.calendar:'||?::uuid::text,0))", p.FacilityID).Error; err != nil {
			return err
		}
		var closed bool
		if err := tx.Raw(`SELECT EXISTS(SELECT FROM finance.periods WHERE facility_id=? AND status='closed'
    AND end_date>=(?::date+interval '1 month -1 day')::date)`, p.FacilityID, first).Scan(&closed).Error; err != nil {
			return err
		}
		if closed {
			return conflict("Buku periode ini sudah ditutup. Hubungi Finance sebelum mengesahkan payroll.")
		}
		// Lock every staff row before checking user links. A concurrent account
		// relink must not turn the approver into a beneficiary mid-decision.
		var ownPay bool
		if err := tx.Raw(`WITH recipients AS MATERIALIZED (
          SELECT s.user_id FROM people.payroll_lines l JOIN people.staff s ON s.id=l.staff_id
          WHERE l.run_id=? ORDER BY s.id FOR SHARE OF s
        ) SELECT coalesce(bool_or(user_id=?),false) FROM recipients`, id, p.ID).Scan(&ownPay).Error; err != nil {
			return err
		}
		if ownPay {
			return &problem{403, "PAYROLL_DENIED", "Pilih pemeriksa independen yang tidak menerima pembayaran ini."}
		}
		status = "approved"
	}
	change := tx.Exec("UPDATE people.payroll_runs SET status=?,reviewed_by=?,reviewed_at=?,review_ref=? WHERE id=? AND facility_id=? AND status='draft' AND version=?", status, p.ID, s.now(), ref, id, p.FacilityID, in.Version)
	if change.Error != nil {
		return change.Error
	}
	if change.RowsAffected != 1 {
		return conflict("Versi payroll telah berubah.")
	}
	if status == "returned" {
		return tx.Exec("DELETE FROM people.payroll_locks WHERE facility_id=? AND period_start=?", p.FacilityID, first).Error
	}
	// Only the opaque reference leaves the confidential payroll workspace.
	payload, _ := json.Marshal(map[string]string{"run_id": id})
	_, err := outbox.Enqueue(tx.Statement.Context, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "people.payroll_posted.v1", SourceKey: id, Payload: payload})
	return err
}
