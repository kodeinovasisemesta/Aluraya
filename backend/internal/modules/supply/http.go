package supply

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	for _, kind := range []string{"items", "locations", "batches", "balances", "movements", "reservations", "counts", "transfers", "reconciliation", "references"} {
		mux.Handle("GET /api/v1/supply/"+kind, access.Require("supply.read")(s.listHTTP(kind)))
	}
	mux.Handle("GET /api/v1/supply/batches/{id}", access.Require("supply.read")(http.HandlerFunc(s.batchHTTP)))
	for _, kind := range []string{"items", "locations", "batches", "receipts", "reservations", "counts"} {
		mux.Handle("POST /api/v1/supply/"+kind, access.Require("supply.write")(s.mutateHTTP(kind)))
	}
	mux.Handle("POST /api/v1/supply/transfers", access.Require("supply.write")(s.mutateHTTP("transfers/request")))
	for action, permission := range map[string]string{"dispatch": "review", "reject": "review", "receive": "write", "return": "write"} {
		mux.Handle("POST /api/v1/supply/transfers/{id}/"+action, access.Require("supply."+permission)(s.mutateHTTP("transfers/"+action)))
	}
	for _, kind := range []string{"items", "locations"} {
		mux.Handle("PATCH /api/v1/supply/"+kind+"/{id}", access.Require("supply.write")(s.mutateHTTP(kind+"/patch")))
	}
	for _, kind := range []string{"equipment", "equipment-assets"} {
		mux.Handle("GET /api/v1/supply/"+kind, equipmentAccess(access, "read", s.listHTTP(kind)))
	}
	mux.Handle("GET /api/v1/supply/equipment/{id}/history", equipmentAccess(access, "read", s.listHTTP("equipment/history")))
	mux.Handle("POST /api/v1/supply/equipment", equipmentAccess(access, "write", s.mutateHTTP("equipment/register")))
	for _, action := range []string{"reassign", "damage", "plan", "reschedule", "start", "complete"} {
		mux.Handle("POST /api/v1/supply/equipment/{id}/"+action, equipmentAccess(access, "write", s.mutateHTTP("equipment/"+action)))
	}
	mux.Handle("POST /api/v1/supply/equipment/{id}/review", equipmentAccess(access, "review", s.mutateHTTP("equipment/review")))
	mux.Handle("GET /api/v1/supply/reorder-rules", access.Require("supply.read")(s.listHTTP("reorder-rules")))
	mux.Handle("POST /api/v1/supply/reorder-rules", access.Require("supply.review")(s.mutateHTTP("reorder-rules")))
	// Stock users do not automatically gain access to purchasing prices.
	for _, kind := range []string{"suppliers", "purchase-orders", "purchase-returns"} {
		mux.Handle("GET /api/v1/supply/"+kind, procurementAccess(access, "read", s.listHTTP(kind)))
		mux.Handle("POST /api/v1/supply/"+kind, procurementAccess(access, "write", s.mutateHTTP(kind)))
	}
	mux.Handle("GET /api/v1/supply/purchase-prices", procurementAccess(access, "read", s.listHTTP("purchase-prices")))
	for _, view := range []string{"orders", "suppliers"} {
		mux.Handle("GET /api/v1/supply/purchase-prices/{id}/"+view, procurementAccess(access, "read", s.listHTTP("purchase-prices/"+view)))
	}
	for _, kind := range []string{"budgets", "requisitions"} {
		mux.Handle("GET /api/v1/supply/"+kind, procurementAccess(access, "read", s.listHTTP(kind)))
	}
	mux.Handle("POST /api/v1/supply/budgets", procurementAccess(access, "review", s.mutateHTTP("budgets")))
	mux.Handle("POST /api/v1/supply/requisitions", procurementAccess(access, "write", s.mutateHTTP("requisitions")))
	for action, permission := range map[string]string{"quotes": "write", "order": "write", "award": "review", "decline": "review"} {
		mux.Handle("POST /api/v1/supply/requisitions/{id}/"+action, procurementAccess(access, permission, s.mutateHTTP("requisitions/"+action)))
	}
	for _, action := range []string{"approve", "reject"} {
		mux.Handle("POST /api/v1/supply/purchase-returns/{id}/"+action, procurementAccess(access, "review", s.mutateHTTP("purchase-returns/"+action)))
	}
	mux.Handle("POST /api/v1/supply/purchase-orders/{id}/approve", procurementAccess(access, "review", s.mutateHTTP("purchase-orders/approve")))
	mux.Handle("POST /api/v1/supply/purchase-orders/{id}/cancel", procurementAccess(access, "review", s.mutateHTTP("purchase-orders/cancel")))
	mux.Handle("POST /api/v1/supply/purchase-orders/{id}/receive", procurementAccess(access, "write", s.mutateHTTP("purchase-orders/receive")))
	mux.Handle("POST /api/v1/supply/batches/{id}/status", access.Require("supply.review")(s.mutateHTTP("batches/status")))
	mux.Handle("POST /api/v1/supply/reservations/{id}/release", access.Require("supply.write")(s.mutateHTTP("reservations/release")))
	mux.Handle("POST /api/v1/supply/counts/{id}/submit", access.Require("supply.write")(s.mutateHTTP("counts/submit")))
	mux.Handle("GET /api/v1/supply/disposals", access.Require("supply.read")(s.listHTTP("disposals")))
	mux.Handle("POST /api/v1/supply/disposals", access.Require("supply.write")(s.mutateHTTP("disposals")))
	for _, kind := range []string{"counts", "disposals"} {
		mux.Handle("GET /api/v1/supply/"+kind+"/{id}/history", access.Require("supply.read")(s.listHTTP(kind+"/history")))
		for action, perm := range map[string]string{"approve": "review", "reject": "review", "cancel": "write"} {
			mux.Handle("POST /api/v1/supply/"+kind+"/{id}/"+action, access.Require("supply."+perm)(s.mutateHTTP(kind+"/"+action)))
		}
	}
}

