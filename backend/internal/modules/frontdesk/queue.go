package frontdesk

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) createQueueTicket(ctx context.Context, tx *gorm.DB, enc Encounter, stage, priority string, p identityapi.Principal, request string) (QueueTicket, error) {
	var empty QueueTicket
	prefix := map[string]string{"registration": "R", "clinic": "C", "doctor": "D"}[stage]
	if prefix == "" {
		return empty, fdInvalid("Tahap antrean tidak valid.")
	}
	// Counters are facility/day/stage global: a public token is unambiguous even
	// when the protected display combines several clinics. The sentinel is not a
	// patient/unit identifier and is never presented to clients.
	var sequence int64
	err := tx.WithContext(ctx).Raw(`INSERT INTO frontdesk.queue_counters(facility_id,service_date,unit_id,stage,next_value) VALUES(?,?,'00000000-0000-0000-0000-000000000000',?,2) ON CONFLICT(facility_id,service_date,unit_id,stage) DO UPDATE SET next_value=frontdesk.queue_counters.next_value+1 RETURNING next_value-1`, p.FacilityID, enc.ServiceDate, stage).Scan(&sequence).Error
	if err != nil {
		return empty, err
	}
	item := QueueTicket{ID: wfID(), FacilityID: p.FacilityID, EncounterID: enc.ID, UnitID: enc.UnitID, ScheduleID: enc.ScheduleID, ServiceDate: enc.ServiceDate, Stage: stage, Number: fmt.Sprintf("%s%04d", prefix, sequence), Sequence: sequence, Priority: priority, Status: "waiting", Version: 1, CreatedAt: s.now()}
	if err = tx.Create(&item).Error; err != nil {
		return empty, err
	}
	if err = s.queueEvent(ctx, tx, item, "", "waiting", "created", "", p); err != nil {
		return empty, err
	}
	return item, nil
}
func (s *Service) queueEvent(ctx context.Context, tx *gorm.DB, ticket QueueTicket, from, to, action, reason string, p identityapi.Principal) error {
	at := s.now()
	if action == "start" && ticket.StartedAt != nil {
		at = *ticket.StartedAt
	}
	return tx.WithContext(ctx).Create(&QueueHistory{ID: wfID(), FacilityID: p.FacilityID, TicketID: ticket.ID, FromStatus: from, ToStatus: to, Action: action, Reason: reason, ActorID: p.ID, OccurredAt: at}).Error
}
func (s *Service) transitionQueue(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in MutationInput, action, request string) (QueueTicket, error) {
	var item QueueTicket
	if len(in.Reason) > 1000 {
		return item, fdInvalid("Alasan maksimal 1000 karakter.")
	}
	if !fdUUID.MatchString(id) {
		return item, fdInvalid("ID antrean tidak valid.")
	}
	if e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
		return item, e
	}
	if e := fdVersion(item.Version, in.Version); e != nil {
		return item, e
	}
	var encounter Encounter
	if e := tx.Where("facility_id=? AND id=?", p.FacilityID, item.EncounterID).Take(&encounter).Error; e != nil {
		return item, e
	}
	if encounter.AdministrativeStatus != "registered" {
		return item, fdConflict("Antrean kunjungan administratif terminal tidak dapat diubah.")
	}
	if item.Stage != "registration" && (action == "call" || action == "start") {
		schedule, err := s.lockSchedule(ctx, tx, item.FacilityID, item.ScheduleID)
		if err != nil {
			return item, err
		}
		if schedule.EquipmentID != nil {
			if schedule.Status != "published" || !s.now().Before(schedule.EndsAt) {
				return item, fdConflict("Sesi alat tidak aktif. Koordinasikan jadwal pengganti dengan loket.")
			}
			if err = checkEquipment(ctx, tx, schedule); err != nil {
				return item, err
			}
			if item.Stage == "doctor" && action == "start" && s.now().Before(schedule.StartsAt) {
				return item, fdConflict("Waktu penggunaan alat belum dimulai.")
			}
		}
	}
	from := item.Status
	next := ""
	now := s.now()
	updates := map[string]any{"version": item.Version + 1}
	switch action {
	case "call":
		if from != "waiting" && from != "skipped" {
			return item, fdConflict("Hanya antrean menunggu/dilewati dapat dipanggil.")
		}
		next = "called"
		updates["called_at"] = now
		item.CalledAt = &now
	case "start":
		if from != "called" {
			return item, fdConflict("Panggil antrean sebelum mulai melayani.")
		}
		next = "serving"
		updates["started_at"] = now
		item.StartedAt = &now
	case "skip":
		if from != "called" && from != "serving" {
			return item, fdConflict("Hanya antrean dipanggil/dilayani dapat dilewati.")
		}
		if e := wfReason(in.Reason); e != nil {
			return item, e
		}
		next = "skipped"
		updates["skipped_at"] = now
		item.SkippedAt = &now
	case "finish":
		if from != "serving" {
			return item, fdConflict("Hanya antrean sedang dilayani dapat diselesaikan.")
		}
		next = "finished"
		updates["finished_at"] = now
		item.FinishedAt = &now
	case "cancel":
		if from == "finished" || from == "cancelled" {
			return item, fdConflict("Antrean terminal tidak dapat dibatalkan ulang.")
		}
		if e := wfReason(in.Reason); e != nil {
			return item, e
		}
		next = "cancelled"
		updates["cancelled_at"] = now
		item.CancelledAt = &now
	default:
		return item, fdInvalid("Aksi antrean tidak valid.")
	}
	updates["status"] = next
	if e := tx.Model(&item).Updates(updates).Error; e != nil {
		return item, e
	}
	if e := tx.Where("facility_id=? AND id=?", p.FacilityID, item.ID).Take(&item).Error; e != nil {
		return item, e
	}
	if e := s.queueEvent(ctx, tx, item, from, next, action, in.Reason, p); e != nil {
		return item, e
	}
	if next == "finished" && item.Stage != "doctor" {
		nextStage := "clinic"
		if item.Stage == "clinic" {
			nextStage = "doctor"
		}
		if _, e := s.createQueueTicket(ctx, tx, encounter, nextStage, item.Priority, p, request); e != nil {
			return item, e
		}
	}
	if e := s.event(ctx, tx, p, "frontdesk.queue."+action, "frontdesk_queue", item.ID, request); e != nil {
		return item, e
	}
	return item, nil
}
func (s *Service) queueTransitionHTTP(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		var in MutationInput
		if !fdDecode(w, r, &in) {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		s.wfHTTP(w, r, p, "queue."+id+"."+action, in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
			return s.transitionQueue(r.Context(), tx, p, id, in, action, requestID(r))
		})
	}
}
func wfQueueStatus(value string) bool {
	switch value {
	case "waiting", "called", "serving", "skipped", "finished", "cancelled":
		return true
	}
	return false
}
func (s *Service) queueQuery(r *http.Request, p identityapi.Principal) (*gorm.DB, int, int, error) {
	limit, offset, e := fdPagination(r)
	if e != nil {
		return nil, 0, 0, e
	}
	q, e := wfListFilter(s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID), r)
	if e != nil {
		return nil, 0, 0, e
	}
	if date := r.URL.Query().Get("date"); date == "" {
		q = q.Where("service_date=?", wfDate(s.now()))
	}
	if stage := r.URL.Query().Get("stage"); stage != "" {
		if stage != "registration" && stage != "clinic" && stage != "doctor" {
			return nil, 0, 0, fdInvalid("Tahap antrean tidak valid.")
		}
		q = q.Where("stage=?", stage)
	}
	if status := r.URL.Query().Get("status"); status != "" {
		if !wfQueueStatus(status) {
			return nil, 0, 0, fdInvalid("Status antrean tidak valid.")
		}
		q = q.Where("status=?", status)
	}
	return q.Limit(limit).Offset(offset), limit, offset, nil
}
func (s *Service) listQueueHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	q, limit, offset, e := s.queueQuery(r, p)
	if e != nil {
		fdFailure(w, e)
		return
	}
	items := []QueueTicket{}
	if e = q.Order("CASE WHEN priority='priority' THEN 0 ELSE 1 END,sequence,id").Find(&items).Error; e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) queueDisplayHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	q, limit, offset, e := s.queueQuery(r, p)
	if e != nil {
		fdFailure(w, e)
		return
	}
	tickets := []QueueTicket{}
	if r.URL.Query().Get("status") == "" {
		q = q.Where("status IN ?", []string{"waiting", "called", "serving", "skipped"})
	}
	if e = q.Order("CASE WHEN status='called' THEN 0 WHEN status='serving' THEN 1 ELSE 2 END,CASE WHEN priority='priority' THEN 0 ELSE 1 END,sequence,id").Limit(limit + 1).Find(&tickets).Error; e != nil {
		fdFailure(w, e)
		return
	}
	hasMore := len(tickets) > limit
	if hasMore {
		tickets = tickets[:limit]
	}
	type item struct {
		Number string `json:"number"`
		Stage  string `json:"stage"`
		Status string `json:"status"`
	}
	items := []item{}
	for _, ticket := range tickets {
		items = append(items, item{ticket.Number, ticket.Stage, ticket.Status})
	}
	fdRespond(w, 200, map[string]any{"items": items, "generated_at": s.now(), "limit": limit, "offset": offset, "has_more": hasMore})
}
func (s *Service) getQueueHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !fdUUID.MatchString(id) {
		fdFailure(w, fdInvalid("ID antrean tidak valid."))
		return
	}
	var item QueueTicket
	if e := s.db.WithContext(r.Context()).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
		fdFailure(w, e)
		return
	}
	history := []QueueHistory{}
	if e := s.db.WithContext(r.Context()).Where("facility_id=? AND ticket_id=?", p.FacilityID, id).Order("occurred_at,id").Find(&history).Error; e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"item": item, "history": history})
}
