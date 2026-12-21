package emr

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/printing"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
)

// F4. Rencana pulang pasien IGD dan rawat inap: tanggal rencana pulang, obat
// pulang (resep episode yang sudah dikirim), edukasi, jadwal kontrol dan
// catatan untuk pasien. Dokumen final dapat dicetak dengan nomor cetak.

const dischargePlanKind = "discharge_plan"

var planDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type DischargeMedication struct {
	OrderID      string          `json:"order_id"`
	Code         string          `json:"code,omitempty"`
	Quantity     string          `json:"quantity,omitempty"`
	Instructions string          `json:"instructions,omitempty"`
	Prescription *Prescription   `json:"prescription,omitempty"`
	Drug         json.RawMessage `json:"drug,omitempty"`
}

type DischargePlan struct {
	PlannedDate  string                `json:"planned_date"`
	Medications  []DischargeMedication `json:"medications"`
	Education    string                `json:"education"`
	ControlDate  string                `json:"control_date"`
	ControlPlace string                `json:"control_place"`
	PatientNotes string                `json:"patient_notes"`
}

func validDate(v string) bool {
	if !planDate.MatchString(v) {
		return false
	}
	_, e := time.Parse("2006-01-02", v)
	return e == nil
}

// checkDischargePlan validates the shape; bindDischargeMedications checks the
// prescriptions against the encounter.
func checkDischargePlan(kind string, plan *DischargePlan, final bool) error {
	if plan == nil {
		if final && kind == dischargePlanKind {
			return emrInvalid("Lengkapi rencana pulang sebelum finalisasi.")
		}
		return nil
	}
	if kind != dischargePlanKind {
		return emrInvalid("Isian rencana pulang hanya untuk dokumen rencana pulang.")
	}
	if plan.PlannedDate != "" && !validDate(plan.PlannedDate) || plan.ControlDate != "" && !validDate(plan.ControlDate) {
		return emrInvalid("Tanggal rencana pulang dan kontrol harus berformat tahun-bulan-tanggal.")
	}
	if plan.ControlDate != "" && plan.PlannedDate != "" && plan.ControlDate < plan.PlannedDate {
		return emrInvalid("Tanggal kontrol tidak boleh sebelum tanggal rencana pulang.")
	}
	if len(plan.Education) > 4000 || len(plan.PatientNotes) > 4000 || len(plan.ControlPlace) > 200 || len(plan.Medications) > 30 {
		return emrInvalid("Edukasi dan catatan maksimal 4000 karakter, tempat kontrol 200, obat pulang 30 resep.")
	}
	if plan.ControlDate != "" && !emrText(plan.ControlPlace, 2, 200) {
		return emrInvalid("Tulis poli atau dokter tujuan kontrol.")
	}
	seen := map[string]bool{}
	for _, m := range plan.Medications {
		id := strings.ToLower(m.OrderID)
		if !emrUUID.MatchString(id) || seen[id] {
			return emrInvalid("Obat pulang harus memilih resep yang berbeda.")
		}
		seen[id] = true
	}
	if final && (!validDate(plan.PlannedDate) || !emrText(plan.Education, 10, 4000)) {
		return emrInvalid("Isi tanggal rencana pulang dan edukasi pasien (minimal 10 karakter) sebelum finalisasi.")
	}
	return nil
}

// bindDischargeMedications accepts only submitted prescriptions of this
// encounter and copies what the patient needs to read on the sheet.
func (s *Service) bindDischargeMedications(ctx context.Context, tx *gorm.DB, facility, encounter string, plan *DischargePlan) error {
	if plan == nil || len(plan.Medications) == 0 {
		if plan != nil {
			plan.Medications = []DischargeMedication{}
		}
		return nil
	}
	for i, m := range plan.Medications {
		var o Order
		if e := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, strings.ToLower(m.OrderID)).Take(&o).Error; e != nil || !strings.EqualFold(o.EncounterID, encounter) || o.Kind != "prescription" {
			return emrInvalid("Obat pulang harus resep pada kunjungan ini.")
		}
		if o.Status != "submitted" {
			return emrConflict("Resep obat pulang harus sudah dikirim dan tidak dibatalkan.")
		}
		plan.Medications[i] = DischargeMedication{OrderID: o.ID, Code: o.Code, Quantity: o.Quantity, Instructions: o.Instructions, Prescription: o.Prescription, Drug: o.SourceSnapshot}
	}
	return nil
}

func (s *Service) registerDischargePlan(mux *http.ServeMux, access identityapi.Access) {
	mux.Handle("POST /api/v1/emr/documents/{id}/prints", access.Require("emr.read")(http.HandlerFunc(s.printDischargePlanHTTP)))
}

// printDischargePlanHTTP numbers each print of a final discharge plan. The
// sheet itself is rendered by the browser from the document.
func (s *Service) printDischargePlanHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	if !emrUUID.MatchString(id) {
		emrFailure(w, emrInvalid("Dokumen harus UUID."))
		return
	}
	copies, e := printing.DecodeCopies(r)
	if e != nil {
		emrFailure(w, emrInvalid("Jumlah salinan tidak sah."))
		return
	}
	var receipt printing.Receipt
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var doc Document
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&doc).Error; e != nil {
			return e
		}
		if _, e := s.authorize(teamRead(r.Context()), tx, p, doc.EncounterID, nil, ""); e != nil {
			return e
		}
		if doc.Kind != dischargePlanKind || doc.Status != "final" {
			return emrConflict("Hanya rencana pulang yang sudah final yang dapat dicetak.")
		}
		var e error
		receipt, e = printing.Record(r.Context(), tx, p.FacilityID, p.ID, dischargePlanKind, doc.ID, httpserver.RequestID(r.Context()), copies, s.now())
		return e
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, http.StatusCreated, receipt)
}
