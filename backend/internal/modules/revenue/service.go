package revenue

import (
	financeapi "aluraya/backend/internal/modules/finance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
	"strings"
	"time"
)

type Ports struct {
	ResolveService       func(context.Context, *gorm.DB, string, string, string, string) (revenueapi.ResourceRef, error)
	ResolveClass         func(context.Context, *gorm.DB, string, string) (revenueapi.ResourceRef, error)
	Finance              financeapi.Recorder
	MPIResolver          mpiapi.Resolver
	MPIReferences        mpiapi.ReferenceRecorder
	MPIIdentitySnapshots mpiapi.Snapshotter
	Environment          string
}
type Service struct {
	db    *gorm.DB
	ports Ports
	now   func() time.Time
}

func New(db *gorm.DB, ports Ports) *Service {
	return &Service{db: db, ports: ports, now: func() time.Time { return time.Now().UTC() }}
}

type revenueProblem struct {
	Status        int
	Code, Message string
}

func (e *revenueProblem) Error() string   { return e.Code }
func (e *revenueProblem) HTTPStatus() int { return e.Status }
func revInvalid(message string) error     { return &revenueProblem{422, "INVALID_REVENUE_DATA", message} }
func revConflict(message string) error    { return &revenueProblem{409, "REVENUE_CONFLICT", message} }
func revForbidden(message string) error {
	return &revenueProblem{403, "SEPARATE_REVIEWER_REQUIRED", message}
}

var revUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var revCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)

