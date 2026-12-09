package supply

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	for _, kind := range []string{"items", "locations", "batches", "balances", "movements", "reservations", "counts", "reconciliation", "references"} {
		mux.Handle("GET /api/v1/supply/"+kind, access.Require("supply.read")(s.listHTTP(kind)))
	}
	mux.Handle("GET /api/v1/supply/batches/{id}", access.Require("supply.read")(http.HandlerFunc(s.batchHTTP)))
	for _, kind := range []string{"items", "locations", "batches", "receipts", "transfers", "reservations", "counts"} {
		mux.Handle("POST /api/v1/supply/"+kind, access.Require("supply.write")(s.mutateHTTP(kind)))
	}
	for _, kind := range []string{"items", "locations"} {
		mux.Handle("PATCH /api/v1/supply/"+kind+"/{id}", access.Require("supply.write")(s.mutateHTTP(kind+"/patch")))
	}
	mux.Handle("POST /api/v1/supply/batches/{id}/status", access.Require("supply.review")(s.mutateHTTP("batches/status")))
	mux.Handle("POST /api/v1/supply/reservations/{id}/release", access.Require("supply.write")(s.mutateHTTP("reservations/release")))
	mux.Handle("POST /api/v1/supply/counts/{id}/approve", access.Require("supply.review")(s.mutateHTTP("counts/approve")))
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, e error) {
	var p *problem
	if errors.As(e, &p) {
		respond(w, p.Status, map[string]any{"error": map[string]string{"code": p.Code, "message": p.Message}})
		return
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		respond(w, 404, map[string]any{"error": map[string]string{"code": "SUPPLY_NOT_FOUND", "message": "Objek persediaan tidak ditemukan pada fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(e, &state) && (state.SQLState() == "23505" || state.SQLState() == "23503" || state.SQLState() == "23514") {
		respond(w, 409, map[string]any{"error": map[string]string{"code": "SUPPLY_CONSTRAINT", "message": "Sumber, serial, versi atau referensi stok tidak sesuai."}})
		return
	}
	respond(w, 503, map[string]any{"error": map[string]string{"code": "SUPPLY_UNAVAILABLE", "message": "Layanan persediaan belum tersedia."}})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		failure(w, &problem{415, "JSON_REQUIRED", "Gunakan JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 96<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		failure(w, invalid("Isi JSON tidak valid; kuantitas dan konversi harus string desimal."))
		return false
	}
	return true
}
func principal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		failure(w, &problem{401, "UNAUTHENTICATED", "Silakan masuk."})
	}
	return p, ok
}
func pagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for k, out := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.URL.Query().Get(k); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil {
				return 0, 0, invalid("Pagination tidak valid.")
			}
			*out = n
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, invalid("Limit1–100 dan offset0–100000.")
	}
	return limit, offset, nil
}
func (s *Service) mutateHTTP(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		obj := strings.ToLower(r.PathValue("id"))
		key := ""
		var input any
		var fn func(*gorm.DB) (any, error)
		ctx := r.Context()
		req := httpserver.RequestID(ctx)
		switch op {
		case "items":
			var in ItemInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = in
			fn = func(tx *gorm.DB) (any, error) { return s.createItem(ctx, tx, p, in, req) }
		case "locations":
			var in LocationInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = in
			fn = func(tx *gorm.DB) (any, error) { return s.createLocation(ctx, tx, p, in, req) }
		case "batches":
			var in BatchInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = in
			fn = func(tx *gorm.DB) (any, error) { return s.createBatch(ctx, tx, p, in, req) }
		case "items/patch", "locations/patch":
			var in PatchInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) {
				return s.patchMaster(ctx, tx, p, strings.Split(op, "/")[0], obj, in, req)
			}
		case "batches/status":
			var in StateInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) { return s.batchStatus(ctx, tx, p, obj, in, req) }
		case "receipts":
			var in ReceiptInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = in
			fn = func(tx *gorm.DB) (any, error) { return s.receive(ctx, tx, p, in, req) }
		case "transfers":
			var in TransferInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = in
			fn = func(tx *gorm.DB) (any, error) { return s.transfer(ctx, tx, p, in, req) }
		case "reservations":
			var in ReserveInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = in
			fn = func(tx *gorm.DB) (any, error) {
				v, e := s.apply(ctx, tx, p, "reserve", supplyapi.Command{SourceDomain: "development.manual", SourceKey: in.SourceKey, SourceRevision: 1, BatchID: in.BatchID, LocationID: in.LocationID, BaseQuantity: in.BaseQuantity, Reason: in.Reason}, req)
				if e != nil {
					return nil, e
				}
				var row Reservation
				if e = tx.Where("facility_id=? AND id=?", p.FacilityID, v.ReservationID).Take(&row).Error; e != nil {
					return nil, e
				}
				return map[string]any{"item": row}, nil
			}
		case "reservations/release":
			var in ReleaseInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) {
				row, e := s.reservation(ctx, tx, p.FacilityID, obj)
				if e != nil {
					return nil, e
				}
				if row.SourceDomain != "development.manual" {
					return nil, forbidden("Reservasi ini harus diproses oleh modul sumbernya.")
				}
				_, e = s.apply(ctx, tx, p, "release", supplyapi.Command{SourceDomain: row.SourceDomain, SourceKey: row.SourceKey, SourceRevision: row.SourceRevision + 1, ReservationID: obj, ExpectedVersion: in.Version, Reason: in.Reason}, req)
				if e != nil {
					return nil, e
				}
				if e = tx.Where("facility_id=? AND id=?", p.FacilityID, obj).Take(&row).Error; e != nil {
					return nil, e
				}
				return map[string]any{"item": row}, nil
			}
		case "counts":
			var in CountInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = in
			fn = func(tx *gorm.DB) (any, error) { return s.createCount(ctx, tx, p, in, req) }
		case "counts/approve":
			var in ApproveInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) { return s.approveCount(ctx, tx, p, obj, in, req) }
		default:
			failure(w, invalid("Operasi tidak tersedia."))
			return
		}
		raw, replay, e := s.operation(ctx, p, op, key, input, fn)
		if e != nil {
			failure(w, e)
			return
		}
		status := 201
		if replay {
			status = 200
		}
		respond(w, status, raw)
	}
}
func queryFilters(q *gorm.DB, r *http.Request, prefix string) (*gorm.DB, error) {
	for _, k := range []string{"item_id", "batch_id", "location_id"} {
		if v := r.URL.Query().Get(k); v != "" {
			if !uuidRE.MatchString(v) {
				return q, invalid("Filter ID tidak valid.")
			}
			q = q.Where(prefix+k+"=?", v)
		}
	}
	return q, nil
}
func (s *Service) listHTTP(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		limit, offset, e := pagination(r)
		if e != nil {
			failure(w, e)
			return
		}
		var result any
		e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
				return forbidden("Akun petugas tidak aktif.")
			}
			q := tx.Where("facility_id=?", p.FacilityID).Order("created_at DESC,id").Limit(limit).Offset(offset)
			switch kind {
			case "references":
				k := r.URL.Query().Get("kind")
				if (k != "drug" && k != "warehouse") || s.ports.ListReferences == nil {
					return invalid("Jenis referensi drug atau warehouse wajib dipilih.")
				}
				items, err := s.ports.ListReferences(r.Context(), tx, p.FacilityID, k, s.now(), limit, offset)
				if err != nil {
					return err
				}
				if items == nil {
					items = []json.RawMessage{}
				}
				result = items
			case "items":
				items := []Item{}
				if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
					if len(search) > 100 {
						return invalid("Pencarian terlalu panjang.")
					}
					q = q.Where("code ILIKE ? OR name ILIKE ?", "%"+search+"%", "%"+search+"%")
				}
				if e := q.Find(&items).Error; e != nil {
					return e
				}
				result = items
			case "locations":
				items := []Location{}
				if e := q.Find(&items).Error; e != nil {
					return e
				}
				result = items
			case "batches":
				items := []Batch{}
				if v := r.URL.Query().Get("item_id"); v != "" {
					if !uuidRE.MatchString(v) {
						return invalid("Filter item tidak valid.")
					}
					q = q.Where("item_id=?", v)
				}
				if e := q.Find(&items).Error; e != nil {
					return e
				}
				result = items
			case "movements":
				items := []Movement{}
				var err error
				q, err = queryFilters(q, r, "")
				if err != nil {
					return err
				}
				if e := q.Find(&items).Error; e != nil {
					return e
				}
				result = items
			case "reservations":
				items := []Reservation{}
				for _, k := range []string{"batch_id", "location_id"} {
					if v := r.URL.Query().Get(k); v != "" {
						if !uuidRE.MatchString(v) {
							return invalid("Filter tidak valid.")
						}
						q = q.Where(k+"=?", v)
					}
				}
				if e := q.Find(&items).Error; e != nil {
					return e
				}
				result = items
			case "counts":
				items := []Count{}
				for _, k := range []string{"batch_id", "location_id"} {
					if v := r.URL.Query().Get(k); v != "" {
						if !uuidRE.MatchString(v) {
							return invalid("Filter tidak valid.")
						}
						q = q.Where(k+"=?", v)
					}
				}
				if e := q.Find(&items).Error; e != nil {
					return e
				}
				result = items
			case "balances":
				items, err := s.balanceViews(r.Context(), tx, p.FacilityID, r, limit, offset)
				if err != nil {
					return err
				}
				result = items
			case "reconciliation":
				items, err := s.reconcile(r.Context(), tx, p.FacilityID, r, limit, offset)
				if err != nil {
					return err
				}
				consistent := true
				for _, i := range items {
					if !i.Consistent {
						consistent = false
					}
				}
				result = map[string]any{"items": items, "consistent": consistent, "limit": limit, "offset": offset}
				return nil
			}
			return nil
		})
		if e != nil {
			failure(w, e)
			return
		}
		if kind == "reconciliation" {
			respond(w, 200, result)
		} else {
			respond(w, 200, map[string]any{"items": result, "limit": limit, "offset": offset})
		}
	}
}
func (s *Service) batchHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var b Batch
	history := []History{}
	if !uuidRE.MatchString(r.PathValue("id")) {
		failure(w, invalid("ID batch tidak valid."))
		return
	}
	if e := s.db.WithContext(r.Context()).Where("facility_id=? AND id=?", p.FacilityID, r.PathValue("id")).Take(&b).Error; e != nil {
		failure(w, e)
		return
	}
	if e := s.db.WithContext(r.Context()).Where("facility_id=? AND object_type='batch' AND object_id=?", p.FacilityID, b.ID).Order("version").Limit(200).Find(&history).Error; e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": b, "history": history})
}
func (s *Service) balanceViews(ctx context.Context, tx *gorm.DB, facility string, r *http.Request, limit, offset int) ([]BalanceView, error) {
	items := []BalanceView{}
	q := tx.Table("supply.balances AS bal").Select("bal.*,b.code AS batch_code,b.status AS batch_status,b.expires_on,i.code AS item_code,i.name AS item_name,i.base_unit,l.code AS location_code").Joins("JOIN supply.batches b ON b.id=bal.batch_id AND b.facility_id=bal.facility_id").Joins("JOIN supply.items i ON i.id=bal.item_id AND i.facility_id=bal.facility_id").Joins("JOIN supply.locations l ON l.id=bal.location_id AND l.facility_id=bal.facility_id").Where("bal.facility_id=?", facility).Order("i.code,b.code,l.code,bal.id").Limit(limit).Offset(offset)
	var e error
	q, e = queryFilters(q, r, "bal.")
	if e != nil {
		return items, e
	}
	if e = q.Scan(&items).Error; e != nil {
		return items, e
	}
	for j := range items {
		v := &items[j]
		b, i, e := s.batch(ctx, tx, facility, v.BatchID)
		if e != nil {
			return items, e
		}
		v.Blocked = !s.eligible(b, i)
		v.ExpiresOn = b.ExpiresOn
		if _, e = s.location(ctx, tx, facility, v.LocationID, true); e != nil {
			var p *problem
			if errors.As(e, &p) && p.Status == 409 {
				v.Blocked = true
			} else {
				return items, e
			}
		}
		v.Available = decimal.MustParse("0")
		if !v.Blocked {
			v.Available, e = v.OnHand.Sub(v.Reserved)
			if e != nil {
				return items, e
			}
		}
	}
	return items, nil
}