func equipmentAccess(access identityapi.Access, action string, next http.Handler) http.Handler {
	return access.Require("supply.equipment." + action)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		if !p.HasPermission("supply.read") || !p.HasPermission("supply.equipment.read") {
			failure(w, forbidden("Izin register alat diperlukan."))
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func procurementAccess(access identityapi.Access, action string, next http.Handler) http.Handler {
	return access.Require("supply.procurement." + action)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		if !p.HasPermission("supply.read") || !p.HasPermission("supply.procurement.read") || !p.HasPermission("supply."+action) {
			failure(w, forbidden("Izin stok dan pengadaan diperlukan untuk tindakan ini."))
			return
		}
		next.ServeHTTP(w, r)
	}))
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
	var pgErr *pgconn.PgError
	if errors.As(e, &pgErr) {
		switch pgErr.ConstraintName {
		case "transfer_source":
			failure(w, conflict("Nomor permintaan transfer sudah digunakan di fasilitas ini."))
			return
		case "serial_in_transit":
			failure(w, conflict("Nomor seri masih dalam perjalanan atau sudah tercatat di lokasi lain."))
			return
		case "reorder_changed", "reorder_destination":
			failure(w, conflict("Periksa kembali kebutuhan dan lokasi tujuan stok minimum."))
			return
		case "disposals_facility_id_document_number_key":
			failure(w, conflict("Nomor berita acara sudah dipakai."))
			return
		case "stock_control_busy", "disposal_outstanding":
			failure(w, conflict("Selesaikan terlebih dahulu opname atau pemusnahan yang masih terbuka untuk batch dan lokasi ini."))
			return
		case "equipment_serial", "equipment_registration", "equipment_asset_id_key":
			failure(w, conflict("Periksa kartu aset yang sudah disetujui dan belum didaftarkan, nomor seri unik serta tanggal jatuh tempo."))
			return
		case "equipment_ticket", "equipment_work":
			failure(w, conflict("Nomor tiket atau perintah kerja sudah dipakai."))
			return
		case "equipment_transition", "equipment_revision":
			failure(w, conflict("Periksa versi alat, status pekerjaan, jadwal, penanggung jawab dan hasil uji."))
			return
		case "equipment_location":
			failure(w, conflict("Lokasi atau gudang sudah tidak aktif."))
			return
		case "purchase_budgets_center_id_year_key":
			failure(w, conflict("Anggaran untuk pusat biaya dan tahun tersebut sudah ada."))
			return
		case "purchase_requisitions_facility_id_request_number_key":
			failure(w, conflict("Nomor permintaan sudah dipakai di fasilitas ini."))
			return
		case "purchase_quotes_requisition_id_supplier_id_key":
			failure(w, conflict("Pemasok ini sudah memberikan penawaran untuk permintaan ini."))
			return
		case "purchase_return_reference":
			failure(w, conflict("Nomor retur sudah digunakan di fasilitas ini."))
			return
		case "purchase_return_invoice":
			failure(w, conflict("Pilih penerimaan stok dengan faktur yang sudah disetujui. Waktu retur harus setelah penerimaan dan tanggal faktur."))
			return
		case "purchase_return_quantity":
			failure(w, conflict("Periksa sisa jumlah yang dapat diretur, satuan serial dan ketepatan nilai retur."))
			return
		case "purchase_return_balance":
			failure(w, conflict("Nilai retur melebihi sisa utang yang tersedia untuk faktur ini."))
			return
		case "purchase_return_stock":
			failure(w, conflict("Stok bebas di lokasi penerimaan tidak mencukupi. Periksa reservasi dan usulan retur lain."))
			return
		case "purchase_return_cost":
			failure(w, conflict("Selesaikan valuasi terakhir dan pastikan nilai keluar pada batch ini sama dengan nilai retur sesuai PO."))
			return
		case "purchase_receipt_period":
			failure(w, conflict("Periode penerimaan sudah ditutup. Periksa tanggal dan periode bersama Akuntansi."))
			return
		case "purchase_orders_facility_id_po_number_key":
			failure(w, conflict("Nomor PO sudah digunakan di fasilitas ini."))
			return
		case "suppliers_facility_id_code_key":
			failure(w, conflict("Kode pemasok sudah digunakan di fasilitas ini."))
			return
		case "purchase_receipts_line_id_batch_id_receipt_number_key":
			failure(w, conflict("Nomor penerimaan sudah digunakan untuk baris dan batch ini."))
			return
		}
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
		if !p.HasPermission("supply.read") {
			failure(w, forbidden("Akses persediaan diperlukan."))
			return
		}
		obj := strings.ToLower(r.PathValue("id"))
		key := ""
		var input any
		var fn func(*gorm.DB) (any, error)
		ctx := r.Context()
		req := httpserver.RequestID(ctx)
		switch op {
		case "equipment/register", "equipment/reassign", "equipment/damage", "equipment/plan", "equipment/reschedule", "equipment/start", "equipment/complete", "equipment/review":
			var in equipmentCommand
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) {
				return s.applyEquipment(ctx, tx, p, strings.TrimPrefix(op, "equipment/"), obj, in, req)
			}
		case "budgets":
			var in budgetInput
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, in
			fn = func(tx *gorm.DB) (any, error) { return s.createBudget(ctx, tx, p, in, req) }
		case "reorder-rules":
			var in reorderInput
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, in
			fn = func(tx *gorm.DB) (any, error) { return s.saveReorder(ctx, tx, p, in, req) }
		case "requisitions":
			var in requisitionInput
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, in
			fn = func(tx *gorm.DB) (any, error) { return s.createRequisition(ctx, tx, p, in, req) }
		case "requisitions/quotes":
			var in quoteInput
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) { return s.quote(ctx, tx, p, obj, in, req) }
		case "requisitions/award":
			var in awardInput
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) { return s.decideRequisition(ctx, tx, p, obj, in, false, req) }
		case "requisitions/decline":
			var in purchaseDecision
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) {
				return s.decideRequisition(ctx, tx, p, obj, awardInput{purchaseDecision: in}, true, req)
			}
		case "requisitions/order":
			var in orderFromAward
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) { return s.orderRequisition(ctx, tx, p, obj, in, req) }
		case "suppliers":
			var in supplierInput
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, in
			fn = func(tx *gorm.DB) (any, error) { return s.createSupplier(ctx, tx, p, in, req) }
		case "purchase-returns":
			var in purchaseReturnInput
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, in
			fn = func(tx *gorm.DB) (any, error) { return s.submitPurchaseReturn(ctx, tx, p, in, req) }
		case "purchase-returns/approve", "purchase-returns/reject":
			var in purchaseDecision
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) {
				return s.decidePurchaseReturn(ctx, tx, p, obj, in, op == "purchase-returns/approve", req)
			}
		case "purchase-orders":
			var in purchaseInput
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, in
			fn = func(tx *gorm.DB) (any, error) { return s.createPurchase(ctx, tx, p, in, req) }
		case "purchase-orders/approve", "purchase-orders/cancel":
			var in purchaseDecision
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) {
				return s.decidePurchase(ctx, tx, p, obj, in, op == "purchase-orders/cancel", req)
			}
		case "purchase-orders/receive":
			var in purchaseDelivery
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) { return s.receivePurchase(ctx, tx, p, obj, in, req) }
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
			fn = func(tx *gorm.DB) (any, error) { return s.receive(ctx, tx, p, in, "supply.receipt", req) }
		case "transfers/dispatch", "transfers/reject", "transfers/receive", "transfers/return":
			var in transferAction
			if !decode(w, r, &in) {
				return
			}
			key, input = in.IdempotencyKey, map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) {
				return s.transferAction(ctx, tx, p, obj, strings.TrimPrefix(op, "transfers/"), in, req)
			}
		case "transfers/request":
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
		case "counts/submit":
			var in SubmitCountInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) { return s.submitCount(ctx, tx, p, obj, in, req) }
		case "disposals":
			var in DisposalInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = in
			fn = func(tx *gorm.DB) (any, error) { return s.createDisposal(ctx, tx, p, in, req) }
		case "counts/approve", "counts/cancel", "counts/reject", "disposals/approve", "disposals/cancel", "disposals/reject":
			var in ApproveInput
			if !decode(w, r, &in) {
				return
			}
			key = in.IdempotencyKey
			input = map[string]any{"id": obj, "input": in}
			fn = func(tx *gorm.DB) (any, error) {
				kind, action, _ := strings.Cut(op, "/")
				return s.decideStock(ctx, tx, p, strings.TrimSuffix(kind, "s"), action, obj, in, req)
			}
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
			case "transfers":
				rows, err := transferList(tx, p, r, limit, offset)
				if err != nil {
					return err
				}
				result = rows
				return s.audit(r.Context(), tx, p, "supply.transfers_read", "transfer", "", httpserver.RequestID(r.Context()))
			case "equipment", "equipment-assets", "equipment/history":
				query := r.URL.Query()
				obj := query.Get("id")
				if kind == "equipment/history" {
					obj = r.PathValue("id")
				}
				var err error
				result, err = equipmentList(tx, p, kind, strings.TrimSpace(query.Get("q")), obj, query.Get("asset_id"), query.Get("status"), limit, offset)
				if err != nil {
					return err
				}
				return s.audit(r.Context(), tx, p, "supply.equipment_read", "equipment", obj, httpserver.RequestID(r.Context()))
			case "reorder-rules":
				args := r.URL.Query()
				var err error
				result, err = reorderList(tx, p, strings.TrimSpace(args.Get("q")), args.Get("status"), args.Get("id"), limit, offset)
				if err != nil {
					return err
				}
				return s.audit(r.Context(), tx, p, "supply.reorder_read", "reorder_rule", args.Get("id"), httpserver.RequestID(r.Context()))
			case "budgets", "requisitions":
				var err error
				result, err = planningList(tx, p, kind, strings.TrimSpace(r.URL.Query().Get("q")), r.URL.Query().Get("id"), limit, offset)
				if err != nil {
					return err
				}
			case "purchase-prices", "purchase-prices/orders", "purchase-prices/suppliers":
				var err error
				result, err = priceList(tx, p.FacilityID, kind, r.PathValue("id"), strings.TrimSpace(r.URL.Query().Get("q")), limit, offset)
				if err != nil {
					return err
				}
				return s.audit(r.Context(), tx, p, "supply.purchase_prices_read", "item", r.PathValue("id"), httpserver.RequestID(r.Context()))
			case "purchase-returns":
				rows, err := purchaseReturnList(tx, p, r.URL.Query().Get("po_id"), limit, offset)
				if err != nil {
					return err
				}
				result = rows
			case "suppliers", "purchase-orders":
				search := strings.TrimSpace(r.URL.Query().Get("q"))
				if len(search) > 120 {
					return invalid("Pencarian terlalu panjang.")
				}
				if kind == "suppliers" {
					rows := []supplier{}
					if search != "" {
						term := "%" + search + "%"
						q = q.Where("(code ILIKE ? OR name ILIKE ?)", term, term)
					}
					if err := q.Find(&rows).Error; err != nil {
						return err
					}
					result = rows
				} else {
					rows, err := purchaseList(tx, p, search, r.URL.Query().Get("status"), r.URL.Query().Get("id"), limit, offset)
					if err != nil {
						return err
					}
					result = rows
				}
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
				if status := r.URL.Query().Get("status"); status != "" && status != "all" {
					if status != "released" && status != "recalled" && status != "quarantine" {
						return invalid("Filter status batch tidak valid.")
					}
					q = q.Where("status=?", status)
				}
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
			case "counts", "disposals", "counts/history", "disposals/history":
				rows, err := stockControlList(tx, r, p.FacilityID, kind, limit, offset)
				if err != nil {
					return err
				}
				result = rows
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
	impact, err := stockImpact(s.db.WithContext(r.Context()), b)
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": b, "history": history, "impact": impact})
}
func (s *Service) balanceViews(ctx context.Context, tx *gorm.DB, facility string, r *http.Request, limit, offset int) ([]BalanceView, error) {
	items := []BalanceView{}
	q := tx.Table("supply.balances AS bal").Select("bal.*,i.kind AS item_kind,b.version AS batch_version,b.serial_number,EXISTS(SELECT FROM supply.purchase_receipts pr WHERE pr.facility_id=bal.facility_id AND pr.batch_id=bal.batch_id AND pr.movement_id IS NULL) AS asset_purchase,b.code AS batch_code,b.status AS batch_status,b.expires_on,i.code AS item_code,i.name AS item_name,i.base_unit,l.code AS location_code").Joins("JOIN supply.batches b ON b.id=bal.batch_id AND b.facility_id=bal.facility_id").Joins("JOIN supply.items i ON i.id=bal.item_id AND i.facility_id=bal.facility_id").Joins("JOIN supply.locations l ON l.id=bal.location_id AND l.facility_id=bal.facility_id").Where("bal.facility_id=?", facility).Order("i.code,b.code,l.code,bal.id").Limit(limit).Offset(offset)
	var e error
	if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
		if len(search) > 100 {
			return items, invalid("Pencarian maksimal 100 karakter.")
		}
		q = q.Where("strpos(lower(concat_ws(' ',b.code,b.serial_number,l.code,i.code,i.name)),lower(?))>0", search)
	}
	switch r.URL.Query().Get("control") {
	case "", "all":
	case "recall":
		q = q.Where("bal.on_hand>0 AND b.status='recalled'")
	case "disposal":
		q = q.Where("bal.on_hand>0 AND (b.status IN ('recalled','quarantine') OR b.expires_on<?::date)", day(s.now()))
	default:
		return items, invalid("Filter penanganan stok tidak dikenal.")
	}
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
