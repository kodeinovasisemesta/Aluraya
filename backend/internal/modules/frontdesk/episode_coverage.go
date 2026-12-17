package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

type CoverageSelection struct {
	Mode           string `json:"mode"`
	GuarantorID    string `json:"guarantor_id,omitempty"`
	ContractID     string `json:"contract_id,omitempty"`
	ServiceClassID string `json:"service_class_id,omitempty"`
}

// Inheritance only follows the already validated IGD → inpatient handoff.
// A new admission revalidates the contract. Its location is independent.
func (s *EpisodeService) registrationCoverage(ctx context.Context, tx *gorm.DB, facility, parent string, in *CoverageSelection, at time.Time) (json.RawMessage, error) {
	var selection CoverageSelection
	if in != nil {
		selection = *in
	} else if parent != "" {
		selection.Mode = "inherit"
	} else {
		selection.Mode = "pending"
	}
	if selection.Mode != "payer" && (selection.GuarantorID != "" || selection.ContractID != "") {
		return nil, fdInvalid("Penjamin atau kontrak tidak sesuai cara bayar.")
	}
	if selection.Mode == "inherit" {
		if parent == "" {
			return nil, fdInvalid("Penjamin asal hanya tersedia saat admisi dari IGD.")
		}
		ref, _, err := encounterCoverage(ctx, tx, facility, parent)
		if err != nil {
			return nil, err
		}
		switch ref.PricingStatus {
		case "self_pay":
			selection.Mode = "self_pay"
		case "contract_reference", "pending_contract":
			if ref.GuarantorID == nil {
				return nil, fdConflict("Referensi penjamin IGD tidak lengkap.")
			}
			selection.Mode, selection.GuarantorID = "payer", *ref.GuarantorID
			if ref.ContractID != nil {
				selection.ContractID = *ref.ContractID
			}
		default:
			selection.Mode = "pending"
		}
	}
	switch selection.Mode {
	case "payer":
		if !fdUUID.MatchString(selection.GuarantorID) || !wfOptionalID(selection.ContractID) {
			return nil, fdInvalid("Pilih penjamin dan periksa kontrak yang sesuai.")
		}
	case "self_pay":
	case "pending":
		if selection.ServiceClassID == "" {
			return json.RawMessage(`{"pricing_status":"not_selected","external_verification":"not_configured"}`), nil
		}
	default:
		return nil, fdInvalid("Cara bayar episode tidak valid.")
	}
	if !wfOptionalID(selection.ServiceClassID) || s.core.ports.ResolveCoverage == nil {
		return nil, fdInvalid("Referensi kelas atau penjamin belum tersedia.")
	}
	raw, err := s.core.ports.ResolveCoverage(ctx, tx, facility, selection.GuarantorID, selection.ContractID, selection.ServiceClassID, at)
	if err != nil {
		var boundary interface{ HTTPStatus() int }
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.As(err, &boundary) && boundary.HTTPStatus() < 500 {
			return nil, fdConflict("Penjamin, kontrak atau kelas tidak berlaku saat registrasi. Periksa pilihan atau lengkapi penjamin setelah registrasi.")
		}
		return nil, err
	}
	if selection.Mode == "pending" {
		var snapshot map[string]json.RawMessage
		if err := json.Unmarshal(raw, &snapshot); err != nil || snapshot == nil {
			return nil, fdConflict("Bukti referensi kelas belum tersedia.")
		}
		snapshot["pricing_status"] = json.RawMessage(`"not_selected"`)
		return json.Marshal(snapshot)
	}
	return raw, nil
}

type episodeConfirmation struct {
	EpisodeID        string
	FacilityID       string
	EpisodeVersion   int64
	CoverageSnapshot json.RawMessage `gorm:"type:jsonb"`
	ActorID          string
	CreatedAt        time.Time
}

func (episodeConfirmation) TableName() string { return "frontdesk.episode_coverage_confirmations" }

type episodeCoverageInput struct {
	EpisodeAction
	Coverage CoverageSelection `json:"coverage"`
}