func textOK(v string, min, max int) bool { return len(strings.TrimSpace(v)) >= min && len(v) <= max }
func kindValid(v string) bool {
	return v == "procedure" || v == "examination" || v == "drug" || v == "room" || v == "support" || v == "consumable"
}
func today(now time.Time) string {
	return now.In(time.FixedZone("Asia/Jakarta", 7*60*60)).Format("2006-01-02")
}
func dateOK(v string) bool { _, e := time.Parse("2006-01-02", v); return e == nil && len(v) == 10 }
func datesOK(from string, until *string) bool {
	return dateOK(from) && (until == nil || (dateOK(*until) && *until >= from))
}
func nonnegative(v string) (decimal.Decimal, error) {
	d, e := decimal.Parse(v)
	if e != nil || d.Sign() < 0 {
		return d, revInvalid("Nominal harus string desimal tidak negatif, maksimum empat pecahan dan numeric(20,4).")
	}
	return d, nil
}
func optionalAmount(v *string) (*decimal.Decimal, error) {
	if v == nil {
		return nil, nil
	}
	d, e := nonnegative(*v)
	if e != nil {
		return nil, e
	}
	if !d.IsInteger() {
		return nil, revInvalid("Cap kebijakan T05 harus nominal IDR bulat.")
	}
	return &d, nil
}
func optionalUUID(v *string) bool { return v == nil || revUUID.MatchString(*v) }
func sameID(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
func table(kind string) string {
	switch kind {
	case "contracts":
		return "revenue.contracts"
	case "tariffs":
		return "revenue.tariffs"
	case "packages":
		return "revenue.packages"
	}
	panic("unsupported revenue master")
}
func (s *Service) event(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, id, requestID string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, RequestID: requestID, Outcome: "success"})
}
func (s *Service) guarantor(ctx context.Context, tx *gorm.DB, facility, id string) (Guarantor, error) {
	var g Guarantor
	if !revUUID.MatchString(id) {
		return g, revInvalid("ID penjamin harus UUID.")
	}
	e := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, id).Take(&g).Error
	if e != nil {
		return g, e
	}
	if !g.Active {
		return g, revConflict("Penjamin tidak aktif.")
	}
	return g, nil
}
func (s *Service) serviceRef(ctx context.Context, tx *gorm.DB, facility, kind, code, date string) (revenueapi.ResourceRef, error) {
	if !kindValid(kind) || !revCode.MatchString(code) || s.ports.ResolveService == nil {
		return revenueapi.ResourceRef{}, revInvalid("Jenis/kode layanan terverifikasi wajib dipilih.")
	}
	ref, e := s.ports.ResolveService(ctx, tx, facility, kind, code, date)
	if e != nil {
		return ref, revInvalid("Referensi layanan tidak sesuai fasilitas atau tanggal efektif.")
	}
	if ref.ID == "" || ref.Version < 1 {
		return ref, revInvalid("Versi referensi layanan tidak tersedia.")
	}
	return ref, nil
}
func (s *Service) classRef(ctx context.Context, tx *gorm.DB, facility string, id *string) (*revenueapi.ResourceRef, error) {
	if id == nil {
		return nil, nil
	}
	if !revUUID.MatchString(*id) || s.ports.ResolveClass == nil {
		return nil, revInvalid("Kelas layanan tidak valid.")
	}
	ref, e := s.ports.ResolveClass(ctx, tx, facility, *id)
	if e != nil || ref.ID == "" {
		return nil, revInvalid("Kelas layanan tidak aktif atau di luar fasilitas.")
	}
	return &ref, nil
}
func (s *Service) validateInput(ctx context.Context, tx *gorm.DB, facility, kind string, in *MasterInput) (any, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	if !revCode.MatchString(in.Code) || !textOK(in.Name, 2, 200) || in.Currency != "IDR" || !datesOK(in.EffectiveFrom, in.EffectiveUntil) {
		return nil, revInvalid("Kode, nama, IDR dan tanggal efektif wajib valid.")
	}
	base := MasterVersion{Code: in.Code, Name: in.Name, Currency: in.Currency, EffectiveFrom: in.EffectiveFrom, EffectiveUntil: in.EffectiveUntil}
	switch kind {
	case "contracts":
		if in.ServiceKind != "" || in.ServiceCode != "" || in.ServiceClassID != nil || in.ContractID != nil || in.Price != "" || in.Components != nil {
			return nil, revInvalid("Field tarif/paket tidak berlaku pada kontrak.")
		}
		if _, e := s.guarantor(ctx, tx, facility, in.GuarantorID); e != nil {
			return nil, e
		}
		coverage, e := nonnegative(in.CoveragePercent)
		if e != nil {
			return nil, e
		}
		discount, e := nonnegative(in.DiscountPercent)
		if e != nil {
			return nil, e
		}
		hundred := decimal.MustParse("100")
		if coverage.Cmp(hundred) > 0 || discount.Cmp(hundred) > 0 {
			return nil, revInvalid("Persentase harus antara 0 dan 100.")
		}
		coverageCap, e := optionalAmount(in.CoverageCap)
		if e != nil {
			return nil, e
		}
		discountCap, e := optionalAmount(in.DiscountCap)
		if e != nil {
			return nil, e
		}
		return &Contract{MasterVersion: base, GuarantorID: in.GuarantorID, CoveragePercent: coverage, CoverageCap: coverageCap, DiscountPercent: discount, DiscountCap: discountCap}, nil
	case "tariffs":
		if in.GuarantorID != "" || in.CoveragePercent != "" || in.DiscountPercent != "" || in.CoverageCap != nil || in.DiscountCap != nil || in.Components != nil {
			return nil, revInvalid("Field kontrak/paket tidak berlaku pada tarif.")
		}
		if !optionalUUID(in.ContractID) {
			return nil, revInvalid("Referensi kontrak tidak valid.")
		}
		in.ServiceCode = strings.ToUpper(strings.TrimSpace(in.ServiceCode))
		ref, e := s.serviceRef(ctx, tx, facility, in.ServiceKind, in.ServiceCode, in.EffectiveFrom)
		if e != nil {
			return nil, e
		}
		class, e := s.classRef(ctx, tx, facility, in.ServiceClassID)
		if e != nil {
			return nil, e
		}
		if in.ContractID != nil {
			var c Contract
			if e = tx.Where("id=? AND facility_id=?", *in.ContractID, facility).Take(&c).Error; e != nil {
				return nil, revInvalid("Kontrak tarif di luar fasilitas atau tidak tersedia.")
			}
		}
		price, e := nonnegative(in.Price)
		if e != nil {
			return nil, e
		}
		raw, _ := json.Marshal(ref)
		var classRaw json.RawMessage
		if class != nil {
			classRaw, _ = json.Marshal(class)
		}
		return &Tariff{MasterVersion: base, ServiceKind: in.ServiceKind, ServiceCode: in.ServiceCode, ServiceClassID: in.ServiceClassID, ContractID: in.ContractID, Price: price, ServiceSnapshot: raw, ClassSnapshot: classRaw}, nil
	case "packages":
		if in.GuarantorID != "" || in.ServiceKind != "" || in.ServiceCode != "" || in.ServiceClassID != nil || in.ContractID != nil || in.CoveragePercent != "" || in.DiscountPercent != "" || in.CoverageCap != nil || in.DiscountCap != nil {
			return nil, revInvalid("Field kontrak/tarif tidak berlaku pada paket.")
		}
		price, e := nonnegative(in.Price)
		if e != nil {
			return nil, e
		}
		if len(in.Components) < 1 || len(in.Components) > 100 {
			return nil, revInvalid("Paket memerlukan 1–100 komponen dengan status termasuk/di luar yang eksplisit.")
		}
		components := []Component{}
		seen := map[string]bool{}
		included := false
		for _, v := range in.Components {
			v.ServiceCode = strings.ToUpper(strings.TrimSpace(v.ServiceCode))
			key := v.ServiceKind + ":" + v.ServiceCode
			if v.Included == nil || seen[key] {
				return nil, revInvalid("Komponen paket duplikat atau status termasuk belum dipilih.")
			}
			seen[key] = true
			quantity, e := decimal.Parse(v.Quantity)
			if e != nil || quantity.Sign() <= 0 {
				return nil, revInvalid("Kuantitas komponen harus positif dengan maksimum empat pecahan.")
			}
			ref, e := s.serviceRef(ctx, tx, facility, v.ServiceKind, v.ServiceCode, in.EffectiveFrom)
			if e != nil {
				return nil, e
			}
			included = included || *v.Included
			components = append(components, Component{ServiceKind: v.ServiceKind, ServiceCode: v.ServiceCode, Quantity: quantity, Included: *v.Included, SourceRef: &ref})
		}
		if !included {
			return nil, revInvalid("Paket harga tetap memerlukan minimal satu komponen termasuk.")
		}
		return &Package{MasterVersion: base, Price: price, Components: components}, nil
	}
	return nil, revInvalid("Jenis master tidak valid.")
}
func masterBase(item any) *MasterVersion {
	switch v := item.(type) {
	case *Contract:
		return &v.MasterVersion
	case *Tariff:
		return &v.MasterVersion
	case *Package:
		return &v.MasterVersion
	}
	panic("unsupported master value")
}
func newMaster(kind string) any {
	switch kind {
	case "contracts":
		return &Contract{}
	case "tariffs":
		return &Tariff{}
	case "packages":
		return &Package{}
	}
	panic("unsupported master kind")
}
func (s *Service) loadMaster(ctx context.Context, tx *gorm.DB, facility, kind, id string, lock bool) (any, error) {
	v := newMaster(kind)
	if !revUUID.MatchString(id) {
		return v, revInvalid("ID master harus UUID.")
	}
	q := tx.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if e := q.Where("facility_id=? AND id=?", facility, id).Take(v).Error; e != nil {
		return v, e
	}
	masterBase(v).dates()
	return v, nil
}
func immutableKey(a, b any) bool {
	if masterBase(a).Code != masterBase(b).Code {
		return false
	}
	switch x := a.(type) {
	case *Contract:
		y := b.(*Contract)
		return x.GuarantorID == y.GuarantorID
	case *Tariff:
		y := b.(*Tariff)
		return x.ServiceKind == y.ServiceKind && strings.EqualFold(x.ServiceCode, y.ServiceCode) && sameID(x.ServiceClassID, y.ServiceClassID) && sameID(x.ContractID, y.ContractID)
	}
	return true
}
func (s *Service) approveMaster(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind string, item any, requestID string) error {
	row := masterBase(item)
	if row.Status != "submitted" {
		return revConflict("Master harus diajukan sebelum persetujuan.")
	}
	if row.CreatedBy == p.ID || row.UpdatedBy == p.ID || (row.SubmittedBy != nil && *row.SubmittedBy == p.ID) {
		return revForbidden("Persetujuan memerlukan petugas berbeda dari pembuat, pengubah dan pengaju.")
	}
	// Serialize decisions across the facility so a concurrent new pricing key
	// cannot pass the date-overlap check before either approval commits.
	if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-master:"+p.FacilityID).Error; e != nil {
		return e
	}
	var previous []MasterVersion
	if e := tx.Table(table(kind)).Where("facility_id=? AND lineage_id=? AND status='active' AND id<>?", p.FacilityID, row.LineageID, row.ID).Find(&previous).Error; e != nil {
		return e
	}
	for i := range previous {
		previous[i].dates()
		if row.EffectiveFrom <= previous[i].EffectiveFrom || row.EffectiveFrom < today(s.now()) {
			return revConflict("Versi pengganti harus mulai setelah versi lama dan tidak berlaku surut.")
		}
	}
	// Competing lineages may not cover the same pricing key/date. Superseded
	// rows remain eligible only before their exclusive lifecycle cutover.
	q := tx.Table(table(kind)).Where("facility_id=? AND lineage_id<>? AND status IN ('active','retired') AND effective_from<=COALESCE(?::date,'infinity'::date) AND (effective_until IS NULL OR effective_until>=?::date) AND (superseded_from IS NULL OR superseded_from>?::date)", p.FacilityID, row.LineageID, row.EffectiveUntil, row.EffectiveFrom, row.EffectiveFrom)
	switch v := item.(type) {
	case *Contract:
		q = q.Where("guarantor_id=? AND lower(code)=lower(?)", v.GuarantorID, v.Code)
		if _, e := s.guarantor(ctx, tx, p.FacilityID, v.GuarantorID); e != nil {
			return e
		}
	case *Tariff:
		q = q.Where("service_kind=? AND lower(service_code)=lower(?) AND service_class_id IS NOT DISTINCT FROM ?::uuid AND contract_id IS NOT DISTINCT FROM ?::uuid", v.ServiceKind, v.ServiceCode, v.ServiceClassID, v.ContractID)
		ref, e := s.serviceRef(ctx, tx, p.FacilityID, v.ServiceKind, v.ServiceCode, v.EffectiveFrom)
		if e != nil {
			return e
		}
		v.ServiceSnapshot, _ = json.Marshal(ref)
		class, e := s.classRef(ctx, tx, p.FacilityID, v.ServiceClassID)
		if e != nil {
			return e
		}
		v.ClassSnapshot = nil
		if class != nil {
			v.ClassSnapshot, _ = json.Marshal(class)
		}
	case *Package:
		q = q.Where("lower(code)=lower(?)", v.Code)
		for i := range v.Components {
			ref, e := s.serviceRef(ctx, tx, p.FacilityID, v.Components[i].ServiceKind, v.Components[i].ServiceCode, v.EffectiveFrom)
			if e != nil {
				return e
			}
			v.Components[i].SourceRef = &ref
		}
	}
	var overlap int64
	if e := q.Count(&overlap).Error; e != nil {
		return e
	}
	if overlap > 0 {
		return revConflict("Tanggal efektif bertumpang tindih dengan versi harga/kontrak lain pada kunci yang sama.")
	}
	now := s.now()
	for _, old := range previous {
		if e := tx.Table(table(kind)).Where("id=? AND facility_id=?", old.ID, p.FacilityID).Updates(map[string]any{"status": "retired", "superseded_from": row.EffectiveFrom, "version": gorm.Expr("version+1"), "updated_at": now}).Error; e != nil {
			return e
		}
		if e := s.event(ctx, tx, p, "revenue."+kind+".superseded", kind, old.ID, requestID); e != nil {
			return e
		}
	}
	row.Status = "active"
	row.ReviewedBy = &p.ID
	row.ReviewedAt = &now
	row.Version++
	row.UpdatedAt = now
	return tx.Save(item).Error
}