type Reconciliation struct {
	BatchID             string          `json:"batch_id"`
	LocationID          string          `json:"location_id"`
	OnHand              decimal.Decimal `json:"on_hand"`
	LedgerQuantity      decimal.Decimal `json:"ledger_quantity"`
	Reserved            decimal.Decimal `json:"reserved"`
	ReservationQuantity decimal.Decimal `json:"reservation_quantity"`
	Consistent          bool            `json:"consistent"`
}

func (s *Service) reconcile(ctx context.Context, tx *gorm.DB, facility string, r *http.Request, limit, offset int) ([]Reconciliation, error) {
	items := []Reconciliation{}
	q := tx.WithContext(ctx).Table("supply.balances AS bal").Select(`bal.batch_id,bal.location_id,bal.on_hand,bal.reserved,COALESCE((SELECT sum(m.delta) FROM supply.movements m WHERE m.facility_id=bal.facility_id AND m.batch_id=bal.batch_id AND m.location_id=bal.location_id),0)::numeric(20,4) AS ledger_quantity,COALESCE((SELECT sum(r.base_quantity) FROM supply.reservations r WHERE r.facility_id=bal.facility_id AND r.batch_id=bal.batch_id AND r.location_id=bal.location_id AND r.status='active'),0)::numeric(20,4) AS reservation_quantity`).Where("bal.facility_id=?", facility).Order("bal.batch_id,bal.location_id").Limit(limit).Offset(offset)
	var e error
	q, e = queryFilters(q, r, "bal.")
	if e != nil {
		return items, e
	}
	if e = q.Scan(&items).Error; e != nil {
		return items, e
	}
	for j := range items {
		items[j].Consistent = items[j].OnHand.Cmp(items[j].LedgerQuantity) == 0 && items[j].Reserved.Cmp(items[j].ReservationQuantity) == 0
	}
	return items, nil
}
