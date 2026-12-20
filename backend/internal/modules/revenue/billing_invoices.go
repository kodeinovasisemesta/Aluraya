package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	amount "aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type BillingInvoiceInput struct {
	BillingAction
	EncounterID     string   `json:"encounter_id"`
	ChargeIDs       []string `json:"charge_ids"`
	PackageGroupIDs []string `json:"package_group_ids"`
	DueDate         string   `json:"due_date"`
}
type BillingPackageInput struct {
	BillingAction
	EncounterID    string    `json:"encounter_id"`
	PackageID      string    `json:"package_id"`
	Quantity       string    `json:"quantity"`
	ChargeIDs      []string  `json:"charge_ids"`
	OccurredAt     time.Time `json:"occurred_at"`
	ContractID     *string   `json:"contract_id"`
	GuarantorID    *string   `json:"guarantor_id"`
	ServiceClassID *string   `json:"service_class_id"`
}
type billingChargeSource struct {
	ChargeID          string    `json:"charge_id"`
	EncounterID       string    `json:"encounter_id"`
	OriginalPatientID string    `json:"original_patient_id"`
	Status            string    `json:"status"`
	Version           int64     `json:"version"`
	Code              string    `json:"code"`
	Quantity          string    `json:"quantity"`
	OccurredAt        time.Time `json:"occurred_at"`
}

