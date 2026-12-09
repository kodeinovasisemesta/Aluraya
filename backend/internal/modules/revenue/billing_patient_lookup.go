package revenue

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// billingPatientLookup is not a general MPI search. The identifier is carried
// in the request body and is never included in the audit event or a URL.
func (s *BillingService) billingPatientLookup(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		MRN string `json:"mrn"`
	}
	if !revDecode(w, r, &in) {
		return
	}
	if !utf8.ValidString(in.MRN) || strings.IndexFunc(in.MRN, unicode.IsControl) >= 0 {
		bFailure(w, bInvalid("Nomor RM harus diisi lengkap dan valid."))
		return
	}
	in.MRN = strings.TrimSpace(in.MRN)
	if len(in.MRN) < 2 || len(in.MRN) > 80 {
		bFailure(w, bInvalid("Nomor RM harus diisi lengkap dan valid."))
		return
	}
	var result map[string]any
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		ctx := r.Context()
		if e := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); e != nil {
			return bForbidden("Akun petugas tidak aktif pada fasilitas ini.")
		}
		if s.ports.MPIExactMRN == nil || s.ports.MPIIdentitySnapshots == nil {
			return bUnavailable("Pencocokan identitas Billing belum tersedia.")
		}
		resolved, e := s.ports.MPIExactMRN.ResolveExactMRN(ctx, tx, p.FacilityID, in.MRN)
		if errors.Is(e, mpiapi.ErrAmbiguousMRN) {
			return bConflict("Nomor RM tidak dapat dicocokkan secara unik; hubungi petugas identitas.")
		}
		if e != nil {
			return e
		}
		snap, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, resolved.RequestedPatientID)
		if e != nil {
			return e
		}
		if snap.Canonical.ID != resolved.CanonicalPatientID || snap.Canonical.Version != resolved.Version {
			return bConflict("Identitas berubah; lakukan pencocokan ulang.")
		}
		patient := snap.Canonical
		result = map[string]any{"item": map[string]any{
			"patient":       map[string]any{"id": patient.ID, "mrn": patient.MRN, "name": patient.Name, "birth_date": patient.BirthDate, "sex": patient.Sex, "version": patient.Version},
			"matched_alias": resolved.RequestedPatientID != resolved.CanonicalPatientID,
		}}
		return s.event(ctx, tx, p, "patient_lookup_read", "billing_patient_lookup", "", 0, nil, httpserver.RequestID(ctx))
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		bFailure(w, &billingProblem{404, "BILLING_NOT_FOUND", "Identitas untuk nomor RM tidak ditemukan pada fasilitas ini."})
		return
	}
	if err != nil {
		bFailure(w, err)
		return
	}
	revRespond(w, http.StatusOK, result)
}
