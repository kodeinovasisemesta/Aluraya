package mpi

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMergeMotherInfantGuard(t *testing.T) {
	mother := Patient{ID: "mother", Status: "active", Version: 1}
	infant := Patient{ID: "infant", Status: "active", Version: 1, InfantOfPatientID: &mother.ID}
	if validMergePair(infant, mother, 1, 1) == nil || validMergePair(mother, infant, 1, 1) == nil {
		t.Fatal("mother and infant were mergeable")
	}
}

func TestMergeRecoveryIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set migrated disposable _test TEST_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test DB")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect test DB")
	}
	raw, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = raw.Close() })
	id := func() string {
		v, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	facility, maker, checker := id(), id(), id()
	for _, actor := range []string{maker, checker} {
		if e = db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) VALUES(?,?,?,'unusable-synthetic-hash','admin',?,?,true)`, actor, "merge-"+actor+"@example.test", "Synthetic MPI Reviewer", facility, id()).Error; e != nil {
			t.Fatal(e)
		}
	}
	svc := New(db)
	ctx := context.Background()
	r := httptest.NewRequest("POST", "/synthetic-mpi-review", nil)
	p := identityapi.Principal{ID: maker, Role: "admin", FacilityID: facility}
	reviewer := identityapi.Principal{ID: checker, Role: "admin", FacilityID: facility}
	patient := func() Patient {
		now := time.Now().UTC()
		v := Patient{ID: id(), FacilityID: facility, MRN: "SYN-" + id(), Name: "Synthetic Patient", Sex: "unknown", IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: maker, UpdatedBy: maker, CreatedAt: now, UpdatedAt: now}
		if e := db.Create(&v).Error; e != nil {
			t.Fatal(e)
		}
		v, e := svc.loadPatient(ctx, db, facility, v.ID, false)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	proposal := func(a, b Patient) MergeProposal {
		v, e := svc.newMergeReview(a, b, p, "Synthetic explicit identity match", "Synthetic evidence reviewed, no real identifiers")
		if e != nil {
			t.Fatal(e)
		}
		m := MergeProposal{MergeReview: v}
		if e = db.Create(&m).Error; e != nil {
			t.Fatal(e)
		}
		return m
	}
	recoverProposal := func(m MergeProposal) RecoveryProposal {
		a, e := svc.loadPatient(ctx, db, facility, m.SourceID, false)
		if e != nil {
			t.Fatal(e)
		}
		b, e := svc.loadPatient(ctx, db, facility, m.TargetID, false)
		if e != nil {
			t.Fatal(e)
		}
		if e = svc.checkRecovery(ctx, db, m, a, b); e != nil {
			t.Fatal(e)
		}
		v, e := svc.newMergeReview(a, b, p, "Synthetic wrong merge correction", "Synthetic separate identity recovery evidence")
		if e != nil {
			t.Fatal(e)
		}
		q := RecoveryProposal{MergeReview: v, MergeID: m.ID}
		if e = db.Create(&q).Error; e != nil {
			t.Fatal(e)
		}
		return q
	}
	a, b := patient(), patient()
	if _, _, e = svc.lockMergePatients(ctx, db, facility, strings.ToUpper(a.ID), a.ID); e == nil {
		t.Fatal("case-varied same UUID accepted as two patients")
	}
	originalMRN, originalName := a.MRN, a.Name
	m := proposal(a, b)
	if _, e = svc.decideMerge(r, p, m.ID, 1, "", false); e == nil {
		t.Fatal("self review accepted")
	}
	if _, e = svc.decideMerge(r, reviewer, m.ID, 99, "", false); e == nil {
		t.Fatal("stale proposal version accepted")
	}
	m, e = svc.decideMerge(r, reviewer, m.ID, 1, "Synthetic reviewed evidence", false)
	if e != nil {
		t.Fatal(e)
	}
	canonical, chain, e := svc.resolveCanonical(ctx, db, facility, a.ID)
	if e != nil || canonical.ID != b.ID || len(chain) != 2 {
		t.Fatal("old UUID alias failed", e)
	}
	source, e := svc.loadPatient(ctx, db, facility, a.ID, false)
	if e != nil || source.MRN != originalMRN || source.Name != originalName || source.Status != "merged" {
		t.Fatal("merge overwrote source identity", e)
	}
	if e = db.Model(&MergeProposal{}).Where("id=?", m.ID).Update("reason", "tampered evidence").Error; e == nil {
		t.Fatal("approved history was mutable")
	}
	q := recoverProposal(m)
	if _, e = svc.decideRecovery(r, p, q.ID, 1, "", false); e == nil {
		t.Fatal("self recovery accepted")
	}
	q, e = svc.decideRecovery(r, reviewer, q.ID, 1, "Synthetic recovery independently approved", false)
	if e != nil {
		t.Fatal(e)
	}
	canonical, _, e = svc.resolveCanonical(ctx, db, facility, a.ID)
	if e != nil || canonical.ID != a.ID || canonical.MRN != originalMRN || canonical.Name != originalName {
		t.Fatal("safe recovery failed", e)
	}
	if _, e = svc.decideRecovery(r, reviewer, q.ID, q.Version, "", false); e == nil {
		t.Fatal("recovery replay accepted")
	}
	// Chained UUID aliases survive a second explicit merge. The older edge can
	// never be recovered through a later dependent merge, even after its undo.
	c, d, f := patient(), patient(), patient()
	first, e := svc.decideMerge(r, reviewer, proposal(c, d).ID, 1, "", false)
	if e != nil {
		t.Fatal(e)
	}
	d, e = svc.loadPatient(ctx, db, facility, d.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	second, e := svc.decideMerge(r, reviewer, proposal(d, f).ID, 1, "", false)
	if e != nil {
		t.Fatal(e)
	}
	canonical, chain, e = svc.resolveCanonical(ctx, db, facility, c.ID)
	if e != nil || canonical.ID != f.ID || len(chain) != 3 {
		t.Fatal("chained alias failed", e)
	}
	c, e = svc.loadPatient(ctx, db, facility, c.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	d, e = svc.loadPatient(ctx, db, facility, d.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	if validMergePair(d, c, d.Version, c.Version) == nil {
		t.Fatal("cycle attempt accepted")
	}
	if svc.checkRecovery(ctx, db, first, c, d) == nil {
		t.Fatal("dependent merge recoverable")
	}
	qs := recoverProposal(second)
	if _, e = svc.decideRecovery(r, reviewer, qs.ID, 1, "Synthetic latest edge recovery", false); e != nil {
		t.Fatal(e)
	}
	canonical, _, e = svc.resolveCanonical(ctx, db, facility, c.ID)
	if e != nil || canonical.ID != d.ID {
		t.Fatal("chained alias after recovery failed", e)
	}
	// Record a synthetic future-domain use in its transaction after proposing
	// recovery; approval must recheck and reject despite unchanged demographics.
	x, y := patient(), patient()
	priorKey := id()
	if e = db.Transaction(func(tx *gorm.DB) error {
		return svc.RecordReferenceUse(ctx, tx, facility, x.ID, "synthetic.encounter", priorKey)
	}); e != nil {
		t.Fatal(e)
	}
	used, e := svc.decideMerge(r, reviewer, proposal(x, y).ID, 1, "", false)
	if e != nil {
		t.Fatal(e)
	}
	unsafe := recoverProposal(used)
	probePatient := patient()
	probeAuditID := id()
	e = db.Transaction(func(tx *gorm.DB) error {
		// Simulate a consuming domain's writes before it records its binding.
		// The caller must propagate the conflict so all work rolls back.
		if err := tx.Model(&Patient{}).Where("id=?", probePatient.ID).Update("phone", "+62000044444").Error; err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{ID: probeAuditID, ActorID: &maker, FacilityID: &facility, Action: "synthetic.domain.write", ObjectType: "synthetic_domain", ObjectID: priorKey, Outcome: "success"}); err != nil {
			return err
		}
		return svc.RecordReferenceUse(ctx, tx, facility, x.ID, "synthetic.encounter", priorKey)
	})
	var conflict *mpiProblem
	if !errors.As(e, &conflict) || conflict.Status != 409 {
		t.Fatal("reusing premerge reference key did not abort with conflict")
	}
	var probeCount int64
	if e = db.Table("audit.events").Where("id=?", probeAuditID).Count(&probeCount).Error; e != nil || probeCount != 0 {
		t.Fatal("rejected reference committed consuming audit")
	}
	probePatient, e = svc.loadPatient(ctx, db, facility, probePatient.ID, false)
	if e != nil || probePatient.Phone != "" {
		t.Fatal("rejected reference committed preceding domain write")
	}
	if e = svc.RecordReferenceUse(ctx, db, facility, x.ID, "synthetic.encounter", id()); e == nil {
		t.Fatal("reference use accepted without caller transaction")
	}
	if e = db.Transaction(func(tx *gorm.DB) error {
		return svc.RecordReferenceUse(ctx, tx, facility, x.ID, "synthetic.encounter", priorKey+":v2")
	}); e != nil {
		t.Fatal(e)
	}
	if _, e = svc.decideRecovery(r, reviewer, unsafe.ID, 1, "", false); e == nil {
		t.Fatal("downstream reference did not block recovery")
	}
	// Changes after proposing merge cannot be silently incorporated at approval.
	staleA, staleB := patient(), patient()
	stale := proposal(staleA, staleB)
	if e = db.Model(&Patient{}).Where("id=?", staleA.ID).Update("version", 2).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = svc.decideMerge(r, reviewer, stale.ID, 1, "", false); e == nil {
		t.Fatal("stale patient state approved")
	}
	// Two reviewers racing on one proposal consume its version once.
	raceA, raceB := patient(), patient()
	race := proposal(raceA, raceB)
	results := make(chan error, 2)
	for n := 0; n < 2; n++ {
		go func() { _, e := svc.decideMerge(r, reviewer, race.ID, 1, "", false); results <- e }()
	}
	wins := 0
	for n := 0; n < 2; n++ {
		if <-results == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatal("concurrent approval did not serialize")
	}
	oppositeA, oppositeB := patient(), patient()
	forward, backward := proposal(oppositeA, oppositeB), proposal(oppositeB, oppositeA)
	competing := make(chan error, 2)
	for _, candidate := range []MergeProposal{forward, backward} {
		go func(v MergeProposal) { _, err := svc.decideMerge(r, reviewer, v.ID, 1, "", false); competing <- err }(candidate)
	}
	winningDirections := 0
	for n := 0; n < 2; n++ {
		if <-competing == nil {
			winningDirections++
		}
	}
	if winningDirections != 1 {
		t.Fatal("conflicting directions created a cycle or both failed")
	}
	resolvedA, _, err := svc.resolveCanonical(ctx, db, facility, oppositeA.ID)
	if err != nil {
		t.Fatal(err)
	}
	resolvedB, _, err := svc.resolveCanonical(ctx, db, facility, oppositeB.ID)
	if err != nil || resolvedA.ID != resolvedB.ID {
		t.Fatal("conflicting approvals corrupted canonical graph", err)
	}
	if _, _, e = svc.lockMergePatients(ctx, db, id(), raceA.ID, raceB.ID); e == nil {
		t.Fatal("cross facility identity loaded")
	}
	// Preserve resolvability: appending another target to a full 32-node chain
	// would make the oldest alias exceed the core resolver's safety bound.
	deepRoot := patient()
	previous := deepRoot.ID
	for n := 0; n < 31; n++ {
		alias := patient()
		if e = db.Model(&Patient{}).Where("id=?", alias.ID).Updates(map[string]any{"status": "merged", "merged_into": previous, "version": 2}).Error; e != nil {
			t.Fatal(e)
		}
		previous = alias.ID
	}
	if e = svc.checkMergeDepth(ctx, db, facility, deepRoot.ID); e == nil {
		t.Fatal("merge could strand a chain beyond resolver bound")
	}
}
