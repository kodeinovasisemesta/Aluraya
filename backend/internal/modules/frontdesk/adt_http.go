package frontdesk

import (
	"aluraya/backend/internal/platform/httpserver"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"net/http"
)

func adtFailure(w http.ResponseWriter, e error) {
	var state interface{ SQLState() string }
	if errors.As(e, &state) && state.SQLState() == "23P01" {
		fdFailure(w, fdConflict("Interval bed/pasien bertumpang tindih dengan reservasi atau penempatan historis."))
		return
	}
	fdFailure(w, e)
}
func (s *ADTService) answer(w http.ResponseWriter, raw json.RawMessage, replay bool, e error) {
	if e != nil {
		adtFailure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
func (s *ADTService) RegisterRoutes(mux *http.ServeMux, auth interface {
	Require(string) func(http.Handler) http.Handler
}) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/frontdesk/adt/"+path, auth.Require(permission)(h))
	}
	add("GET", "references", "adt.read", s.referencesHTTP)
	add("GET", "board", "adt.read", s.boardHTTP)
	add("GET", "capacity", "adt.read", s.capacityHTTP)
	for _, kind := range []string{"beds", "admissions", "allocations", "transfers", "room-policies"} {
		k := kind
		add("GET", k, "adt.read", func(w http.ResponseWriter, r *http.Request) { s.listHTTP(w, r, k) })
		add("GET", k+"/{id}", "adt.read", func(w http.ResponseWriter, r *http.Request) { s.detailHTTP(w, r, k) })
	}
	add("POST", "beds", "adt.write", func(w http.ResponseWriter, r *http.Request) {
		var in ADTBedInput
		if !fdDecode(w, r, &in) {
			return
		}
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		raw, replay, e := s.operation(r.Context(), p, "register-bed", in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) {
			return s.registerBed(r.Context(), tx, p, in, httpserver.RequestID(r.Context()))
		})
		s.answer(w, raw, replay, e)
	})
	add("POST", "beds/{id}/status", "adt.review", func(w http.ResponseWriter, r *http.Request) {
		var in ADTBedStatusInput
		if !fdDecode(w, r, &in) {
			return
		}
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		id := r.PathValue("id")
		raw, replay, e := s.operation(r.Context(), p, "bed-status:"+id, in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) {
			return s.changeBed(r.Context(), tx, p, id, in, httpserver.RequestID(r.Context()))
		})
		s.answer(w, raw, replay, e)
	})
	add("POST", "admissions", "adt.write", func(w http.ResponseWriter, r *http.Request) {
		var in ADTAdmissionInput
		if !fdDecode(w, r, &in) {
			return
		}
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		raw, replay, e := s.operation(r.Context(), p, "admission-create", in.ADTAction, in, s.guard(r.Context(), p, in.ADTContext), func(tx *gorm.DB) (any, error) {
			return s.createAdmission(r.Context(), tx, p, in, httpserver.RequestID(r.Context()))
		})
		s.answer(w, raw, replay, e)
	})
	for _, action := range []string{"reserve", "place"} {
		a := action
		add("POST", "admissions/{id}/"+a, "adt.write", func(w http.ResponseWriter, r *http.Request) {
			var in ADTPlacementInput
			if !fdDecode(w, r, &in) {
				return
			}
			p, ok := fdPrincipal(w, r)
			if !ok {
				return
			}
			id := r.PathValue("id")
			raw, replay, e := s.operation(r.Context(), p, "admission-"+a+":"+id, in.ADTAction, in, s.guard(r.Context(), p, in.ADTContext), func(tx *gorm.DB) (any, error) {
				if a == "reserve" {
					return s.reserve(r.Context(), tx, p, id, in, httpserver.RequestID(r.Context()))
				}
				return s.place(r.Context(), tx, p, id, in, httpserver.RequestID(r.Context()))
			})
			s.answer(w, raw, replay, e)
		})
	}
	add("POST", "admissions/{id}/cancel", "adt.write", func(w http.ResponseWriter, r *http.Request) { s.patientHTTP(w, r, "admission-cancel") })
	add("POST", "allocations/{id}/expire", "adt.write", func(w http.ResponseWriter, r *http.Request) { s.patientHTTP(w, r, "allocation-expire") })
	add("POST", "allocations/{id}/exit", "adt.write", func(w http.ResponseWriter, r *http.Request) { s.patientHTTP(w, r, "allocation-exit") })
	add("POST", "transfers", "adt.write", func(w http.ResponseWriter, r *http.Request) {
		var in ADTTransferInput
		if !fdDecode(w, r, &in) {
			return
		}
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		raw, replay, e := s.operation(r.Context(), p, "transfer-plan", in.ADTAction, in, s.guard(r.Context(), p, in.ADTContext), func(tx *gorm.DB) (any, error) {
			return s.createTransfer(r.Context(), tx, p, in, httpserver.RequestID(r.Context()))
		})
		s.answer(w, raw, replay, e)
	})
	for _, a := range []string{"receive", "cancel"} {
		action := a
		permission := "adt.write"
		if a == "receive" {
			permission = "adt.review"
		}
		add("POST", "transfers/{id}/"+a, permission, func(w http.ResponseWriter, r *http.Request) { s.patientHTTP(w, r, "transfer-"+action) })
	}
	add("POST", "room-policies", "adt.write", func(w http.ResponseWriter, r *http.Request) {
		var in ADTPolicyInput
		if !fdDecode(w, r, &in) {
			return
		}
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		raw, replay, e := s.operation(r.Context(), p, "room-policy-create", in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) {
			return s.createPolicy(r.Context(), tx, p, in, httpserver.RequestID(r.Context()))
		})
		s.answer(w, raw, replay, e)
	})
	for _, a := range []string{"submit", "approve"} {
		action := a
		permission := "adt.write"
		if a == "approve" {
			permission = "adt.review"
		}
		add("POST", "room-policies/{id}/"+a, permission, func(w http.ResponseWriter, r *http.Request) {
			var in ADTAction
			if !fdDecode(w, r, &in) {
				return
			}
			p, ok := fdPrincipal(w, r)
			if !ok {
				return
			}
			id := r.PathValue("id")
			raw, replay, e := s.operation(r.Context(), p, "room-policy-"+action+":"+id, in, in, nil, func(tx *gorm.DB) (any, error) {
				return s.decidePolicy(r.Context(), tx, p, id, action, in, httpserver.RequestID(r.Context()))
			})
			s.answer(w, raw, replay, e)
		})
	}
	add("GET", "allocations/{id}/tariffs", "adt.write", s.roomTariffsHTTP)
	add("POST", "allocations/{id}/room-charge", "adt.write", func(w http.ResponseWriter, r *http.Request) {
		var in ADTChargeInput
		if !fdDecode(w, r, &in) {
			return
		}
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		id := r.PathValue("id")
		raw, replay, e := s.operation(r.Context(), p, "room-charge:"+id, in.ADTAction, in, s.guard(r.Context(), p, in.ADTContext), func(tx *gorm.DB) (any, error) {
			return s.chargeRoom(r.Context(), tx, p, id, in, httpserver.RequestID(r.Context()))
		})
		s.answer(w, raw, replay, e)
	})
}
func (s *ADTService) patientHTTP(w http.ResponseWriter, r *http.Request, action string) {
	var in ADTPatientAction
	if !fdDecode(w, r, &in) {
		return
	}
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	id, req := r.PathValue("id"), httpserver.RequestID(r.Context())
	raw, replay, e := s.operation(r.Context(), p, action+":"+id, in.ADTAction, in, s.guard(r.Context(), p, in.ADTContext), func(tx *gorm.DB) (any, error) {
		switch action {
		case "admission-cancel":
			return s.cancelAdmission(r.Context(), tx, p, id, in, req)
		case "allocation-expire":
			return s.expire(r.Context(), tx, p, id, in, req)
		case "allocation-exit":
			return s.exit(r.Context(), tx, p, id, in, req)
		case "transfer-receive":
			return s.receiveTransfer(r.Context(), tx, p, id, in, req)
		case "transfer-cancel":
			return s.cancelTransfer(r.Context(), tx, p, id, in, req)
		}
		return nil, fdInvalid("Aksi ADT tidak dikenal.")
	})
	s.answer(w, raw, replay, e)
}
