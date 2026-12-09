package satusehat

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testFacility = "12345678-1234-4678-9234-1234567890ab"
	testNIK      = "9271060312000001"
	testIHS      = "P02478375538"
	testAuth     = `{"access_token":"sample-token","token_type":"BearerToken","expires_in":"3599"}`
	testPatient  = `{"resourceType":"Patient","active":true,"id":"P02478375538","identifier":[{"system":"https://fhir.kemkes.go.id/id/nik","value":"9271060312000001","use":"official"},{"system":"https://fhir.kemkes.go.id/id/ihs-number","value":"P02478375538","use":"official"}]}`
)

func singleBundle(resource string) string {
	return `{"resourceType":"Bundle","type":"searchset","total":1,"entry":[{"resource":` + resource + `}]}`
}

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	t.Setenv("SATUSEHAT_MODE", "sandbox")
	t.Setenv("SATUSEHAT_SANDBOX_FACILITY_ID", testFacility)
	t.Setenv("SATUSEHAT_SANDBOX_CLIENT_ID", "test-id")
	t.Setenv("SATUSEHAT_SANDBOX_CLIENT_SECRET", "test-secret")
	c, err := NewFromEnv("test")
	if err != nil {
		t.Fatal(err)
	}
	if c.origin != sandboxOrigin {
		t.Fatal("unexpected production constructor origin")
	}
	s := httptest.NewTLSServer(handler)
	t.Cleanup(s.Close)
	// Only package tests may replace the pinned endpoint and CA.
	c.origin = s.URL
	c.http.Transport = s.Client().Transport
	return c
}

func TestModesAndFacility(t *testing.T) {
	for _, tc := range []struct {
		env, mode, facility, id, secret string
		wantMode                        string
	}{
		{"production", "", "", "", "", "disabled"},
		{"development", "production", testFacility, "id", "secret", ""},
		{"production", "sandbox", testFacility, "id", "secret", ""},
		{"staging", "sandbox", testFacility, "id", "secret", ""},
		{"development", "sandbox", "", "id", "secret", ""},
		{"development", "sandbox", "00000000-0000-0000-0000-000000000000", "id", "secret", ""},
		{"development", "sandbox", testFacility, "", "secret", ""},
		{"development", "sandbox", testFacility, "id", "", ""},
		{"development", "sandbox", strings.ToUpper(testFacility), "id", "secret", "sandbox"},
	} {
		t.Setenv("SATUSEHAT_MODE", tc.mode)
		t.Setenv("SATUSEHAT_SANDBOX_FACILITY_ID", tc.facility)
		t.Setenv("SATUSEHAT_SANDBOX_CLIENT_ID", tc.id)
		t.Setenv("SATUSEHAT_SANDBOX_CLIENT_SECRET", tc.secret)
		c, err := NewFromEnv(tc.env)
		if tc.wantMode == "" {
			if err == nil {
				t.Fatal("unsupported configuration accepted")
			}
			continue
		}
		if err != nil || c.ModeForFacility(testFacility) != tc.wantMode || c.ModeForFacility("") != "disabled" {
			t.Errorf("unexpected mode for %s/%s", tc.env, tc.mode)
		}
	}
}

func TestLookupProtocolAndTokenReuse(t *testing.T) {
	var authCalls, patientCalls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case tokenPath:
			authCalls.Add(1)
			if r.Method != "POST" || r.URL.RawQuery != "grant_type=client_credentials" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.PostFormValue("client_id") != "test-id" || r.PostFormValue("client_secret") != "test-secret" {
				t.Error("wrong OAuth request")
			}
			fmt.Fprint(w, testAuth)
		case patientPath:
			patientCalls.Add(1)
			if r.Method != "GET" || len(r.URL.Query()) != 1 || r.URL.Query().Get("identifier") != nikSystem+"|"+testNIK || r.Header.Get("Authorization") != "Bearer sample-token" {
				t.Error("wrong Patient search request")
			}
			fmt.Fprint(w, singleBundle(testPatient))
		default:
			t.Error("unexpected request")
		}
	})
	other := "ffffffff-0000-4000-b000-000000000000"
	if status, id, err := c.LookupNIK(t.Context(), other, testNIK); err == nil || id != "" || status != "" {
		t.Fatal("unrelated facility permitted")
	}
	for _, nik := range []string{"", "0000000000000000", testNIK + "0", " " + testNIK} {
		if status, id, err := c.LookupNIK(t.Context(), testFacility, nik); status != "sandbox_patient_only" || id != "" || err != nil {
			t.Fatal("non-fixture NIK permitted")
		}
	}
	if authCalls.Load() != 0 || patientCalls.Load() != 0 {
		t.Fatal("outbound call before authorization/fixture validation")
	}
	var group sync.WaitGroup
	for range 6 {
		group.Go(func() {
			status, id, err := c.LookupNIK(t.Context(), testFacility, testNIK)
			if status != "matched" || id != testIHS || err != nil {
				t.Error("valid match not returned")
			}
		})
	}
	group.Wait()
	if authCalls.Load() != 1 || patientCalls.Load() != 6 {
		t.Fatal("concurrent token cache or patient lookup failed")
	}
}

