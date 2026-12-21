package revenue

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// F5. Pemeriksaan tagihan rawat inap. Petugas billing melihat charge episode
// yang belum masuk invoice, lalu menandainya sudah diperiksa. Tanda itu gugur
// bila muncul charge baru untuk pasien setelah waktu pemeriksaan. Episode yang
// sudah diperiksa masuk daftar "siap ditagih" walau pasien belum pulang.

type EpisodeBillReview struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"-"`
	EncounterID       string          `json:"encounter_id"`
	OriginalPatientID string          `json:"original_patient_id"`
	PatientSnapshot   json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	ChargeIDs         []string        `json:"charge_ids" gorm:"serializer:json;type:jsonb"`
	ChargeCount       int             `json:"charge_count"`
	NetTotal          string          `json:"net_total" gorm:"type:numeric(20,4)"`
	Note              string          `json:"note"`
	ReviewedBy        string          `json:"reviewed_by"`
	ReviewedAt        time.Time       `json:"reviewed_at"`
	RequestKey        string          `json:"-"`
}

func (EpisodeBillReview) TableName() string { return "revenue.episode_bill_reviews" }

func (s *BillingService) registerEpisodeReview(mux *http.ServeMux, a identityapi.Access, prefix string) {
	mux.Handle("GET "+prefix+"episode-reviews", a.Require("billing.read")(http.HandlerFunc(s.episodeReviewHTTP)))
	mux.Handle("POST "+prefix+"episode-reviews", a.Require("billing.invoice.write")(http.HandlerFunc(s.recordEpisodeReviewHTTP)))
	mux.Handle("GET "+prefix+"inpatient-bills", a.Require("billing.read")(http.HandlerFunc(s.inpatientBillsHTTP)))
}

// inpatientEncounter resolves the encounter through its owner and requires an
// inpatient episode.
func (s *BillingService) inpatientEncounter(ctx context.Context, tx *gorm.DB, facility, id string) (frontdeskapi.EncounterReference, error) {
	var ref frontdeskapi.EncounterReference
	if !revUUID.MatchString(id) {
		return ref, bInvalid("Kunjungan wajib UUID.")
	}
	if s.ports.ResolveEncounter == nil {
		return ref, bUnavailable("Referensi kunjungan belum tersedia.")
	}
	raw, e := s.ports.ResolveEncounter(ctx, tx, facility, strings.ToLower(id))
	if e != nil {
		return ref, e
	}
	if e = json.Unmarshal(raw, &ref); e != nil {
		return ref, e
	}
	if ref.EncounterKind != "inpatient" {
		return ref, bConflict("Pemeriksaan tagihan episode hanya untuk rawat inap.")
	}
	return ref, nil
}

// episodeCharges reuses the owner-filtered worklist: unbound charges whose
// actual source belongs to the encounter.
func (s *BillingService) episodeCharges(ctx context.Context, tx *gorm.DB, p identityapi.Principal, encounter string) ([]map[string]any, error) {
	r := &http.Request{URL: &url.URL{RawQuery: url.Values{"encounter_id": {encounter}}.Encode()}}
	result, e := s.filteredWorklist(ctx, tx, p, tx.WithContext(ctx).Where("facility_id=?", p.FacilityID), r, 500, 0)
	if e != nil {
		return nil, e
	}
	page, _ := result.(map[string]any)
	items, _ := page["items"].([]map[string]any)
	if more, _ := page["has_more"].(bool); more {
		return nil, bConflict("Charge episode melebihi 500 baris; tagih sebagian terlebih dahulu.")
	}
	return items, nil
}

func (s *BillingService) latestReview(ctx context.Context, tx *gorm.DB, facility, encounter string) (*EpisodeBillReview, error) {
	var v EpisodeBillReview
	e := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", facility, encounter).Order("reviewed_at DESC,id DESC").Take(&v).Error
	if e == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &v, e
}

// reviewCurrent: no charge for the patient was created after the review.
func (s *BillingService) reviewCurrent(ctx context.Context, tx *gorm.DB, v *EpisodeBillReview) (bool, error) {
	if v == nil {
		return false, nil
	}
	var newer int64
	e := tx.WithContext(ctx).Model(&Charge{}).Where("facility_id=? AND original_patient_id=? AND created_at>?", v.FacilityID, v.OriginalPatientID, v.ReviewedAt).Count(&newer).Error
	return newer == 0, e
}

func (s *BillingService) episodeReviewHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	encounter := strings.ToLower(r.URL.Query().Get("encounter_id"))
	var result map[string]any
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		ctx := r.Context()
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		ref, e := s.inpatientEncounter(ctx, tx, p.FacilityID, encounter)
		if e != nil {
			return e
		}
		items, e := s.episodeCharges(ctx, tx, p, ref.ID)
		if e != nil {
			return e
		}
		review, e := s.latestReview(ctx, tx, p.FacilityID, ref.ID)
		if e != nil {
			return e
		}
		current, e := s.reviewCurrent(ctx, tx, review)
		if e != nil {
			return e
		}
		result = map[string]any{"encounter": map[string]any{"id": ref.ID, "kind": ref.EncounterKind, "original_patient_id": ref.OriginalPatientID, "administrative_status": ref.AdministrativeStatus}, "items": items, "review": review, "review_current": current}
		return nil
	})
	if e != nil {
		bFailure(w, e)
		return
	}
	revRespond(w, http.StatusOK, result)
}

type episodeReviewInput struct {
	EncounterID    string   `json:"encounter_id"`
	ChargeIDs      []string `json:"charge_ids"`
	Note           string   `json:"note"`
	IdempotencyKey string   `json:"idempotency_key"`
}

func (s *BillingService) recordEpisodeReviewHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	var in episodeReviewInput
	if !revDecode(w, r, &in) {
		return
	}
	v, replay, e := s.RecordEpisodeReview(r.Context(), p, in, httpserver.RequestID(r.Context()))
	if e != nil {
		bFailure(w, e)
		return
	}
	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	revRespond(w, status, map[string]any{"item": v})
}

// RecordEpisodeReview stores a review only when the submitted charges are
// exactly the eligible unbound charges of the encounter now.
func (s *BillingService) RecordEpisodeReview(ctx context.Context, p identityapi.Principal, in episodeReviewInput, request string) (EpisodeBillReview, bool, error) {
	var v EpisodeBillReview
	in.Note = strings.TrimSpace(in.Note)
	if len(in.IdempotencyKey) < 8 || len(in.IdempotencyKey) > 128 || len(in.Note) > 1000 || len(in.ChargeIDs) == 0 || len(in.ChargeIDs) > 500 {
		return v, false, bInvalid("Pilih charge yang diperiksa, catatan maksimal 1000 karakter, dan key idempotensi wajib.")
	}
	replay := false
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if e := tx.Where("facility_id=? AND reviewed_by=? AND request_key=?", p.FacilityID, p.ID, in.IdempotencyKey).Take(&v).Error; e == nil {
			if !strings.EqualFold(v.EncounterID, in.EncounterID) {
				return bConflict("Key idempotensi sudah dipakai untuk kunjungan lain.")
			}
			replay = true
			return nil
		}
		ref, e := s.inpatientEncounter(ctx, tx, p.FacilityID, in.EncounterID)
		if e != nil {
			return e
		}
		items, e := s.episodeCharges(ctx, tx, p, ref.ID)
		if e != nil {
			return e
		}
		current := map[string]map[string]any{}
		for _, item := range items {
			id, _ := item["id"].(string)
			current[id] = item
		}
		submitted := map[string]bool{}
		for _, id := range in.ChargeIDs {
			submitted[strings.ToLower(id)] = true
		}
		if len(submitted) != len(current) {
			return bConflict("Daftar charge berubah sejak dibuka. Muat ulang lalu periksa kembali.")
		}
		total := decimal.MustParse("0")
		var patient json.RawMessage
		for id := range submitted {
			item, ok := current[id]
			if !ok {
				return bConflict("Daftar charge berubah sejak dibuka. Muat ulang lalu periksa kembali.")
			}
			if eligible, _ := item["eligible"].(bool); !eligible {
				return bConflict("Masih ada charge yang belum dapat direkonsiliasi. Selesaikan dulu sebelum menandai diperiksa.")
			}
			amount, e := decimal.Parse(stringOf(item["net_amount"]))
			if e != nil {
				return bConflict("Nilai charge tidak dapat dibaca.")
			}
			if total, e = total.Add(amount); e != nil {
				return e
			}
			if patient == nil {
				patient, _ = json.Marshal(item["patient_snapshot"])
			}
		}
		if len(patient) == 0 || patient[0] != '{' {
			patient = json.RawMessage(`{}`)
		}
		ids := make([]string, 0, len(submitted))
		for id := range submitted {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		v = EpisodeBillReview{ID: id, FacilityID: p.FacilityID, EncounterID: ref.ID, OriginalPatientID: ref.OriginalPatientID, PatientSnapshot: patient, ChargeIDs: ids, ChargeCount: len(ids), NetTotal: total.String(), Note: in.Note, ReviewedBy: p.ID, ReviewedAt: s.now(), RequestKey: in.IdempotencyKey}
		if e = tx.Create(&v).Error; e != nil {
			return e
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "revenue.episode_bill.reviewed", ObjectType: "revenue_episode_bill_review", ObjectID: v.ID, Outcome: "success", RequestID: request})
	})
	return v, replay, e
}

func stringOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	default:
		b, _ := json.Marshal(t)
		return strings.Trim(string(b), `"`)
	}
}

