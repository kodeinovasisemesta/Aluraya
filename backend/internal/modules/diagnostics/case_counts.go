package diagnostics

import (
	"net/http"

	"gorm.io/gorm"
)

// caseCountsHTTP returns the number of lab/radiology cases per status for the
// stage tabs (D2). It applies the same kind filter as the case list, so a lab
// officer only counts lab cases. Counts only; no patient data.
func (s *Service) caseCountsHTTP() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		counts := map[string]int64{"accepted": 0, "started": 0, "performed": 0, "released": 0, "cancelled": 0}
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(r.Context(), tx, p); e != nil {
				return e
			}
			k := r.URL.Query().Get("kind")
			if k != "" && k != "lab" && k != "radiology" {
				return invalid("Jenis kasus tidak valid.")
			}
			k, e := kindFilter(p, k)
			if e != nil {
				return e
			}
			q := tx.Model(&Case{}).Select("status, count(*) AS n").Where("facility_id=?", p.FacilityID)
			if k != "" {
				q = q.Where("kind=?", k)
			}
			var rows []struct {
				Status string
				N      int64
			}
			if e = q.Group("status").Scan(&rows).Error; e != nil {
				return e
			}
			for _, row := range rows {
				counts[row.Status] = row.N
			}
			return nil
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"counts": counts})
	}
}
