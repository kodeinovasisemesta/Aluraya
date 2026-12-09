package emr

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

type departureCorrectionCommand struct {
	DepartedAt  time.Time `json:"departed_at"`
	Reason      string    `json:"reason"`
	ReviewToken string    `json:"review_token"`
}

type departureHistoryItem struct {
	Revision   int64     `json:"revision"`
	DepartedAt time.Time `json:"departed_at"`
	RecordedBy string    `json:"recorded_by"`
	RecordedAt time.Time `json:"recorded_at"`
	Reason     string    `json:"reason,omitempty"`
}

func (s finishPublication) departureHistory(ctx context.Context, tx *gorm.DB, facility, id string) ([]departureHistoryItem, error) {
	items := []departureHistoryItem{}
	var departure outpatientDeparture
	err := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", facility, id).Take(&departure).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	items = append(items, departureHistoryItem{1, departure.DepartedAt, departure.RecordedBy, departure.RecordedAt, ""})
	var changes []outpatientDepartureCorrection
	if err = tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", facility, id).Order("revision").Find(&changes).Error; err != nil {
		return nil, err
	}
	for _, change := range changes {
		items = append(items, departureHistoryItem{change.Revision, change.DepartedAt, change.RecordedBy, change.RecordedAt, change.Reason})
	}
	return items, nil
}

func (s finishPublication) correctDeparture(ctx context.Context, p identityapi.Principal, id, request string, cmd departureCorrectionCommand) (finishView, error) {
	if _, err := hex.DecodeString(cmd.ReviewToken); err != nil || len(cmd.ReviewToken) != 64 || cmd.DepartedAt.IsZero() || len(strings.TrimSpace(cmd.Reason)) < 10 || len(cmd.Reason) > 1000 {
		return finishView{}, emrInvalid("Waktu, alasan koreksi minimal 10 karakter, dan tinjauan terkini diperlukan.")
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		st, err := s.state(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if st.view.ReviewToken != cmd.ReviewToken {
			return emrConflict("Status kunjungan berubah. Muat ulang.")
		}
		if !st.view.CanCorrectDeparture {
			return emrConflict("Waktu kepulangan belum dapat dikoreksi.")
		}
		now, at := s.now().UTC(), cmd.DepartedAt.UTC()
		if at.Before(st.doctorStartedAt) || at.After(now) {
			return emrInvalid("Waktu kepulangan harus setelah mulai pelayanan dokter dan tidak boleh di masa depan.")
		}
		if st.view.DepartedAt != nil && at.Equal(*st.view.DepartedAt) {
			return emrInvalid("Waktu koreksi harus berbeda dari catatan terkini.")
		}
		correction := outpatientDepartureCorrection{FacilityID: p.FacilityID, EncounterID: id, Revision: st.view.DepartureRevision + 1, DepartedAt: at, RecordedBy: p.ID, RecordedAt: now, Reason: strings.TrimSpace(cmd.Reason)}
		if err := tx.Create(&correction).Error; err != nil {
			return err
		}
		return s.event(ctx, tx, p, "emr.outpatient.departure_corrected", "emr_encounter", id, request)
	})
	if err != nil {
		return finishView{}, err
	}
	return s.read(ctx, p, id, request)
}

func (s finishPublication) registerDepartureCorrections(mux *http.ServeMux, access identityapi.Access) {
	const path = " /api/v1/emr/encounters/{id}/satusehat/departure/corrections"
	mux.Handle("GET"+path, access.Require("emr.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		var items []departureHistoryItem
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if _, err := s.state(r.Context(), tx, p, id, false); err != nil {
				return err
			}
			var err error
			items, err = s.departureHistory(r.Context(), tx, p.FacilityID, id)
			if err != nil {
				return err
			}
			return s.event(r.Context(), tx, p, "emr.outpatient.departure_history_read", "emr_encounter", id, httpserver.RequestID(r.Context()))
		})
		if err != nil {
			emrFailure(w, err)
			return
		}
		emrRespond(w, 200, map[string]any{"items": items})
	})))
	mux.Handle("POST"+path, access.Require("emr.finalize")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var cmd departureCorrectionCommand
		if !emrDecode(w, r, &cmd) {
			return
		}
		v, err := s.correctDeparture(r.Context(), p, strings.ToLower(r.PathValue("id")), httpserver.RequestID(r.Context()), cmd)
		if err != nil {
			emrFailure(w, err)
			return
		}
		emrRespond(w, 200, v)
	})))
}
