package governance

import (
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

func TestContentValidationAndStableSnapshotHash(t *testing.T) {
	d := Document{StreamID: "stream", Type: "clinical_template", Code: "SOAP-DEMO", Title: "Synthetic SOAP", Body: `{"sections":["subjective"]}`, ContentType: "application/json", Revision: 1, EffectiveAt: time.Unix(1000, 0).UTC()}
	if !validDocument(d) {
		t.Fatal("valid JSON template rejected")
	}
	hash := hashDocument(d)
	d.Status, d.Version, d.ContentHash = "retired", 22, hash
	if hashDocument(d) != hash {
		t.Fatal("lifecycle metadata changed immutable content hash")
	}
	d.Body = `{"sections":`
	if validDocument(d) {
		t.Fatal("invalid JSON accepted")
	}
	d.Body, d.ContentType, d.Code = "Synthetic content", "text/plain", "bad code"
	if validDocument(d) {
		t.Fatal("invalid code accepted")
	}
}

// Uses only a migrated disposable database. Each run adds isolated synthetic
// fixtures; no existing records, schemas or database are reset/deleted.
func TestDocumentReviewAndPublicationIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a migrated disposable PostgreSQL _test database")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("integration tests require a disposable _test database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect disposable database")
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	id := func() string {
		v, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	facility, maker, checker, editor := id(), id(), id(), id()
	for _, uid := range []string{maker, checker, editor} {
		if err := db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) VALUES(?,?,?,'synthetic-unusable-hash','admin',?,?,true)`, uid, "governance-"+uid+"@example.test", "Synthetic Governance Reviewer", facility, id()).Error; err != nil {
			t.Fatal(err)
		}
	}
	p := identityapi.Principal{ID: maker, Role: "admin", FacilityID: facility}
	reviewer := identityapi.Principal{ID: checker, Role: "admin", FacilityID: facility}
	svc := New(db, nil)
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc.now = func() time.Time { return now }
	r := httptest.NewRequest("POST", "/synthetic-governance-transition", nil)
	seed := func(code string, effective time.Time) Document {
		d := Document{ID: id(), StreamID: id(), FacilityID: facility, Type: "sop", Code: code, Title: "Synthetic SOP", Body: "Synthetic procedure without patient data", ContentType: "text/plain", Revision: 1, Version: 1, Status: "draft", EffectiveAt: effective, CreatedBy: maker, LastEditedBy: maker, CreatedAt: now, UpdatedAt: now}
		if err := db.Exec(`INSERT INTO governance.document_streams(id,facility_id,type,code) VALUES(?,?,?,?)`, d.StreamID, facility, d.Type, d.Code).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&d).Error; err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := seed("SYN-"+id(), now)
	d, err = svc.transition(r, p, d.ID, "submit", d.Version)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.transition(r, p, d.ID, "approve", d.Version); !errors.Is(err, errSelfReview) {
		t.Fatal("maker approved own document")
	}
	if _, err = svc.transition(r, reviewer, d.ID, "approve", d.Version-1); !errors.Is(err, errConflict) {
		t.Fatal("stale version accepted")
	}
	d, err = svc.transition(r, reviewer, d.ID, "approve", d.Version)
	if err != nil {
		t.Fatal(err)
	}
	approvedHash := d.ContentHash
	if len(approvedHash) != 64 {
		t.Fatal("missing SHA256 evidence")
	}
	if err = db.Model(&Document{}).Where("id=?", d.ID).Update("body", "tampered").Error; err == nil {
		t.Fatal("runtime mutated approved document body")
	}
	if err = db.Model(&Document{}).Where("id=?", d.ID).Update("reviewed_by", editor).Error; err == nil {
		t.Fatal("runtime mutated approval evidence")
	}
	d, err = svc.transition(r, p, d.ID, "publish", d.Version)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "active" || d.PublishedAt == nil || d.ContentHash != approvedHash {
		t.Fatal("publication lost approval snapshot")
	}
	if _, err = svc.scopedDoc(db, identityapi.Principal{ID: checker, Role: "admin", FacilityID: id()}, d.ID, false); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("cross facility document exposed")
	}
	if _, err = svc.scopedDoc(db, identityapi.Principal{ID: checker, Role: "viewer", FacilityID: facility}, d.ID, false); err != nil {
		t.Fatal("published SOP unavailable to reader")
	}
	// Simulate the next immutable revision in the same stream; publication must
	// atomically retire the old active revision and retain its original hash.
	next := d
	next.ID, next.Revision, next.Version, next.Status = id(), 2, 1, "draft"
	next.CreatedBy, next.LastEditedBy = maker, maker
	next.SubmittedBy, next.ReviewedBy, next.ReviewedAt, next.PublishedAt, next.RetiredAt = nil, nil, nil, nil, nil
	next.ContentHash, next.Body = "", "Synthetic revision two"
	if err = db.Create(&next).Error; err != nil {
		t.Fatal(err)
	}
	next, err = svc.transition(r, p, next.ID, "submit", 1)
	if err != nil {
		t.Fatal(err)
	}
	next, err = svc.transition(r, reviewer, next.ID, "approve", next.Version)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.transition(r, p, next.ID, "publish", next.Version); err != nil {
		t.Fatal(err)
	}
	var old Document
	if err = db.Take(&old, "id=?", d.ID).Error; err != nil {
		t.Fatal(err)
	}
	if old.Status != "retired" || old.ContentHash != approvedHash || hashDocument(old) != approvedHash {
		t.Fatal("replacement changed historical snapshot")
	}
	var active int64
	if err = db.Model(&Document{}).Where("stream_id=? AND status='active'", d.StreamID).Count(&active).Error; err != nil || active != 1 {
		t.Fatal("stream has overlapping active versions")
	}
	future := seed("FUT-"+id(), now.Add(time.Hour))
	future, err = svc.transition(r, p, future.ID, "submit", 1)
	if err != nil {
		t.Fatal(err)
	}
	future, err = svc.transition(r, reviewer, future.ID, "approve", future.Version)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.transition(r, p, future.ID, "publish", future.Version); !errors.Is(err, errInvalid) {
		t.Fatal("future version falsely activated")
	}
	if _, err = svc.scopedDoc(db, identityapi.Principal{ID: checker, Role: "viewer", FacilityID: facility}, future.ID, false); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("reader saw unpublished document")
	}
	// Last-editor and submitter separation applies even when neither is creator.
	edited := seed("EDIT-"+id(), now)
	if err = db.Model(&Document{}).Where("id=?", edited.ID).Update("last_edited_by", editor).Error; err != nil {
		t.Fatal(err)
	}
	edited, err = svc.transition(r, reviewer, edited.ID, "submit", edited.Version)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.transition(r, reviewer, edited.ID, "approve", edited.Version); !errors.Is(err, errSelfReview) {
		t.Fatal("submitter approved own submission")
	}
	if _, err = svc.transition(r, identityapi.Principal{ID: editor, Role: "admin", FacilityID: facility}, edited.ID, "approve", edited.Version); !errors.Is(err, errSelfReview) {
		t.Fatal("last editor approved own changes")
	}
	// Two callers publishing the same reviewed version must serialize on the
	// stream and exactly one may consume the optimistic version.
	concurrent := seed("RACE-"+id(), now)
	concurrent, err = svc.transition(r, p, concurrent.ID, "submit", concurrent.Version)
	if err != nil {
		t.Fatal(err)
	}
	concurrent, err = svc.transition(r, reviewer, concurrent.ID, "approve", concurrent.Version)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for n := 0; n < 2; n++ {
		go func() { _, e := svc.transition(r, p, concurrent.ID, "publish", concurrent.Version); results <- e }()
	}
	winners, conflicts := 0, 0
	for n := 0; n < 2; n++ {
		e := <-results
		if e == nil {
			winners++
		} else if errors.Is(e, errConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if winners != 1 || conflicts != 1 {
		t.Fatal("concurrent publication bypassed optimistic version")
	}
	var count int64
	if err = db.Table("audit.events").Where("facility_id=? AND action LIKE 'governance.document.%'", facility).Count(&count).Error; err != nil || count < 9 {
		t.Fatal("transactional lifecycle audit missing")
	}
}
