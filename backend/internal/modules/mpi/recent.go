package mpi

import (
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// The recent list is a compact identity preview. Do not load the full MPI
// record, its identifiers, contact details, or relationships for this view.
type recentPatient struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	MRN            string    `json:"mrn"`
	BirthDate      *string   `json:"birth_date"`
	Sex            string    `json:"sex"`
	IdentityStatus string    `json:"identity_status"`
	CreatedAt      time.Time `json:"created_at"`
}

func recentPagination(rawQuery string) (int, int, error) {
	params, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, 0, mpiInvalid("Parameter daftar pasien terbaru tidak valid.")
	}
	limit, offset := 10, 0
	for key, values := range params {
		if key != "limit" && key != "offset" {
			return 0, 0, mpiInvalid("Daftar pasien terbaru hanya menerima limit dan offset.")
		}
		if len(values) != 1 {
			return 0, 0, mpiInvalidField(key, "Gunakan satu nilai untuk setiap parameter halaman.")
		}
		n, err := strconv.ParseUint(values[0], 10, 32)
		if key == "limit" {
			if err != nil || n < 1 || n > 20 {
				return 0, 0, mpiInvalidField(key, "Jumlah pasien per halaman harus antara 1 dan 20.")
			}
			limit = int(n)
		} else {
			if err != nil || n > 100000 {
				return 0, 0, mpiInvalidField(key, "Posisi awal harus antara 0 dan 100000.")
			}
			offset = int(n)
		}
	}
	return limit, offset, nil
}

func (s *Service) recentHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, err := recentPagination(r.URL.RawQuery)
	if err != nil {
		mpiFailure(w, err)
		return
	}
	items := []recentPatient{}
	err = s.db.WithContext(r.Context()).Table("mpi.patients").
		Select("id, name, mrn, to_char(birth_date, 'YYYY-MM-DD') AS birth_date, sex, identity_status, created_at").
		Where("facility_id = ? AND status = 'active' AND merged_into IS NULL", p.FacilityID).
		Order("created_at DESC, id DESC").Limit(limit + 1).Offset(offset).Find(&items).Error
	if err != nil {
		mpiFailure(w, err)
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	if err := s.readAudit(r, p, "mpi.patient.recent", ""); err != nil {
		mpiFailure(w, err)
		return
	}
	mpiRespond(w, http.StatusOK, map[string]any{"items": items, "has_more": hasMore, "limit": limit, "offset": offset})
}
