package mpi

import (
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"sort"
	"strings"
	"time"
)

type SearchInput struct {
	Query            string            `json:"query"`
	MRN              string            `json:"mrn"`
	Name             string            `json:"name"`
	BirthDate        *string           `json:"birth_date"`
	Sex              string            `json:"sex"`
	Phone            string            `json:"phone"`
	Identifier       *IdentifierInput  `json:"identifier"`
	Identifiers      []IdentifierInput `json:"identifiers"`
	Limit            int               `json:"limit"`
	Offset           int               `json:"offset"`
	ExcludePatientID string            `json:"exclude_patient_id"`
}

func (in *SearchInput) valid(now time.Time) error {
	in.Query = strings.TrimSpace(in.Query)
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.MRN = strings.TrimSpace(in.MRN)
	in.Phone = strings.TrimSpace(in.Phone)
	if in.Limit == 0 {
		in.Limit = 50
	}
	if in.Limit < 1 || in.Limit > 100 {
		return mpiInvalidField("limit", "Jumlah hasil per halaman harus antara 1 dan 100.")
	}
	if in.Offset < 0 || in.Offset > 100000 {
		return mpiInvalidField("offset", "Posisi awal pencarian harus antara 0 dan 100000.")
	}
	if in.Query != "" && !bounded(in.Query, 2, 160) {
		return mpiInvalidField("query", "Isi kata pencarian sepanjang 2–160 karakter.")
	}
	if in.MRN != "" && !bounded(in.MRN, 2, 80) {
		return mpiInvalidField("mrn", "Isi nomor rekam medis sepanjang 2–80 karakter.")
	}
	if err := validateDemographics(in.Name, in.BirthDate, in.Sex, false, now); err != nil {
		return err
	}
	if err := validateContact("", in.Phone, ""); err != nil {
		return err
	}
	if in.ExcludePatientID != "" && !mpiUUID.MatchString(in.ExcludePatientID) {
		return mpiInvalidField("exclude_patient_id", "Periksa ID pasien yang dikecualikan.")
	}
	if in.Identifier != nil {
		in.Identifiers = append(in.Identifiers, *in.Identifier)
	}
	if len(in.Identifiers) > 20 {
		return mpiInvalidField("identifiers", "Gunakan maksimal 20 identifier pencarian.")
	}
	for i := range in.Identifiers {
		path := fmt.Sprintf("identifiers.%d", i)
		if in.Identifier != nil && i == len(in.Identifiers)-1 {
			path = "identifier"
		}
		if err := normalizeIdentifier(&in.Identifiers[i], path); err != nil {
			return err
		}
	}
	if in.Query == "" && in.MRN == "" && in.Name == "" && in.BirthDate == nil && in.Phone == "" && len(in.Identifiers) == 0 {
		return mpiInvalidField("query", "Isi minimal satu kriteria identitas selain jenis kelamin.")
	}
	return nil
}
func like(v string) string {
	return "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(v) + "%"
}
func searchConditions(in SearchInput) []struct {
	sql  string
	args []any
} {
	conditions := []struct {
		sql  string
		args []any
	}{}
	add := func(sql string, args ...any) {
		conditions = append(conditions, struct {
			sql  string
			args []any
		}{sql, args})
	}
	if in.Query != "" {
		if digits := normalizedPhone(in.Query); len(digits) >= 5 {
			add("(p.name ILIKE ? OR p.mrn ILIKE ? OR regexp_replace(p.phone,'[^0-9]','','g') LIKE ?)", like(in.Query), like(in.Query), "%"+digits+"%")
		} else {
			add("(p.name ILIKE ? OR p.mrn ILIKE ?)", like(in.Query), like(in.Query))
		}
	}
	if in.MRN != "" {
		add("lower(p.mrn)=lower(?)", in.MRN)
	}
	if in.Name != "" {
		add("p.name ILIKE ?", like(in.Name))
	}
	if in.BirthDate != nil {
		add("p.birth_date=?", *in.BirthDate)
	}
	if in.Sex != "" {
		add("p.sex=?", in.Sex)
	}
	if in.Phone != "" {
		add("regexp_replace(p.phone,'[^0-9]','','g')=?", normalizedPhone(in.Phone))
	}
	for _, v := range in.Identifiers {
		add("EXISTS(SELECT 1 FROM mpi.identifiers i WHERE i.patient_id=p.id AND i.facility_id=p.facility_id AND i.active=true AND i.system=? AND i.normalized_value=?)", v.System, normalizeValue(v.Value))
	}
	return conditions
}
func (s *Service) searchHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	var in SearchInput
	if !mpiDecode(w, r, &in) {
		return
	}
	if e := in.valid(s.now()); e != nil {
		mpiFailure(w, e)
		return
	}
	q := s.db.WithContext(r.Context()).Table("mpi.patients AS p").Select("p.*").Where("p.facility_id=?", p.FacilityID)
	for _, c := range searchConditions(in) {
		q = q.Where(c.sql, c.args...)
	}
	var hits []Patient
	// Bound source reads as well as response size. An alias match is returned as
	// its current canonical patient while preserving the matched old UUID/MRN.
	if e := q.Order("p.id").Limit(in.Limit + 1).Offset(in.Offset).Find(&hits).Error; e != nil {
		mpiFailure(w, e)
		return
	}
	hasMore := len(hits) > in.Limit
	if hasMore {
		hits = hits[:in.Limit]
	}
	items := []Patient{}
	byID := map[string]int{}
	for _, hit := range hits {
		canonical, _, e := s.resolveCanonical(r.Context(), s.db, p.FacilityID, hit.ID)
		if e != nil {
			mpiFailure(w, e)
			return
		}
		index, exists := byID[canonical.ID]
		if !exists {
			index = len(items)
			byID[canonical.ID] = index
			items = append(items, canonical)
		}
		if hit.ID != canonical.ID {
			items[index].MatchedAliases = append(items[index].MatchedAliases, Alias{ID: hit.ID, MRN: hit.MRN})
		}
	}
	if e := s.readAudit(r, p, "mpi.patient.search", ""); e != nil {
		mpiFailure(w, e)
		return
	}
	mpiRespond(w, 200, map[string]any{"items": items, "limit": in.Limit, "offset": in.Offset, "has_more": hasMore})
}

