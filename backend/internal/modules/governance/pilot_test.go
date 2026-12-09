package governance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"aluraya/backend/internal/modules/identity"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPilotReadinessPolicy(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	s := &PilotService{now: func() time.Time { return now }}
	d := PilotDetail{Item: PilotRelease{Purpose: "engineering_rehearsal", TargetEnvironment: "development", ScopeHash: strings.Repeat("a", 64), EndsAt: now.Add(time.Hour)}, Runtime: PilotRuntimeFacts{Environment: "test", Ready: true, SchemaVersion: 30, RequiredSchemaVersion: 30}, SOPs: []PilotSOP{{ID: "sop", Status: "active", ContentHash: strings.Repeat("b", 64)}}}
	if s.readiness(d).Ready {
		t.Fatal("missing evidence passed")
	}
	for _, g := range pilotGates {
		d.Evidence = append(d.Evidence, PilotEvidence{ID: g.Code, GateCode: g.Code, Origin: "engineering", ScopeHash: d.Item.ScopeHash, ObservedAt: now, ExpiresAt: now.Add(time.Hour), Review: &PilotEvidenceReview{Outcome: "accepted"}})
	}
	if r := s.readiness(d); !r.Ready || r.Result != "ready_for_rehearsal" {
		t.Fatal("valid rehearsal not ready", r)
	}
	d.Item.Capabilities = []PilotCapability{{Code: "payment_digital", Status: "enabled", RequiredIntegrations: []string{"payment_gateway"}}}
	d.Runtime.Integrations = []PilotIntegrationFact{{Code: "payment_gateway", Configured: true, Verified: false}}
	if s.readiness(d).Ready {
		t.Fatal("configured but unverified partner passed")
	}
	d.Runtime.Integrations[0].Verified = true
	d.Item.Purpose = "operational_pilot"
	d.Item.TargetEnvironment = "production"
	d.Runtime.Environment = "production"
	if s.readiness(d).Ready {
		t.Fatal("engineering evidence falsely became RS authorization")
	}
	d.Item.Purpose = "engineering_rehearsal"
	d.Item.TargetEnvironment = "development"
	d.Runtime.Environment = "test"
	d.Issues = []PilotIssue{{ID: "low-risk", Severity: "low", RiskClass: "stock_money"}}
	if s.readiness(d).Ready {
		t.Fatal("critical class hidden behind low severity")
	}
	d.Issues[0].Resolution = &PilotIssueResolution{}
	d.Evidence[0].ExpiresAt = now
	if s.readiness(d).Ready {
		t.Fatal("expired evidence passed")
	}
}

func TestPilotPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated dedicated _test PostgreSQL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test database required")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect dedicated PostgreSQL")
	}
	raw, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = raw.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	facility, unit, makerID, checkerID, otherID := pID(), pID(), pID(), pID(), pID()
	now := time.Now().UTC().Truncate(time.Microsecond)
	password := "SYNTHETIC-pilot-test-password"
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	must(e)
	for _, entry := range [][3]string{{makerID, facility, "admin"}, {checkerID, facility, "admin"}, {otherID, pID(), "admin"}} {
		must(db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id)VALUES(?,?,?, ?,?,?,?)", entry[0], entry[0]+"@example.test", "Synthetic Pilot Actor", string(hash), entry[2], entry[1], unit).Error)
	}
	auth, e := identity.New(db, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{0x42}, 32), RequireAdminMFA: false})
	must(e)
	var probeDown atomic.Bool
	s := NewPilot(db, PilotPorts{ValidateUnit: func(_ context.Context, _ *gorm.DB, f, id string) error {
		if f != facility || id != unit {
			return errors.New("outside synthetic unit")
		}
		return nil
	}, RuntimeFacts: func(_ context.Context, _ *gorm.DB, _ string) (PilotRuntimeFacts, error) {
		return PilotRuntimeFacts{Environment: "test", Ready: !probeDown.Load(), SchemaVersion: 30, RequiredSchemaVersion: 30, Integrations: []PilotIntegrationFact{{Code: "payment_gateway", Configured: true, Verified: false}}}, nil
	}})
	s.now = func() time.Time { return now }
	mux := http.NewServeMux()
	auth.RegisterRoutes(mux)
	s.RegisterRoutes(mux, auth)
	type session struct {
		cookie *http.Cookie
		csrf   string
	}
	remote := "[fd00:" + strings.ReplaceAll(makerID, "-", "")[:4] + "::1]:10000"
	call := func(method, path string, body any, a *session) *httptest.ResponseRecorder {
		var b []byte
		if body != nil {
			b = pJSON(body)
		}
		r := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(b))
		r.RemoteAddr = remote
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:3000")
		if a != nil {
			r.AddCookie(a.cookie)
			r.Header.Set("X-CSRF-Token", a.csrf)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	obj := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		if w.Code != status {
			t.Fatalf("want%d got%d: %s", status, w.Code, w.Body.String())
		}
		var v map[string]any
		must(json.Unmarshal(w.Body.Bytes(), &v))
		return v
	}
	login := func(id string) *session {
		w := call("POST", "auth/login", map[string]any{"email": id + "@example.test", "password": password}, nil)
		v := obj(w, 200)
		return &session{w.Result().Cookies()[0], v["csrf_token"].(string)}
	}
	maker, checker, foreign := login(makerID), login(checkerID), login(otherID)
	base := "governance/pilot/releases"
	action := func(version int64) PilotAction {
		return PilotAction{IdempotencyKey: pID(), Version: version, Reason: "Synthetic pilot verification reason", EvidenceRef: "SYN_PRIVATE_OPERATOR_EVIDENCE"}
	}
	input := func() PilotReleaseInput {
		return PilotReleaseInput{PilotAction: action(0), Code: "SYN_" + pID(), Name: "Synthetic Rehearsal Release", UnitID: unit, Purpose: "engineering_rehearsal", TargetEnvironment: "development", StartsAt: now.Add(-time.Minute), EndsAt: now.Add(24 * time.Hour), Capabilities: []PilotCapability{{Code: "frontdesk", Status: "partial", RequirementStatus: "partial", RequirementIDs: []string{"FR-FO-01"}, AcceptanceCriteria: "Synthetic booking/checkin scope only", Reason: "Synthetic partial scope, no admission", RequiredIntegrations: []string{}}}, SOPDocumentIDs: []string{}, SupportContact: "SYN_LOCAL_HELPDESK", RollbackPlan: "Synthetic stop new sessions and reconcile immutable source receipts"}
	}
	makeSOP := func() string {
		id, stream := pID(), pID()
		must(db.Exec("INSERT INTO governance.document_streams(id,facility_id,type,code)VALUES(?,?,'sop',?)", stream, facility, "SYN_"+id).Error)
		must(db.Create(&Document{ID: id, StreamID: stream, FacilityID: facility, Type: "sop", Code: "SYN_" + id, Title: "Synthetic Pilot SOP", Body: "Synthetic approved procedure", ContentType: "text/plain", Revision: 1, Version: 1, Status: "active", EffectiveAt: now, CreatedBy: makerID, LastEditedBy: makerID, SubmittedBy: &makerID, ReviewedBy: &checkerID, ReviewedAt: &now, PublishedAt: &now, ContentHash: strings.Repeat("c", 64), CreatedAt: now, UpdatedAt: now}).Error)
		return id
	}
	sopID := makeSOP()
	create := func(in PilotReleaseInput) PilotRelease {
		t.Helper()
		v := obj(call("POST", base, in, maker), 201)
		var item PilotRelease
		must(json.Unmarshal(pJSON(v["item"]), &item))
		return item
	}
	view := func(id string) PilotDetail {
		t.Helper()
		v := obj(call("GET", base+"/"+id, nil, maker), 200)
		var d PilotDetail
		must(json.Unmarshal(pJSON(v), &d))
		return d
	}
	transition := func(id, name string, in any, a *session, status int) map[string]any {
		return obj(call("POST", base+"/"+id+"/"+name, in, a), status)
	}
	decodeRelease := func(v map[string]any, key string) PilotRelease {
		var r PilotRelease
		must(json.Unmarshal(pJSON(v[key]), &r))
		return r
	}
	submit := func(v PilotRelease) PilotRelease {
		t.Helper()
		return decodeRelease(transition(v.ID, "submit", action(v.Version), maker, 201), "item")
	}
	addEvidence := func(v PilotRelease, gate, origin string) (PilotRelease, PilotEvidence) {
		t.Helper()
		in := PilotEvidenceInput{PilotAction: action(v.Version), GateCode: gate, Origin: origin, Reference: "SYN_SOURCE_" + gate, ContentSHA256: strings.Repeat("a", 64), Summary: "Synthetic operator evidence without external success", ObservedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour)}
		data := transition(v.ID, "evidence", in, maker, 201)
		var item PilotEvidence
		must(json.Unmarshal(pJSON(data["item"]), &item))
		return decodeRelease(data, "release"), item
	}
	review := func(v PilotRelease, evidence PilotEvidence) PilotRelease {
		t.Helper()
		data := transition(v.ID, "evidence/"+evidence.ID+"/review", PilotEvidenceReviewInput{PilotAction: action(v.Version), Outcome: "accepted"}, checker, 201)
		return decodeRelease(data, "release")
	}

	t.Run("scope constraints current refs authorization and bounded pagination", func(t *testing.T) {
		in := input()
		in.Capabilities[0].Status = "partial"
		in.Capabilities[0].RequirementStatus = "met"
		obj(call("POST", base, in, maker), 422)
		in = input()
		in.Purpose = "engineering_rehearsal"
		in.TargetEnvironment = "production"
		obj(call("POST", base, in, maker), 422)
		in = input()
		in.UnitID = pID()
		obj(call("POST", base, in, maker), 409)
		in = input()
		in.Capabilities = []PilotCapability{{Code: "bpjs_jkn", Status: "enabled", RequirementStatus: "met", RequirementIDs: []string{"FR-REV-01"}, Reason: "Synthetic live JKN scope", AcceptanceCriteria: "Synthetic JKN eligibility proof", RequiredIntegrations: []string{}}}
		obj(call("POST", base, in, maker), 422)
		obj(call("GET", base+"?limit=101", nil, maker), 422)
		obj(call("GET", base, nil, nil), 401)
	})
	t.Run("scope revision invalidates evidence and independent review is immutable", func(t *testing.T) {
		in := input()
		in.SOPDocumentIDs = []string{sopID}
		v := create(in)
		if view(v.ID).Readiness.Ready {
			t.Fatal("new pilot falsely ready")
		}
		v, evidence := addEvidence(v, "e2e", "engineering")
		transition(v.ID, "evidence/"+evidence.ID+"/review", PilotEvidenceReviewInput{PilotAction: action(v.Version), Outcome: "accepted"}, maker, 403)
		v = review(v, evidence)
		in.PilotAction = action(v.Version)
		in.Name = "Synthetic scope revision invalidates previous proof"
		v = decodeRelease(obj(call("PATCH", base+"/"+v.ID, in, maker), 201), "item")
		d := view(v.ID)
		for _, g := range d.Readiness.Gates {
			if g.Code == "e2e" && g.Status != "missing" {
				t.Fatal("old scope evidence satisfied new scope")
			}
		}
		if e := db.Model(&PilotEvidence{}).Where("id=?", evidence.ID).Update("summary", "tampered").Error; e == nil {
			t.Fatal("runtime mutated evidence")
		}
		v = submit(v)
		in.PilotAction = action(v.Version)
		obj(call("PATCH", base+"/"+v.ID, in, maker), 409)
		if e := db.Model(&PilotRelease{}).Where("id=?", v.ID).Updates(map[string]any{"name": "tampered submitted scope", "version": v.Version + 1}).Error; e == nil {
			t.Fatal("SQL mutated submitted scope")
		}
		obj(call("GET", base+"/"+v.ID, nil, foreign), 404)
	})
	t.Run("missing gates record no go without claiming RS authorization and revision starts clean", func(t *testing.T) {
		in := input()
		in.SOPDocumentIDs = []string{sopID}
		in.Purpose = "operational_pilot"
		in.TargetEnvironment = "production"
		v := submit(create(in))
		transition(v.ID, "decisions", PilotDecisionInput{PilotAction: action(v.Version), Outcome: "go", Acknowledgement: "rs_operational_authorization_recorded"}, checker, 409)
		v = decodeRelease(transition(v.ID, "decisions", PilotDecisionInput{PilotAction: action(v.Version), Outcome: "no_go", Acknowledgement: "no_go_review_only"}, checker, 201), "release")
		d := view(v.ID)
		if d.Decision == nil || d.Decision.Acknowledgement != "no_go_review_only" || d.Readiness.Ready {
			t.Fatal("NO-GO became operational acceptance")
		}
		revision := decodeRelease(transition(v.ID, "revisions", action(v.Version), maker, 201), "item")
		r := view(revision.ID)
		if r.Item.ParentID == nil || *r.Item.ParentID != v.ID || r.Item.Revision != 2 || r.Item.Status != "draft" || len(r.Evidence) != 0 || r.Decision != nil {
			t.Fatal("revision copied accepted proof or lost lineage")
		}
	})
	t.Run("reviewed engineering evidence only permits rehearsal and closed manifest preserves snapshot", func(t *testing.T) {
		in := input()
		in.SOPDocumentIDs = []string{sopID}
		v := create(in)
		for _, g := range pilotGates {
			var evidence PilotEvidence
			v, evidence = addEvidence(v, g.Code, "engineering")
			v = review(v, evidence)
		}
		if d := view(v.ID); !d.Readiness.Ready || d.Readiness.Result != "ready_for_rehearsal" {
			t.Fatal("complete rehearsal did not become ready", d.Readiness)
		}
		v = submit(v)
		transition(v.ID, "decisions", PilotDecisionInput{PilotAction: action(v.Version), Outcome: "go", Acknowledgement: "engineering_rehearsal_only"}, maker, 403)
		decisionBody := PilotDecisionInput{PilotAction: action(v.Version), Outcome: "go", Acknowledgement: "engineering_rehearsal_only"}
		result := transition(v.ID, "decisions", decisionBody, checker, 201)
		v = decodeRelease(result, "release")
		d := view(v.ID)
		if d.Decision == nil || d.Decision.Outcome != "go" || d.Decision.Acknowledgement != "engineering_rehearsal_only" {
			t.Fatal("missing immutable rehearsal decision")
		}
		before := obj(call("GET", base+"/"+v.ID+"/manifest", nil, maker), 200)
		probeDown.Store(true)
		defer probeDown.Store(false)
		after := obj(call("GET", base+"/"+v.ID+"/manifest", nil, maker), 200)
		if !reflect.DeepEqual(before["snapshot"], after["snapshot"]) || before["snapshot_hash"] != after["snapshot_hash"] || after["current_readiness"].(map[string]any)["ready"] != false {
			t.Fatal("runtime staleness rewrote historical GO snapshot")
		}
		transition(v.ID, "decisions", decisionBody, checker, 201)
		if e := db.Model(&PilotDecision{}).Where("id=?", d.Decision.ID).Update("outcome", "no_go").Error; e == nil {
			t.Fatal("runtime changed decision")
		}
		if e := db.Delete(&PilotDecision{}, "id=?", d.Decision.ID).Error; e == nil {
			t.Fatal("runtime deleted decision")
		}
	})
	t.Run("low severity stock money issue blocks until independently resolved", func(t *testing.T) {
		in := input()
		in.SOPDocumentIDs = []string{sopID}
		v := create(in)
		data := transition(v.ID, "issues", PilotIssueInput{PilotAction: action(v.Version), Title: "Synthetic source mismatch", Severity: "low", RiskClass: "stock_money", Description: "Synthetic inventory and billing reconciliation mismatch"}, maker, 201)
		v = decodeRelease(data, "release")
		iid := data["item"].(map[string]any)["id"].(string)
		d := view(v.ID)
		found := false
		for _, b := range d.Readiness.Blockers {
			if strings.Contains(b, iid) {
				found = true
			}
		}
		if !found {
			t.Fatal("critical issue hidden by severity")
		}
		transition(v.ID, "issues/"+iid+"/resolve", action(v.Version), maker, 403)
		v = decodeRelease(transition(v.ID, "issues/"+iid+"/resolve", action(v.Version), checker, 201), "release")
		if view(v.ID).Issues[0].Resolution == nil {
			t.Fatal("missing immutable resolution")
		}
	})
	t.Run("concurrent idempotency exact replay hash conflict and inactive actor guard", func(t *testing.T) {
		in := input()
		in.SOPDocumentIDs = []string{sopID}
		var wg sync.WaitGroup
		responses := make(chan *httptest.ResponseRecorder, 4)
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); responses <- call("POST", base, in, maker) }()
		}
		wg.Wait()
		close(responses)
		id := ""
		for w := range responses {
			v := obj(w, 201)
			current := v["item"].(map[string]any)["id"].(string)
			if id != "" && current != id {
				t.Fatal("concurrent replay created second release")
			}
			id = current
		}
		var count int64
		must(db.Model(&PilotRelease{}).Where("facility_id=? AND code=?", facility, in.Code).Count(&count).Error)
		if count != 1 {
			t.Fatal("duplicate pilot release")
		}
		changed := in
		changed.Name = "Different payload same request key"
		obj(call("POST", base, changed, maker), 409)
		// Service-level replay also rechecks current account authority independently
		// of HTTP middleware; caller cannot reuse an old principal after disable.
		must(db.Exec("UPDATE iam.users SET active=false WHERE id=?", makerID).Error)
		_, e := s.mutate(context.Background(), identityapi.Principal{ID: makerID, FacilityID: facility, Role: "admin"}, "create", in.PilotAction, in, "test", func(*gorm.DB) (any, error) { return nil, errors.New("must not execute") })
		if e == nil {
			t.Fatal("inactive actor replayed pilot mutation")
		}
		must(db.Exec("UPDATE iam.users SET active=true WHERE id=?", makerID).Error)
	})
	t.Run("caller transaction rollback leaves no request business history or event", func(t *testing.T) {
		a := action(0)
		releaseID := pID()
		_, e := s.mutate(context.Background(), identityapi.Principal{ID: makerID, FacilityID: facility, Role: "admin"}, "rollback", a, map[string]string{"id": releaseID}, "test", func(tx *gorm.DB) (any, error) {
			in := input()
			v, e := s.validateScope(context.Background(), tx, facility, in)
			if e != nil {
				return nil, e
			}
			v.ID = releaseID
			v.LineageID = releaseID
			v.FacilityID = facility
			v.Status = "draft"
			v.Version = 1
			v.Revision = 1
			v.CreatedBy = makerID
			v.LastEditedBy = makerID
			v.CreatedAt = now
			v.UpdatedAt = now
			if e = tx.Create(&v).Error; e != nil {
				return nil, e
			}
			if e = s.event(context.Background(), tx, identityapi.Principal{ID: makerID, FacilityID: facility, Role: "admin"}, v, "created", a, "test"); e != nil {
				return nil, e
			}
			return nil, errors.New("synthetic caller failure after audit/outbox")
		})
		if e == nil {
			t.Fatal("missing injected failure")
		}
		for _, table := range []string{"governance.pilot_releases", "governance.pilot_history"} {
			var count int64
			column := "release_id"
			if strings.HasSuffix(table, "releases") {
				column = "id"
			}
			must(db.Table(table).Where(fmt.Sprintf("%s=?", column), releaseID).Count(&count).Error)
			if count != 0 {
				t.Fatal("caller rollback left business/history row", table)
			}
		}
		var count int64
		must(db.Table("platform.outbox_events").Where("facility_id=? AND source_key LIKE ?", facility, releaseID+":%").Count(&count).Error)
		if count != 0 {
			t.Fatal("caller rollback left event")
		}
		must(db.Model(&pilotRequest{}).Where("facility_id=? AND idempotency_key=?", facility, a.IdempotencyKey).Count(&count).Error)
		if count != 0 {
			t.Fatal("caller rollback left replay receipt")
		}
	})
}
