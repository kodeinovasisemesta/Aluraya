package revenue

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Filtering by an owner encounter must happen before public pagination. Charges
// deliberately do not copy foreign clinical ownership fields into Revenue.
// A bounded owner scan preserves that boundary without hiding valid tail rows.
func (s *BillingService) filteredWorklist(ctx context.Context, tx *gorm.DB, p identityapi.Principal, q *gorm.DB, r *http.Request, limit, offset int) (any, error) {
	encounter := strings.ToLower(r.URL.Query().Get("encounter_id"))
	if encounter != "" && !revUUID.MatchString(encounter) {
		return nil, bInvalid("Filter kunjungan tidak sah.")
	}
	if s.ports.MPIResolver == nil {
		return nil, bUnavailable("Resolver identitas sumber charge belum tersedia.")
	}
	base := q.Where("kind='charge' AND id IN(SELECT active_charge_id FROM revenue.source_claims WHERE facility_id=?) AND id NOT IN(SELECT charge_id FROM revenue.billing_charge_bindings WHERE facility_id=? AND active)", p.FacilityID, p.FacilityID)
	row := func(c Charge) (map[string]any, string, error) {
		if encounter != "" && (c.Synthetic || c.SourceDomain == "development.manual") {
			return nil, "", nil
		}
		resolved, e := s.ports.MPIResolver.ResolveReference(ctx, tx, p.FacilityID, c.OriginalPatientID)
		if e != nil {
			return nil, "", e
		}
		_, source, eligibility := s.actualCharge(ctx, tx, p, c.ID, "", resolved.CanonicalPatientID)
		// Invalid pricing/source facts still belong on the problem worklist. A
		// minimum owner read can identify their encounter without approving them.
		if encounter != "" && len(source) == 0 && s.ports.ResolveChargeSource != nil && !c.Synthetic && c.SourceDomain != "development.manual" {
			raw, e := s.ports.ResolveChargeSource(ctx, tx, p.FacilityID, c.SourceDomain, c.SourceKey)
			if e == nil {
				source = raw
			}
		}
		var origin billingChargeSource
		if len(source) > 0 {
			_ = json.Unmarshal(source, &origin)
		}
		if encounter != "" && !revUUID.MatchString(origin.EncounterID) {
			return nil, "", bUnavailable("Bukti owner belum dapat menentukan filter kunjungan; rekonsiliasi worklist tanpa filter sebelum melanjutkan.")
		}
		var item map[string]any
		_ = json.Unmarshal(bRaw(c), &item)
		item["source"] = json.RawMessage(source)
		item["eligible"] = eligibility == nil
		item["problem"] = ""
		if eligibility != nil {
			item["problem"] = "Bukti layanan aktual/identitas belum dapat direkonsiliasi."
		} else {
			mapping, e := s.chargeFinance(ctx, tx, p.FacilityID, c)
			item["ar_mapping_id"] = mapping
			if e != nil {
				item["eligible"] = false
				item["problem"] = "Mapping AR historis charge belum dapat direkonsiliasi."
			}
		}
		return item, origin.EncounterID, nil
	}
	items := []map[string]any{}
	if encounter == "" {
		var rows []Charge
		if e := base.Session(&gorm.Session{}).Order("created_at,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		more := len(rows) > limit
		if more {
			rows = rows[:limit]
		}
		for _, c := range rows {
			item, _, e := row(c)
			if e != nil {
				return nil, e
			}
			items = append(items, item)
		}
		return map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": more}, nil
	}
	matched := 0
	for scanned := 0; scanned <= 10000; scanned += 100 {
		var rows []Charge
		if e := base.Session(&gorm.Session{}).Order("created_at,id").Limit(100).Offset(scanned).Find(&rows).Error; e != nil {
			return nil, e
		}
		if scanned == 10000 && len(rows) > 0 {
			return nil, bUnavailable("Worklist melampaui kapasitas10000 sumber untuk filter kunjungan; persempit pasien atau rekonsiliasi kapasitas.")
		}
		for _, c := range rows {
			item, ownerEncounter, e := row(c)
			if e != nil {
				return nil, e
			}
			if ownerEncounter != encounter {
				continue
			}
			if matched >= offset {
				items = append(items, item)
			}
			matched++
			if len(items) > limit {
				return map[string]any{"items": items[:limit], "limit": limit, "offset": offset, "has_more": true}, nil
			}
		}
		if len(rows) < 100 {
			return map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": false}, nil
		}
	}
	return map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": false}, nil
}