func (s *EpisodeService) completeCoverage(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in episodeCoverageInput, request string) (frontdeskapi.ProcedureCoverage, error) {
	var empty frontdeskapi.ProcedureCoverage
	v, err := s.episode(ctx, tx, p.FacilityID, id, true)
	if err != nil {
		return empty, err
	}
	if err = fdVersion(v.Version, in.Version); err != nil {
		return empty, err
	}
	if v.Status == "cancelled" || in.Coverage.ServiceClassID != "" || (in.Coverage.Mode != "self_pay" && in.Coverage.Mode != "payer") {
		return empty, fdInvalid("Lengkapi cara bayar episode yang tidak dibatalkan tanpa mengubah kelas.")
	}
	before, _, err := encounterCoverage(ctx, tx, p.FacilityID, id)
	if err != nil {
		return empty, err
	}
	if before.PricingStatus != "not_selected" && before.PricingStatus != "pending_contract" {
		return empty, fdConflict("Penjamin episode sudah ditetapkan. Gunakan prosedur koreksi untuk perubahan tagihan.")
	}
	if before.GuarantorID != nil && !strings.EqualFold(*before.GuarantorID, in.Coverage.GuarantorID) {
		return empty, fdConflict("Kontrak harus sesuai dengan penjamin saat registrasi.")
	}
	raw, err := s.registrationCoverage(ctx, tx, p.FacilityID, "", &in.Coverage, v.RegisteredAt)
	if err != nil {
		return empty, err
	}
	// A late payer confirmation cannot rename or revalidate the historical
	// registration class against today's catalog. The original full class
	// snapshot remains on the immutable encounter.
	if before.ServiceClassID != nil {
		var snapshot map[string]json.RawMessage
		if err := json.Unmarshal(raw, &snapshot); err != nil || snapshot == nil {
			return empty, fdConflict("Referensi penjamin belum lengkap.")
		}
		snapshot["service_class_id"] = epJSON(before.ServiceClassID)
		snapshot["class"] = epJSON(map[string]any{"id": before.ServiceClassID, "name": before.ServiceClassName})
		raw = epJSON(snapshot)
	}
	ref, err := coverageReference(raw)
	if err != nil || !ref.Priced() {
		return empty, fdConflict("Pilih umum atau lengkapi kontrak untuk penjamin terdaftar.")
	}
	if err := s.save(ctx, tx, p, &v, map[string]any{}, "coverage_confirmed", in.Reason, in.EvidenceRef, request); err != nil {
		return empty, err
	}
	err = tx.Create(&episodeConfirmation{EpisodeID: v.ID, FacilityID: p.FacilityID, EpisodeVersion: v.Version, CoverageSnapshot: raw, ActorID: p.ID, CreatedAt: s.now()}).Error
	return ref, err
}

func valueOrEmpty(id *string) string {
	if id == nil {
		return ""
	}
	return *id
}

func (s *EpisodeService) coverageHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in episodeCoverageInput
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in.EpisodeAction)
	id := strings.ToLower(r.PathValue("id"))
	data, replay, err := s.operation(r.Context(), p, "episode."+id+".coverage", in.EpisodeAction, in, false, s.validateMutation(r, p, id, in.EpisodeAction, false), func(tx *gorm.DB) (any, error) {
		ref, err := s.completeCoverage(r.Context(), tx, p, id, in, requestID(r))
		return map[string]any{"coverage": ref}, err
	})
	s.answer(w, data, replay, err)
}

func (s *EpisodeService) referencesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, err := fdPagination(r)
	if err != nil {
		fdFailure(w, err)
		return
	}
	kind := r.URL.Query().Get("kind")
	if s.ports.ListReferences == nil || (kind != "doctor" && kind != "guarantor" && kind != "contract") {
		fdFailure(w, fdInvalid("Referensi episode tidak tersedia."))
		return
	}
	var rows []json.RawMessage
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		rows, e = s.ports.ListReferences(r.Context(), tx, p.FacilityID, kind, limit, offset)
		return e
	})
	if err != nil {
		fdFailure(w, err)
		return
	}
	fdRespond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
