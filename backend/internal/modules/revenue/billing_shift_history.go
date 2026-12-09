package revenue

import (
	"net/http"
	"strings"

	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// shiftHistory exposes only the selected facility's append-only shift snapshots.
// Each page is audited and failure to record audit fails the entire read.
func (s *BillingService) shiftHistory(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	if !revUUID.MatchString(id) {
		bFailure(w, gorm.ErrRecordNotFound)
		return
	}
	limit, offset, err := chargePage(r)
	if err != nil {
		bFailure(w, err)
		return
	}
	var result any
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		ctx := r.Context()
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if _, e := s.shift(ctx, tx, p.FacilityID, id); e != nil {
			return e
		}
		rows := []BillingHistory{}
		if e := tx.Where("facility_id=? AND object_type='shift' AND object_id=?", p.FacilityID, id).Order("version DESC,id DESC").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return e
		}
		result = bPage(rows, limit, offset)
		return s.event(ctx, tx, p, "shift_history_read", "shift", id, 0, nil, httpserver.RequestID(ctx))
	})
	if err != nil {
		bFailure(w, err)
		return
	}
	revRespond(w, http.StatusOK, result)
}