type Candidate struct {
	Patient Patient  `json:"patient"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
}

func candidateScore(p Patient, in SearchInput) (int, []string) {
	score := 0
	reasons := []string{}
	add := func(points int, reason string) { score += points; reasons = append(reasons, reason) }
	for _, wanted := range in.Identifiers {
		for _, actual := range p.Identifiers {
			if wanted.System == actual.System && normalizeValue(wanted.Value) == actual.NormalizedValue {
				add(100, "identifier_exact:"+wanted.System)
				break
			}
		}
	}
	if in.MRN != "" && strings.EqualFold(in.MRN, p.MRN) {
		add(100, "mrn_exact")
	}
	if in.MRN == "" && in.Query != "" && strings.EqualFold(in.Query, p.MRN) {
		add(100, "mrn_exact")
	}
	name := in.Name
	if name == "" {
		name = in.Query
	}
	if name != "" {
		a, b := normalizeValue(name), normalizeValue(p.Name)
		if a == b {
			add(40, "name_exact")
		} else if strings.Contains(a, b) || strings.Contains(b, a) {
			add(20, "name_partial")
		}
	}
	if in.BirthDate != nil && p.BirthDate != nil && *in.BirthDate == *p.BirthDate {
		add(30, "birth_date_exact")
	}
	if in.Phone != "" && normalizedPhone(in.Phone) == normalizedPhone(p.Phone) {
		add(20, "phone_exact")
	}
	if in.Phone == "" && len(normalizedPhone(in.Query)) >= 5 && normalizedPhone(in.Query) == normalizedPhone(p.Phone) {
		add(20, "phone_exact")
	}
	if score > 0 && in.Sex != "" && in.Sex != "unknown" && in.Sex == p.Sex {
		add(5, "sex_agrees")
	}
	return score, reasons
}
func (s *Service) matchesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	var in SearchInput
	if !mpiDecode(w, r, &in) {
		return
	}
	if e := in.valid(s.now()); e != nil {
		mpiFailure(w, e)
		return
	}
	conditions := searchConditions(in)
	ors := s.db.Session(&gorm.Session{NewDB: true})
	for _, c := range conditions {
		// Sex is a corroborating attribute, not a standalone duplicate signal.
		// Including it in the OR pool would crowd out names with unrelated rows.
		if c.sql == "p.sex=?" {
			continue
		}
		ors = ors.Or(c.sql, c.args...)
	}
	q := s.db.WithContext(r.Context()).Table("mpi.patients AS p").Select("p.*").Where("p.facility_id=?", p.FacilityID).Where(ors)
	// An exact claim must survive the broad-name candidate cap. There are at
	// most 20 unique identifier claims plus one exact MRN in a request.
	strong, strongArgs := []string{}, []any{}
	if in.MRN != "" {
		strong = append(strong, "lower(p.mrn)=lower(?)")
		strongArgs = append(strongArgs, in.MRN)
	}
	if in.Query != "" {
		strong = append(strong, "lower(p.mrn)=lower(?)")
		strongArgs = append(strongArgs, in.Query)
	}
	for _, v := range in.Identifiers {
		strong = append(strong, "EXISTS(SELECT 1 FROM mpi.identifiers i WHERE i.patient_id=p.id AND i.facility_id=p.facility_id AND i.active=true AND i.system=? AND i.normalized_value=?)")
		strongArgs = append(strongArgs, v.System, normalizeValue(v.Value))
	}
	// Rank exact demographic evidence before partial broad matches as well,
	// especially for registrations where external identifiers are unavailable.
	orders, orderArgs := []string{}, []any{}
	if len(strong) > 0 {
		orders = append(orders, "CASE WHEN ("+strings.Join(strong, " OR ")+") THEN 0 ELSE 1 END")
		orderArgs = append(orderArgs, strongArgs...)
	}
	if in.Name != "" && in.BirthDate != nil {
		orders = append(orders, "CASE WHEN lower(p.name)=lower(?) AND p.birth_date=? THEN 0 ELSE 1 END")
		orderArgs = append(orderArgs, in.Name, *in.BirthDate)
	}
	if in.Name != "" {
		orders = append(orders, "CASE WHEN lower(p.name)=lower(?) THEN 0 ELSE 1 END")
		orderArgs = append(orderArgs, in.Name)
	}
	orders = append(orders, "p.id")
	q = q.Clauses(clause.OrderBy{Expression: clause.Expr{SQL: strings.Join(orders, ","), Vars: orderArgs}})
	var hits []Patient
	if e := q.Limit(501).Find(&hits).Error; e != nil {
		mpiFailure(w, e)
		return
	}
	truncated := len(hits) > 500
	if truncated {
		hits = hits[:500]
	}
	byID := map[string]Candidate{}
	for _, hit := range hits {
		original, e := s.loadPatient(r.Context(), s.db, p.FacilityID, hit.ID, false)
		if e != nil {
			mpiFailure(w, e)
			return
		}
		score, reasons := candidateScore(original, in)
		if score == 0 {
			continue
		}
		canonical, _, e := s.resolveCanonical(r.Context(), s.db, p.FacilityID, hit.ID)
		if e != nil {
			mpiFailure(w, e)
			return
		}
		if canonical.ID == in.ExcludePatientID {
			continue
		}
		prior, ok := byID[canonical.ID]
		if !ok || score > prior.Score {
			if hit.ID != canonical.ID {
				canonical.MatchedAliases = []Alias{{ID: hit.ID, MRN: hit.MRN}}
			}
			byID[canonical.ID] = Candidate{Patient: canonical, Score: score, Reasons: reasons}
		}
	}
	items := []Candidate{}
	for _, v := range byID {
		items = append(items, v)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		return items[i].Patient.ID < items[j].Patient.ID
	})
	if len(items) > in.Limit {
		items = items[:in.Limit]
	}
	if e := s.readAudit(r, p, "mpi.patient.matches", ""); e != nil {
		mpiFailure(w, e)
		return
	}
	mpiRespond(w, 200, map[string]any{"candidates": items, "limit": in.Limit, "score_kind": "heuristic", "auto_merge": false, "source_limit": 500, "truncated": truncated})
}