// reviewedEpisodes lists inpatient episodes whose latest review is still
// current, for the ready-to-bill list.
func (s *BillingService) reviewedEpisodes(ctx context.Context, facility string, since time.Time) ([]EpisodeBillReview, error) {
	var rows []EpisodeBillReview
	e := s.db.WithContext(ctx).Raw(`SELECT DISTINCT ON (r.encounter_id) r.* FROM revenue.episode_bill_reviews r
		WHERE r.facility_id=? AND r.reviewed_at>=? ORDER BY r.encounter_id, r.reviewed_at DESC, r.id DESC`, facility, since).Scan(&rows).Error
	if e != nil {
		return nil, e
	}
	out := rows[:0]
	for i := range rows {
		ok, e := s.reviewCurrent(ctx, s.db, &rows[i])
		if e != nil {
			return nil, e
		}
		if ok {
			out = append(out, rows[i])
		}
	}
	return out, nil
}

// inpatientBillsHTTP lists admitted inpatients with their latest bill review
// and whether it is still current.
func (s *BillingService) inpatientBillsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	if s.ports.ActiveInpatients == nil {
		bFailure(w, bUnavailable("Daftar pasien rawat inap belum tersedia."))
		return
	}
	items := []map[string]any{}
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		rows, e := s.ports.ActiveInpatients(r.Context(), tx, p.FacilityID, 200)
		if e != nil {
			return e
		}
		for _, v := range rows {
			var snap struct {
				Canonical struct{ Name, MRN string } `json:"canonical"`
				Original  struct{ Name, MRN string } `json:"original"`
			}
			_ = json.Unmarshal(v.PatientSnapshot, &snap)
			name, mrn := snap.Canonical.Name, snap.Canonical.MRN
			if name == "" {
				name, mrn = snap.Original.Name, snap.Original.MRN
			}
			review, e := s.latestReview(r.Context(), tx, p.FacilityID, v.EncounterID)
			if e != nil {
				return e
			}
			current, e := s.reviewCurrent(r.Context(), tx, review)
			if e != nil {
				return e
			}
			item := map[string]any{"encounter_id": v.EncounterID, "original_patient_id": v.OriginalPatientID, "patient_name": name, "mrn": mrn, "registered_at": v.CompletedAt, "review_current": current}
			if review != nil {
				item["reviewed_at"], item["reviewed_total"], item["reviewed_count"] = review.ReviewedAt, review.NetTotal, review.ChargeCount
			}
			items = append(items, item)
		}
		return nil
	})
	if e != nil {
		bFailure(w, e)
		return
	}
	revRespond(w, http.StatusOK, map[string]any{"items": items})
}