func TestResultsAndErrors(t *testing.T) {
	valid := singleBundle(testPatient)
	empty := `{"resourceType":"Bundle","type":"searchset","total":0}`
	for _, tc := range []struct {
		name, body string
		code       int
		status     string
	}{
		{"empty", empty, 200, "not_found"},
		{"total without entries", strings.Replace(empty, `"total":0`, `"total":1`, 1), 200, "needs_review"},
		{"multiple", strings.Replace(valid, `"total":1`, `"total":2`, 1), 200, "needs_review"},
		{"foreign next page", strings.Replace(valid, `"type"`, `"link":[{"relation":"next","url":"https://unsupported.invalid/Patient"}],"type"`, 1), 200, "needs_review"},
		{"previous page", strings.Replace(empty, `"type"`, `"link":[{"relation":"previous"}],"type"`, 1), 200, "needs_review"},
		{"different NIK", strings.Replace(valid, testNIK, "9999999999999999", 1), 200, "needs_review"},
		{"redacted NIK", strings.Replace(valid, testNIK, "################", 1), 200, "needs_review"},
		{"missing IHS", strings.Replace(valid, ihsSystem, nikSystem+"-other", 1), 200, "needs_review"},
		{"old NIK", strings.Replace(valid, `"official"`, `"old"`, 1), 200, "needs_review"},
		{"conflicting NIK", strings.Replace(valid, `"identifier":[`, `"identifier":[{"system":"https://fhir.kemkes.go.id/id/nik","value":"conflict"},`, 1), 200, "needs_review"},
		{"other resource", strings.Replace(valid, `"Patient"`, `"Practitioner"`, 1), 200, "needs_review"},
		{"inactive", strings.Replace(valid, `"active":true`, `"active":false`, 1), 200, "needs_review"},
		{"wrong IHS", strings.Replace(valid, testIHS, "P00000000000", 1), 200, "needs_review"},
		{"include instead of match", strings.Replace(valid, `"entry":[{`, `"entry":[{"search":{"mode":"include"},`, 1), 200, "needs_review"},
		{"invalid JSON", valid + "x", 200, ""},
		{"missing total", strings.Replace(empty, `,"total":0`, "", 1), 200, ""},
		{"non searchset", `{"resourceType":"OperationOutcome"}`, 200, ""},
		{"limit", strings.Repeat(" ", 1<<20) + valid, 200, ""},
		{"throttling", "sensitive fields echo " + testNIK, 429, ""},
		{"bad gateway", "partner error", 502, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tokenPath {
					fmt.Fprint(w, testAuth)
					return
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			})
			status, id, err := c.LookupNIK(t.Context(), testFacility, testNIK)
			if status != tc.status || id != "" || (tc.status == "" && err != errUnavailable) || (tc.status != "" && err != nil) {
				t.Fatal("wrong outcome or unsafe external error")
			}
		})
	}
}

func TestRedirectAndTokenRejection(t *testing.T) {
	var outbound, authCalls, search atomic.Int32
	sink := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { outbound.Add(1) }))
	defer sink.Close()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			if authCalls.Add(1) == 1 {
				http.Redirect(w, r, sink.URL, 307)
				return
			}
			fmt.Fprint(w, testAuth)
			return
		}
		switch search.Add(1) {
		case 1:
			w.WriteHeader(401)
		case 2:
			http.Redirect(w, r, sink.URL, 307)
		default:
			fmt.Fprint(w, singleBundle(testPatient))
		}
	})
	for range 3 {
		if _, _, err := c.LookupNIK(t.Context(), testFacility, testNIK); err != errUnavailable {
			t.Fatal("unsafe failure or redirect")
		}
	}
	if status, _, _ := c.LookupNIK(t.Context(), testFacility, testNIK); status != "matched" {
		t.Fatal("recovery unsuccessful")
	}
	if outbound.Load() != 0 || authCalls.Load() != 3 {
		t.Fatal("redirect followed or token reused after 401")
	}
}

func TestCancellationDuringTokenRefresh(t *testing.T) {
	begin := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		close(begin)
		<-release
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, _, err := c.LookupNIK(ctx, testFacility, testNIK); done <- err }()
	select {
	case <-begin:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("token request did not start")
	}
	other, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if _, _, err := c.LookupNIK(other, testFacility, testNIK); err != errUnavailable {
		t.Fatal("cancelled waiter accepted")
	}
	cancel()
	select {
	case err := <-done:
		if err != errUnavailable {
			t.Fatal("unsanitized request error")
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation ignored")
	}
}
