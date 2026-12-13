package diagnostics

import (
	"context"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Lab and radiology are authorized separately: diagnostics.<action> covers both
// modalities, lab.<action> / radiology.<action> cover one each.
var diagnosticKinds = []string{"lab", "radiology"}

func canKind(p identityapi.Principal, action, kind string) bool {
	if p.HasPermission("diagnostics." + action) {
		return true
	}
	return (kind == "lab" || kind == "radiology") && p.HasPermission(kind+"."+action)
}

func allowedKinds(p identityapi.Principal, action string) []string {
	out := []string{}
	for _, k := range diagnosticKinds {
		if canKind(p, action, k) {
			out = append(out, k)
		}
	}
	return out
}

// diagGate rejects requests from accounts with no diagnostics access at all for
// the action; per-modality checks happen once the case/profile kind is known.
func diagGate(action string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		if len(allowedKinds(p, action)) == 0 {
			failure(w, forbidden("Akses penunjang (laboratorium/radiologi) belum diberikan untuk akun ini."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// kindFilter narrows a list filter to the modalities the account may read.
func kindFilter(p identityapi.Principal, k string) (string, error) {
	kinds := allowedKinds(p, "read")
	if k != "" {
		if !canKind(p, "read", k) {
			return k, forbidden("Akun ini tidak berwenang membuka modul penunjang tersebut.")
		}
		return k, nil
	}
	if len(kinds) == 1 {
		return kinds[0], nil
	}
	return "", nil
}

func (s *Service) caseKind(ctx context.Context, tx *gorm.DB, fac, id string) (string, error) {
	var c Case
	e := tx.WithContext(ctx).Select("kind").Where("facility_id=? AND id=?", fac, id).Take(&c).Error
	return c.Kind, e
}

// kindGate checks the modality-specific permission for a mutation.
func (s *Service) kindGate(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, path, id string, input any) error {
	if p.HasPermission("diagnostics." + action) {
		return nil
	}
	var kind string
	var e error
	switch {
	case path == "profiles":
		if in, ok := input.(ProfileInput); ok {
			kind = in.Kind
		}
	case strings.HasPrefix(path, "profiles/"):
		var v Profile
		e = tx.WithContext(ctx).Select("kind").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error
		kind = v.Kind
	case path == "cases":
		if in, ok := input.(AcceptInput); ok {
			var o orderRef
			o, _, e = s.order(ctx, tx, p.FacilityID, in.OrderID)
			kind = o.Kind
		}
	case strings.HasPrefix(path, "cases/"):
		kind, e = s.caseKind(ctx, tx, p.FacilityID, id)
	case strings.HasPrefix(path, "specimens/"):
		var v Specimen
		if e = tx.WithContext(ctx).Select("case_id").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e == nil {
			kind, e = s.caseKind(ctx, tx, p.FacilityID, v.CaseID)
		}
	case strings.HasPrefix(path, "results/"):
		var v Result
		if e = tx.WithContext(ctx).Select("case_id").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e == nil {
			kind, e = s.caseKind(ctx, tx, p.FacilityID, v.CaseID)
		}
	}
	if e != nil {
		return e
	}
	if !canKind(p, action, kind) {
		if kind == "radiology" {
			return forbidden("Tindakan radiologi memerlukan hak akses radiologi.")
		}
		return forbidden("Tindakan laboratorium memerlukan hak akses laboratorium.")
	}
	return nil
}
