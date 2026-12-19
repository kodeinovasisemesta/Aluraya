package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"aluraya/backend/internal/modules/care"
	"aluraya/backend/internal/modules/diagnostics"
	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/finance"
	"aluraya/backend/internal/modules/frontdesk"
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/modules/people"
	"aluraya/backend/internal/modules/pharmacy"
	"aluraya/backend/internal/modules/revenue"
	"aluraya/backend/internal/modules/supply"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

type workspaceTasks struct {
	AsOf  time.Time     `json:"as_of"`
	Items worklist.List `json:"items"`
}

// Return only current actionable work. Completing an action in the owning
// module retires its notification without a second state machine or inbox.
func readTasks(tx *gorm.DB, p identity.Principal, nursing *care.Service, records *emr.Service, now time.Time) (workspaceTasks, error) {
	out := workspaceTasks{AsOf: now, Items: worklist.List{}}
	day := now.In(time.FixedZone("WIB", 7*60*60)).Format(time.DateOnly)
	for _, read := range []func() error{
		func() error { return frontdesk.DeskTasks(tx, p, day, &out.Items) },
		func() error { return nursing.AssessmentTasks(tx, p, now, &out.Items) },
		func() error { return records.DoctorTasks(tx, p, now, &out.Items) },
		func() error { return diagnostics.DiagnosticTasks(tx, p, &out.Items) },
		func() error { return pharmacy.PrescriptionTasks(tx, p, &out.Items) },
		func() error { return emr.PendingTariffTasks(tx, p, &out.Items) },
		func() error { return care.CareTariffTasks(tx, p, &out.Items) },
		func() error { return revenue.BillingTasks(tx, p, &out.Items) },
		func() error { return supply.WarehouseTasks(tx, p, &out.Items) },
		func() error { return supply.EquipmentTasks(tx, p, &out.Items) },
		func() error { return people.WorkforceTasks(tx, p, &out.Items) },
		func() error { return finance.JournalTasks(tx, p, &out.Items) },
	} {
		if err := read(); err != nil {
			return workspaceTasks{}, err
		}
	}
	return out, nil
}

func registerWorkspaceTasks(mux *http.ServeMux, db *gorm.DB, access *identity.Service, nursing *care.Service, records *emr.Service) {
	mux.Handle("GET /api/v1/workspace/tasks", access.SessionRead(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-store")
		p, ok := identity.PrincipalFromContext(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "TASK_FILTER", "message": "Daftar tugas mengikuti sesi aktif."}})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		var out workspaceTasks
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var err error
			out, err = readTasks(tx, p, nursing, records, time.Now().UTC())
			if err != nil {
				return err
			}
			return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "workspace.tasks.read", ObjectType: "workspace", RequestID: httpserver.RequestID(ctx), Outcome: "success"})
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "TASKS_UNAVAILABLE", "message": "Tugas belum dapat dimuat. Coba perbarui kembali."}})
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	})))
}
