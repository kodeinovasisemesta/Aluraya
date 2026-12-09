package mpi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
)

// Scripted partner for the database/HTTP lifecycle. The adapter has separate
// tests for the actual OAuth and FHIR wire formats.
type sandboxPatientDirectory struct {
	facility string
	find     func(context.Context, string) (string, string, error)
	calls    atomic.Int32
}

func (d *sandboxPatientDirectory) ModeForFacility(id string) string {
	if id == d.facility {
		return "sandbox"
	}
	return "disabled"
}
func (d *sandboxPatientDirectory) LookupNIK(ctx context.Context, facility, nik string) (string, string, error) {
	d.calls.Add(1)
	if facility != d.facility {
		return "", "", errors.New("unexpected facility")
	}
	return d.find(ctx, nik)
}

func testIHSSandbox(t *testing.T, svc *Service, facility string, request func(actor, method, route string, body any) *httptest.ResponseRecorder) {
	const operator = "operator"
	const demoNIK = "9271060312000001"
	const partnerID = "P02478375538"
	decode := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		var data map[string]any
		if w.Code != status || json.Unmarshal(w.Body.Bytes(), &data) != nil {
			t.Fatalf("expected HTTP %d, received %d (%s)", status, w.Code, w.Body.String())
		}
		return data
	}
	patient := func(niks ...string) string {
		t.Helper()
		identifiers := []IdentifierInput{}
		for _, nik := range niks {
			identifiers = append(identifiers, IdentifierInput{System: "nik", Value: nik})
		}
		p := decode(request(operator, "POST", "/patients", PatientInput{Name: "Synthetic IHS patient", Sex: "unknown", Identifiers: identifiers}), 201)
		return "/patients/" + p["patient"].(map[string]any)["id"].(string)
	}
	check := func(w *httptest.ResponseRecorder, want string) map[string]any {
		t.Helper()
		s := decode(w, 200)
		if got := s["status"]; got != want {
			t.Fatalf("expected IHS status %s, got %v", want, got)
		}
		if want != "matched" && s["ihs_id"] != nil {
			t.Fatal("unverified response includes partner ID")
		}
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("missing no-store")
		}
		return s
	}
	read := func(path string) *httptest.ResponseRecorder { return request(operator, "GET", path+"/ihs", nil) }
	command := func(state map[string]any) map[string]any {
		return map[string]any{"patient_version": state["patient_version"], "revision": state["revision"]}
	}
	lookup := func(path string, state map[string]any) *httptest.ResponseRecorder {
		return request(operator, "POST", path+"/ihs", command(state))
	}
	expectPublicationSubject := func(path, wantIHS string, wantVersion int64) {
		t.Helper()
		err := svc.db.Transaction(func(tx *gorm.DB) error {
			got, version, err := svc.CurrentSandboxIHS(t.Context(), tx, facility, strings.TrimPrefix(path, "/patients/"))
			if err == nil && (got != wantIHS || version != wantVersion) {
				t.Errorf("unexpected sandbox publication subject at patient version %d", version)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	first := patient(demoNIK)
	if _, _, err := svc.CurrentSandboxIHS(t.Context(), svc.db, facility, strings.TrimPrefix(first, "/patients/")); err == nil {
		t.Fatal("publication subject read outside a transaction")
	}
	expectPublicationSubject(first, "", 1)
	initial := decode(read(first), 200)
	if initial["mode"] != "disabled" || initial["can_lookup"] != false {
		t.Fatal("lookup must be opt-in")
	}

	began, proceed := make(chan struct{}), make(chan struct{})
	dir := &sandboxPatientDirectory{facility: facility}
	dir.find = func(ctx context.Context, nik string) (string, string, error) {
		if nik != demoNIK {
			return "", "", errors.New("unexpected patient")
		}
		close(began)
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-proceed:
			return "matched", partnerID, nil
		case <-time.After(8 * time.Second):
			return "", "", errors.New("lookup blocked")
		}
	}
	svc.SetIHSProvider(dir)
	state := check(read(first), "unchecked")
	decode(request("clinician", "GET", first+"/ihs", nil), 403)
	decode(request("clinician", "POST", first+"/ihs", command(state)), 403)
	decode(request("foreign", "GET", first+"/ihs", nil), 404)
	decode(request("foreign", "POST", first+"/ihs", command(state)), 404)
	check(read(patient()), "no_nik")
	outOfScope := patient("1234567890123456")
	decode(lookup(outOfScope, check(read(outOfScope), "sandbox_only")), 409)
	ambiguous := patient("9104223107000004", "9104224606000005")
	decode(lookup(ambiguous, check(read(ambiguous), "multiple_nik")), 409)
	if dir.calls.Load() != 0 {
		t.Fatal("local reads contacted the partner")
	}

	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- lookup(first, state) }()
	select {
	case <-began:
	case <-time.After(3 * time.Second):
		t.Fatal("lookup never reached provider")
	}
	defer func() {
		select {
		case <-proceed:
		default:
			close(proceed)
		}
	}()
	check(read(first), "in_progress")
	decode(lookup(first, state), 409)
	close(proceed)
	matched := check(<-result, "matched")
	if matched["ihs_id"] != partnerID || matched["checked_at"] == nil || dir.calls.Load() != 1 {
		t.Fatal("expected one recorded partner match")
	}
	if check(read(first), "matched")["ihs_id"] != partnerID {
		t.Fatal("match not persisted")
	}

	expectPublicationSubject(first, partnerID, 1)
	svc.SetIHSProvider(nil)
	expectPublicationSubject(first, "", 1)
	svc.SetIHSProvider(dir)

	other := patient("9204014804000002")
	dir.find = func(context.Context, string) (string, string, error) { return "matched", partnerID, nil }
	check(lookup(other, check(read(other), "unchecked")), "needs_review")
	expectPublicationSubject(other, "", 1)
	if check(read(first), "matched")["ihs_id"] != partnerID {
		t.Fatal("collision displaced the original owner")
	}

	proposed := decode(request(operator, "POST", first+"/corrections", map[string]any{
		"version": 1, "reason": "Synthetic demographic review", "verification_source": "document_seen",
		"patch": map[string]any{"name": "Synthetic IHS corrected"},
	}), 201)["correction"].(map[string]any)
	decode(request("reviewer", "POST", "/corrections/"+proposed["id"].(string)+"/approve", map[string]any{"version": 1}), 200)
	check(read(first), "stale")
	expectPublicationSubject(first, "", 2)
	decode(lookup(first, matched), 409)

	third := patient("9104224509000003")
	dir.find = func(context.Context, string) (string, string, error) {
		return "", "", errors.New("synthetic partner detail that must be private")
	}
	w := lookup(third, check(read(third), "unchecked"))
	unavailable := check(w, "unavailable")
	if strings.Contains(w.Body.String(), "synthetic partner detail") {
		t.Fatal("upstream error leaked")
	}
	dir.find = func(context.Context, string) (string, string, error) { return "not_found", "", nil }
	check(lookup(third, unavailable), "not_found")

	// While the partner has a request in flight, a normal MPI correction must
	// still be able to commit, and the superseded result must never be bound.
	fourth := patient("9104025209000006")
	waiting, release := make(chan struct{}), make(chan struct{})
	dir.find = func(ctx context.Context, nik string) (string, string, error) {
		close(waiting)
		select {
		case <-release:
			return "matched", "P02280547535", nil
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-time.After(8 * time.Second):
			return "", "", errors.New("IHS lookup timeout")
		}
	}
	old := check(read(fourth), "unchecked")
	go func() { result <- lookup(fourth, old) }()
	select {
	case <-waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("second lookup did not start")
	}
	correction := decode(request(operator, "POST", fourth+"/corrections", map[string]any{
		"version": 1, "reason": "Synthetic correction during sandbox lookup", "verification_source": "document_seen",
		"patch": map[string]any{"name": "Synthetic patient under review"},
	}), 201)["correction"].(map[string]any)
	decode(request("reviewer", "POST", "/corrections/"+correction["id"].(string)+"/approve", map[string]any{"version": 1}), 200)
	close(release)
	decode(<-result, 409)
	check(read(fourth), "stale")

	// The original binding remains an auditable reservation after a merge.
	// Reading an alias never grants the canonical patient the same IHS.
	target := patient()
	merge := decode(request(operator, "POST", "/merges", map[string]any{
		"source_id": strings.TrimPrefix(first, "/patients/"), "source_version": 2,
		"target_id": strings.TrimPrefix(target, "/patients/"), "target_version": 1,
		"reason": "Synthetic duplicate identities reviewed", "evidence": "Separate synthetic evidence for merge review",
	}), 201)["item"].(map[string]any)
	decode(request("reviewer", "POST", "/merges/"+merge["id"].(string)+"/approve", map[string]any{"version": 1, "decision_note": "Independently reviewed synthetic record pair"}), 200)
	decode(lookup(first, check(read(first), "merged")), 409)
	check(read(target), "no_nik")
	expectPublicationSubject(first, "", 3)

	var leaked int64
	err := svc.db.Table("audit.events").Where("facility_id=? AND action LIKE 'mpi.ihs.%' AND (details::text LIKE ? OR details::text LIKE ?)", facility, "%"+demoNIK+"%", "%"+partnerID+"%").Count(&leaked).Error
	if err != nil || leaked != 0 {
		t.Fatal("unexpected sandbox identifier in audit details")
	}

}