func (s *BillingService) actualCharge(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, encounter, canonical string) (Charge, json.RawMessage, error) {
	var c Charge
	if !revUUID.MatchString(id) || s.ports.ResolveChargeSource == nil {
		return c, nil, bInvalid("Sumber charge aktual wajib tersedia.")
	}
	if e := tx.WithContext(ctx).Where("facility_id=? AND id=? AND kind='charge'", p.FacilityID, id).Take(&c).Error; e != nil {
		return c, nil, e
	}
	if c.Synthetic || c.SourceDomain == "development.manual" || c.Currency != "IDR" {
		return c, nil, bConflict("Invoice hanya dari charge layanan aktual; charge sintetis/manual tidak dapat dipakai.")
	}
	if e := s.samePatient(ctx, tx, p.FacilityID, c.OriginalPatientID, canonical); e != nil {
		return c, nil, e
	}
	var count int64
	if e := tx.Model(&chargeSlot{}).Where("facility_id=? AND active_charge_id=?", p.FacilityID, c.ID).Count(&count).Error; e != nil {
		return c, nil, e
	}
	if count != 1 {
		return c, nil, bConflict("Charge bukan sumber aktif atau telah direverse.")
	}
	raw, e := s.ports.ResolveChargeSource(ctx, tx, p.FacilityID, c.SourceDomain, c.SourceKey)
	if e != nil {
		return c, nil, e
	}
	var source billingChargeSource
	if json.Unmarshal(raw, &source) != nil || source.Version < 1 || source.ChargeID != c.ID || !revUUID.MatchString(source.EncounterID) || !revUUID.MatchString(source.OriginalPatientID) {
		return c, nil, bConflict("Bukti owner pelaksanaan charge tidak lengkap.")
	}
	sq, se := amount.Parse(source.Quantity)
	cq, ce := amount.Parse(c.Quantity)
	if se != nil || ce != nil || sq.Cmp(cq) != 0 || !strings.EqualFold(source.Code, c.PriceSnapshot.ServiceCode) || source.OccurredAt.IsZero() || !source.OccurredAt.Round(time.Microsecond).Equal(c.PriceSnapshot.EffectiveAt.Round(time.Microsecond)) {
		return c, nil, bConflict("Fakta layanan yang ditagih berbeda dari bukti owner.")
	}
	if source.Status != "committed" && source.Status != "released" && source.Status != "performed" && source.Status != "completed" {
		return c, nil, bConflict("Bukti pelaksanaan layanan belum dapat ditagihkan.")
	}
	if encounter != "" && source.EncounterID != encounter {
		return c, nil, bConflict("Charge berasal dari kunjungan berbeda.")
	}
	if e = s.samePatient(ctx, tx, p.FacilityID, source.OriginalPatientID, canonical); e != nil {
		return c, nil, e
	}
	for _, v := range []string{c.PatientAmount, c.PayerAmount, c.NetAmount} {
		if _, e = bMoney(v, true); e != nil {
			return c, nil, e
		}
	}
	return c, raw, nil
}
func (s *BillingService) bindCharge(ctx context.Context, tx *gorm.DB, fac, charge string, invoice, group *string) error {
	var old BillingBinding
	e := tx.WithContext(ctx).Where("facility_id=? AND charge_id=? AND active", fac, charge).Take(&old).Error
	if e == nil {
		if group != nil && old.PackageGroupID != nil && *old.PackageGroupID == *group && old.InvoiceID == nil && invoice != nil {
			old.InvoiceID = invoice
			old.Version++
			return tx.Save(&old).Error
		}
		return bConflict("Charge sudah terikat pada paket/invoice lain.")
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return e
	}
	return tx.Create(&BillingBinding{ID: bID(), FacilityID: fac, ChargeID: charge, InvoiceID: invoice, PackageGroupID: group, Active: true, Version: 1, CreatedAt: s.now()}).Error
}
func (s *BillingService) releaseBindings(ctx context.Context, tx *gorm.DB, fac string, invoice, group *string) error {
	q := tx.WithContext(ctx).Where("facility_id=? AND active", fac)
	if invoice != nil {
		q = q.Where("invoice_id=?", *invoice)
	} else if group != nil {
		q = q.Where("package_group_id=? AND invoice_id IS NULL", *group)
	} else {
		return bInvalid("Sumber pelepasan binding wajib diisi.")
	}
	var rows []BillingBinding
	if e := q.Find(&rows).Error; e != nil {
		return e
	}
	for i := range rows {
		rows[i].Active = false
		rows[i].ReleasedAt = ptrTime(s.now())
		rows[i].Version++
		if e := tx.Save(&rows[i]).Error; e != nil {
			return e
		}
	}
	return nil
}
func ptrTime(t time.Time) *time.Time { return &t }
func (s *BillingService) packageGroup(ctx context.Context, tx *gorm.DB, fac, id string) (BillingPackageGroup, error) {
	var v BillingPackageGroup
	if !revUUID.MatchString(id) {
		return v, bInvalid("ID grup paket wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *BillingService) createPackage(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingPackageInput, req string) (any, error) {
	snap, e := s.patient(ctx, tx, p, in.BillingContext, "")
	if e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !revUUID.MatchString(in.EncounterID) || !revUUID.MatchString(in.PackageID) || s.revenue == nil {
		return nil, bInvalid("Kunjungan/paket aktif wajib dipilih.")
	}
	ids, e := bIDList(in.ChargeIDs)
	if e != nil || len(ids) == 0 {
		return nil, bInvalid("Paket memerlukan sumber charge aktual unik.")
	}
	q, e := bMoney(in.Quantity, false)
	if e != nil {
		return nil, e
	}
	price, e := s.revenue.Price(ctx, tx, p.FacilityID, revenueapi.PriceInput{PackageID: &in.PackageID, Quantity: q.String(), OccurredAt: in.OccurredAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID})
	if e != nil {
		return nil, e
	}
	var pack Package
	if e = json.Unmarshal(price.PackageSnapshot, &pack); e != nil {
		return nil, e
	}
	if len(pack.Components) == 0 {
		return nil, bConflict("Komponen approved paket tidak tersedia.")
	}
	wanted := map[string]amount.Decimal{}
	for _, v := range pack.Components {
		if v.Included {
			n, e := v.Quantity.Mul(q)
			if e != nil {
				return nil, e
			}
			wanted[v.ServiceKind+":"+strings.ToUpper(v.ServiceCode)] = n
		}
	}
	got := map[string]amount.Decimal{}
	charges := []map[string]any{}
	var arMapping string
	var originalGuarantor *string
	var latestFulfilled time.Time
	var originalPatient, originalPayer amount.Decimal
	for _, id := range ids {
		c, origin, e := s.actualCharge(ctx, tx, p, id, in.EncounterID, snap.Canonical.ID)
		if e != nil {
			return nil, e
		}
		mapping, e := s.chargeFinance(ctx, tx, p.FacilityID, c)
		if e != nil {
			return nil, e
		}
		if arMapping != "" && arMapping != mapping {
			return nil, bConflict("Sumber paket memakai mapping AR berbeda; pisahkan dokumen untuk rekonsiliasi.")
		}
		arMapping = mapping
		if c.PriceSnapshot.EffectiveAt.After(latestFulfilled) {
			latestFulfilled = c.PriceSnapshot.EffectiveAt
		}
		if amount.MustParse(c.PayerAmount).Sign() > 0 {
			if c.PriceSnapshot.GuarantorID == nil {
				return nil, bConflict("Sumber alokasi penjamin tidak lengkap.")
			}
			if originalGuarantor != nil && *originalGuarantor != *c.PriceSnapshot.GuarantorID {
				return nil, bConflict("Paket tidak dapat menggabungkan piutang dari penjamin berbeda.")
			}
			copy := *c.PriceSnapshot.GuarantorID
			originalGuarantor = &copy
		}
		if bound, e := IsChargeBillingBound(ctx, tx, p.FacilityID, id); e != nil || bound {
			if e != nil {
				return nil, e
			}
			return nil, bConflict("Charge paket telah diikat dokumen lain.")
		}
		key := c.PriceSnapshot.ServiceKind + ":" + strings.ToUpper(c.PriceSnapshot.ServiceCode)
		if _, ok := wanted[key]; !ok {
			return nil, bConflict("Charge bukan komponen included paket; tagihkan komponen excluded secara terpisah.")
		}
		v, e := amount.Parse(c.Quantity)
		if e != nil {
			return nil, e
		}
		got[key], e = got[key].Add(v)
		if e != nil {
			return nil, e
		}
		originalPatient, e = originalPatient.Add(amount.MustParse(c.PatientAmount))
		if e != nil {
			return nil, e
		}
		originalPayer, e = originalPayer.Add(amount.MustParse(c.PayerAmount))
		if e != nil {
			return nil, e
		}
		charges = append(charges, map[string]any{"charge": c, "source": origin})
	}
	if latestFulfilled.IsZero() || today(in.OccurredAt) != today(latestFulfilled) {
		return nil, bConflict("Tanggal harga paket harus mengikuti tanggal WIB pelaksanaan terakhir dari komponen aktual.")
	}
	for key, expected := range wanted {
		if got[key].Cmp(expected) != 0 {
			return nil, bConflict("Charge actual harus memenuhi setiap komponen dan jumlah included paket secara tepat.")
		}
	}
	patient, e := bMoney(price.PatientAmount, true)
	if e != nil {
		return nil, e
	}
	payer, e := bMoney(price.PayerAmount, true)
	if e != nil {
		return nil, e
	}
	if payer.Sign() > 0 && originalGuarantor != nil && (price.GuarantorID == nil || *price.GuarantorID != *originalGuarantor) {
		return nil, bConflict("Paket tidak memindahkan piutang yang sudah dialokasikan ke penjamin berbeda; pisahkan koreksi penjamin.")
	}
	net, e := bMoney(price.NetAmount, true)
	if e != nil {
		return nil, e
	}
	pd, e := bSub(patient, originalPatient)
	if e != nil {
		return nil, e
	}
	yd, e := bSub(payer, originalPayer)
	if e != nil {
		return nil, e
	}
	v := BillingPackageGroup{ID: bID(), FacilityID: p.FacilityID, EncounterID: in.EncounterID, OriginalPatientID: in.PatientID, CanonicalPatientID: snap.Canonical.ID, PatientSnapshot: bRaw(snap), PackageID: in.PackageID, PackageSnapshot: bRaw(price), ChargeIDs: bRaw(ids), ChargeSnapshots: bRaw(charges), Quantity: q, GuarantorID: price.GuarantorID, ARMappingID: arMapping, PatientAmount: patient, PayerAmount: payer, NetAmount: net, PatientDelta: pd, PayerDelta: yd, Status: "pending", Version: 1, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now(), OccurredAt: in.OccurredAt}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	for _, id := range ids {
		if e = s.bindCharge(ctx, tx, p.FacilityID, id, nil, &v.ID); e != nil {
			return nil, e
		}
	}
	if _, e = s.patient(ctx, tx, p, in.BillingContext, "package:"+v.ID); e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "package_requested", "package_group", v.ID, v.Version, v, req)
	return map[string]any{"item": v}, e
}
func (s *BillingService) decidePackage(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in BillingAction, req string) (any, error) {
	v, e := s.packageGroup(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	snap, e := s.patient(ctx, tx, p, in.BillingContext, "")
	if e != nil {
		return nil, e
	}
	if e = s.samePatient(ctx, tx, p.FacilityID, v.OriginalPatientID, snap.Canonical.ID); e != nil {
		return nil, e
	}
	if e = bVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if v.Status != "pending" {
		return nil, bConflict("Grup paket sudah diputuskan.")
	}
	if v.CreatedBy == p.ID {
		return nil, bForbidden("Reviewer paket harus berbeda dari pembuat.")
	}
	var ids []string
	_ = json.Unmarshal(v.ChargeIDs, &ids)
	if action == "approve" {
		for _, id := range ids {
			if _, _, e = s.actualCharge(ctx, tx, p, id, v.EncounterID, snap.Canonical.ID); e != nil {
				return nil, e
			}
			var n int64
			if e = tx.Model(&BillingBinding{}).Where("facility_id=? AND charge_id=? AND package_group_id=? AND invoice_id IS NULL AND active", p.FacilityID, id, v.ID).Count(&n).Error; e != nil {
				return nil, e
			}
			if n != 1 {
				return nil, bConflict("Sumber paket tidak lagi terikat pada proposal ini.")
			}
		}
		v.Status = "approved"
	} else {
		v.Status = "rejected"
		if e = s.releaseBindings(ctx, tx, p.FacilityID, nil, &v.ID); e != nil {
			return nil, e
		}
	}
	v.Version++
	v.ReviewedBy = &p.ID
	v.ReviewedAt = ptrTime(s.now())
	v.DecisionReason = in.Reason
	v.DecisionEvidence = in.EvidenceRef
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "package_"+action, "package_group", v.ID, v.Version, v, req)
	return map[string]any{"item": v}, e
}
func (s *BillingService) createInvoice(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingInvoiceInput, req string) (any, error) {
	snap, e := s.patient(ctx, tx, p, in.BillingContext, "")
	if e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !revUUID.MatchString(in.EncounterID) || !dateOK(in.DueDate) {
		return nil, bInvalid("Kunjungan dan tanggal jatuh tempo wajib sah.")
	}
	charges, e := bIDList(in.ChargeIDs)
	if e != nil {
		return nil, e
	}
	groups, e := bIDList(in.PackageGroupIDs)
	if e != nil || len(charges)+len(groups) < 1 || len(charges)+len(groups) > 200 {
		return nil, bInvalid("Invoice memerlukan1–200 charge/grup paket unik.")
	}
	service, e := s.serviceKind(ctx, tx, p.FacilityID, in.EncounterID)
	if e != nil {
		return nil, e
	}
	v := BillingInvoice{ID: bID(), FacilityID: p.FacilityID, EncounterID: in.EncounterID, ServiceKind: service, OriginalPatientID: in.PatientID, CanonicalPatientID: snap.Canonical.ID, PatientSnapshot: bRaw(snap), Currency: "IDR", DueDate: in.DueDate, Status: "draft", Version: 1, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	v.Number, e = s.number(ctx, tx, p.FacilityID, "inv")
	if e != nil {
		return nil, e
	}
	lines := []BillingInvoiceLine{}
	type binding struct {
		charge string
		group  *string
	}
	bindings := []binding{}
	seen := map[string]bool{}
	add := func(line BillingInvoiceLine, guarantor *string, mapping string) error {
		var e error
		if v.ARMappingID != "" && v.ARMappingID != mapping {
			return bConflict("Sumber invoice memakai mapping AR berbeda; pisahkan invoice untuk menjaga akun historis.")
		}
		v.ARMappingID = mapping
		if line.PayerAmount.Sign() > 0 {
			if guarantor == nil || v.GuarantorID != nil && *v.GuarantorID != *guarantor {
				return bConflict("Semua alokasi penjamin pada satu invoice harus mengacu penjamin yang sama.")
			}
			copy := *guarantor
			v.GuarantorID = &copy
		}
		v.PatientAmount, e = v.PatientAmount.Add(line.PatientAmount)
		if e != nil {
			return e
		}
		v.PayerAmount, e = v.PayerAmount.Add(line.PayerAmount)
		if e != nil {
			return e
		}
		v.NetAmount, e = v.NetAmount.Add(line.NetAmount)
		if e != nil {
			return e
		}
		lines = append(lines, line)
		return nil
	}
	for _, id := range charges {
		c, origin, e := s.actualCharge(ctx, tx, p, id, in.EncounterID, snap.Canonical.ID)
		if e != nil {
			return nil, e
		}
		seen[id] = true
		line := BillingInvoiceLine{ID: bID(), FacilityID: p.FacilityID, InvoiceID: v.ID, ChargeID: &c.ID, Kind: "charge", Description: c.PriceSnapshot.ServiceKind + " · " + c.PriceSnapshot.ServiceCode, PatientAmount: amount.MustParse(c.PatientAmount), PayerAmount: amount.MustParse(c.PayerAmount), NetAmount: amount.MustParse(c.NetAmount), SourceSnapshot: bRaw(map[string]any{"charge": c, "source": origin}), CreatedAt: s.now()}
		mapping, e := s.chargeFinance(ctx, tx, p.FacilityID, c)
		if e != nil {
			return nil, e
		}
		if e = add(line, c.PriceSnapshot.GuarantorID, mapping); e != nil {
			return nil, e
		}
		bindings = append(bindings, binding{c.ID, nil})
	}
	for _, id := range groups {
		g, e := s.packageGroup(ctx, tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if g.Status != "approved" || g.EncounterID != in.EncounterID {
			return nil, bConflict("Grup paket belum approved atau berbeda kunjungan.")
		}
		if e = s.samePatient(ctx, tx, p.FacilityID, g.OriginalPatientID, snap.Canonical.ID); e != nil {
			return nil, e
		}
		var ids []string
		_ = json.Unmarshal(g.ChargeIDs, &ids)
		for _, cid := range ids {
			if seen[cid] {
				return nil, bConflict("Komponen included paket tidak boleh ditagihkan lagi sebagai charge terpisah.")
			}
			seen[cid] = true
			if _, _, e = s.actualCharge(ctx, tx, p, cid, in.EncounterID, snap.Canonical.ID); e != nil {
				return nil, e
			}
			bindings = append(bindings, binding{cid, &g.ID})
		}
		line := BillingInvoiceLine{ID: bID(), FacilityID: p.FacilityID, InvoiceID: v.ID, PackageGroupID: &g.ID, Kind: "package", Description: "Paket layanan · " + g.PackageID, PatientAmount: g.PatientAmount, PayerAmount: g.PayerAmount, NetAmount: g.NetAmount, SourceSnapshot: bRaw(g), CreatedAt: s.now()}
		if e = add(line, g.GuarantorID, g.ARMappingID); e != nil {
			return nil, e
		}
	}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	for _, line := range lines {
		if e = tx.Create(&line).Error; e != nil {
			return nil, e
		}
	}
	for _, binding := range bindings {
		if e = s.bindCharge(ctx, tx, p.FacilityID, binding.charge, &v.ID, binding.group); e != nil {
			return nil, e
		}
	}
	if _, e = s.patient(ctx, tx, p, in.BillingContext, "invoice:"+v.ID); e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "invoice_created", "invoice", v.ID, v.Version, map[string]any{"invoice": v, "lines": lines}, req)
	bal, be := s.balance(ctx, tx, v)
	if e == nil {
		e = be
	}
	return map[string]any{"item": v, "lines": lines, "balance": bal}, e
}
func (s *BillingService) issueInvoice(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in BillingAction, req string) (any, error) {
	v, snap, e := s.invoicePatient(ctx, tx, p, id, in.BillingContext)
	if e != nil {
		return nil, e
	}
	if e = bVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if v.Status != "draft" {
		return nil, bConflict("Invoice bukan draft.")
	}
	var pendingVoid int64
	if e = tx.Model(&BillingAdjustment{}).Where("facility_id=? AND invoice_id=? AND kind='void' AND status='pending'", p.FacilityID, v.ID).Count(&pendingVoid).Error; e != nil {
		return nil, e
	}
	if pendingVoid > 0 {
		return nil, bConflict("Invoice memiliki pengajuan pembatalan yang menunggu review.")
	}
	var bindings []BillingBinding
	if e = tx.Where("facility_id=? AND invoice_id=? AND active", p.FacilityID, v.ID).Find(&bindings).Error; e != nil {
		return nil, e
	}
	if len(bindings) == 0 {
		return nil, bConflict("Binding sumber invoice tidak tersedia.")
	}
	for _, b := range bindings {
		if _, _, e = s.actualCharge(ctx, tx, p, b.ChargeID, v.EncounterID, snap.Canonical.ID); e != nil {
			return nil, e
		}
	}
	var lines []BillingInvoiceLine
	if e = tx.Where("facility_id=? AND invoice_id=? AND kind='package'", p.FacilityID, v.ID).Find(&lines).Error; e != nil {
		return nil, e
	}
	for _, line := range lines {
		var group BillingPackageGroup
		if e = json.Unmarshal(line.SourceSnapshot, &group); e != nil {
			return nil, e
		}
		if group.PatientDelta.Sign() != 0 || group.PayerDelta.Sign() != 0 {
			if _, e = s.finance(ctx, tx, p, "package_adjustment", "internal", "split", v.OriginalPatientID, v.ID, "", line.ID, group.PatientDelta, group.PayerDelta, in.Reason, in.EvidenceRef, req, s.now()); e != nil {
				return nil, e
			}
		}
	}
	v.Status = "issued"
	v.IssuedBy = &p.ID
	v.IssuedAt = ptrTime(s.now())
	if e = s.touchInvoice(ctx, tx, &v); e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "invoice_issued", "invoice", v.ID, v.Version, v, req)
	bal, be := s.balance(ctx, tx, v)
	if e == nil {
		e = be
	}
	return map[string]any{"item": v, "balance": bal}, e
}
func billingContentSnapshot(v BillingInvoice, lines []BillingInvoiceLine, adjustments []BillingAdjustment) map[string]any {
	effectiveCredits := []BillingAdjustment{}
	for _, a := range adjustments {
		if a.Status == "approved" {
			effectiveCredits = append(effectiveCredits, a)
		}
	}
	return map[string]any{"invoice_id": v.ID, "number": v.Number, "encounter_id": v.EncounterID, "original_patient_id": v.OriginalPatientID, "currency": v.Currency, "guarantor_id": v.GuarantorID, "status": v.Status, "patient_amount": v.PatientAmount, "payer_amount": v.PayerAmount, "net_amount": v.NetAmount, "lines": lines, "credits": effectiveCredits}
}

func (s *BillingService) invoiceRead(ctx context.Context, tx *gorm.DB, facility, id string) (map[string]any, error) {
	v, e := s.invoice(ctx, tx, facility, id)
	if e != nil {
		return nil, e
	}
	lines := []BillingInvoiceLine{}
	adjustments := []BillingAdjustment{}
	allocations := []BillingAllocation{}
	payments := []BillingPayment{}
	refunds := []BillingRefund{}
	history := []BillingHistory{}
	for _, q := range []struct {
		target any
		order  string
	}{{&lines, "created_at,id"}, {&adjustments, "created_at,id"}, {&allocations, "created_at,id"}, {&payments, "created_at,id"}, {&refunds, "created_at,id"}} {
		if e = tx.Where("facility_id=? AND invoice_id=?", facility, id).Order(q.order).Find(q.target).Error; e != nil {
			return nil, e
		}
	}
	if e = tx.Where("facility_id=? AND object_type='invoice' AND object_id=?", facility, id).Order("occurred_at,id").Limit(200).Find(&history).Error; e != nil {
		return nil, e
	}
	balance, e := s.balance(ctx, tx, v)
	if e != nil {
		return nil, e
	}
	var patient mpiapi.IdentitySnapshot
	if s.ports.MPIIdentitySnapshots == nil {
		return nil, bUnavailable("Snapshot identitas belum tersedia.")
	}
	patient, e = s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, facility, v.OriginalPatientID)
	if e != nil {
		return nil, e
	}
	var encounter json.RawMessage
	if s.ports.ResolveEncounter != nil {
		encounter, e = s.ports.ResolveEncounter(ctx, tx, facility, v.EncounterID)
		if e != nil {
			return nil, e
		}
	}
	content := billingContentSnapshot(v, lines, adjustments)
	payerReceipts := []map[string]any{}
	for _, a := range allocations {
		if a.Party != "payer" {
			continue
		}
		var refunded amount.Decimal
		if e = tx.Model(&BillingRefund{}).Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND invoice_id=? AND payment_id=? AND party='payer' AND status='confirmed'", facility, id, a.PaymentID).Scan(&refunded).Error; e != nil {
			return nil, e
		}
		net, e := a.Amount.Sub(refunded)
		if e != nil {
			return nil, e
		}
		var receipt BillingReceipt
		if e = tx.Where("facility_id=? AND payment_id=?", facility, a.PaymentID).Take(&receipt).Error; e != nil {
			return nil, e
		}
		payerReceipts = append(payerReceipts, map[string]any{"receipt_id": receipt.ID, "payment_id": a.PaymentID, "amount": a.Amount, "refunded_amount": refunded, "net_amount": net, "confirmed": true})
	}
	return map[string]any{"item": v, "lines": lines, "credits": adjustments, "payments": payments, "allocations": allocations, "refunds": refunds, "balance": balance, "history": history, "patient": patient, "encounter": encounter, "content_hash": bHash(content), "content_snapshot": content, "payer_receipts": payerReceipts}, nil
}
func (s *BillingService) LookupBillingInvoice(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if requireChargeTx(tx) != nil {
		return nil, bInvalid("Referensi invoice memerlukan transaksi owner aktif.")
	}
	v, e := s.invoiceRead(ctx, tx, facility, id)
	return bRaw(v), e
}

// serviceKind is the service an invoice belongs to (C5), taken from the
// encounter kind when the invoice is created.
func (s *BillingService) serviceKind(ctx context.Context, tx *gorm.DB, facility, encounter string) (string, error) {
	if s.ports.ResolveEncounter == nil {
		return "unknown", nil
	}
	raw, e := s.ports.ResolveEncounter(ctx, tx, facility, encounter)
	if e != nil {
		return "", e
	}
	var ref struct {
		Kind string `json:"encounter_kind"`
	}
	_ = json.Unmarshal(raw, &ref)
	switch ref.Kind {
	case "outpatient", "emergency", "inpatient":
		return ref.Kind, nil
	}
	return "unknown", nil
}
