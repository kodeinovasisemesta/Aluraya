package satusehat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestEncounterPaginationFollowsCompleteScopedResults(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		firstMatch, secondMatch bool
		want                    string
	}{
		{"found on second", false, true, "accepted"},
		{"found on first", true, false, "accepted"},
		{"second duplicate", true, true, "needs_review"},
		{"absent from both", false, false, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var snapshot EncounterInput
			var calls atomic.Int32
			c, source := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				q := r.URL.Query()
				next := q.Get("cursor") == "opaque_A=="
				if r.Method != http.MethodGet || q.Get("subject") != testIHS {
					t.Error("unexpected paging request")
				}
				visit := snapshot.arrived()
				visit.ID = remoteID
				if next {
					visit.ID = locationID
				}
				if (!next && !tc.firstMatch) || (next && !tc.secondMatch) {
					visit.Identifier[0].Value = staffID
				}
				bundle := map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 2, "entry": []any{map[string]any{"resource": visit}}}
				if next {
					bundle["link"] = []any{map[string]any{"relation": "previous", "url": "https://invalid.example/not-followed"}}
				} else {
					nextQuery := url.Values{"subject": {testIHS}, "cursor": {"opaque_A=="}, "_count": {"1"}}
					bundle["link"] = []any{map[string]any{"relation": "next", "url": "https://" + r.Host + encounterPath + "?" + nextQuery.Encode()}}
				}
				_ = json.NewEncoder(w).Encode(bundle)
			})
			snapshot = source
			out := c.ReconcileEncounter(t.Context(), testFacility, source)
			want := EncounterOutcome{Status: tc.want}
			if tc.want == "accepted" {
				want.ExternalID = remoteID
				if tc.secondMatch {
					want.ExternalID = locationID
				}
			}
			if out != want || calls.Load() != 2 {
				t.Fatalf("result %+v requests %d", out, calls.Load())
			}
		})
	}
}

func TestEncounterRejectsUnsafePagingTargetBeforeSecondRequest(t *testing.T) {
	var strayCalls atomic.Int32
	unrelated := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { strayCalls.Add(1) }))
	t.Cleanup(unrelated.Close)
	query := "?subject=" + testIHS + "&page=2"
	for _, tc := range []struct {
		name string
		next func(string) string
	}{
		{"different origin", func(string) string { return unrelated.URL + encounterPath + query }},
		{"downgrade", func(host string) string { return "http://" + host + encounterPath + query }},
		{"path switched", func(host string) string { return "https://" + host + "/fhir-r4/v1/Patient" + query }},
		{"different subject", func(string) string { return "?subject=P00000000001&page=2" }},
		{"duplicate subject", func(string) string { return query + "&subject=" + testIHS }},
		{"changed scope", func(string) string { return query + "&_include=*" }},
		{"conflicting page parameters", func(string) string { return query + "&cursor=another" }},
		{"duplicate cursor", func(string) string { return query + "&page=3" }},
		{"URL credentials", func(host string) string { return "https://untrusted@" + host + encounterPath + query }},
		{"fragment", func(string) string { return query + "#more" }},
		{"missing subject", func(string) string { return "?page=2" }},
		{"empty next", func(string) string { return "" }},
		{"bad escaping", func(string) string { return query + "%XX" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			var source EncounterInput
			client, in := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				visit := source.arrived()
				visit.ID = remoteID
				bundle := map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 2, "entry": []any{map[string]any{"resource": visit}},
					"link": []any{map[string]any{"relation": "next", "url": tc.next(r.Host)}}}
				_ = json.NewEncoder(w).Encode(bundle)
			})
			source = in
			if out := client.ReconcileEncounter(t.Context(), testFacility, in); out != (EncounterOutcome{Status: "needs_review"}) || calls.Load() != 1 || strayCalls.Load() != 0 {
				t.Fatalf("invalid page followed or accepted: %+v, local calls %d", out, calls.Load())
			}
		})
	}
}

func TestEncounterPaginationLimits(t *testing.T) {
	for _, tc := range []struct {
		name            string
		total, requests int
	}{
		{"same link loop", 3, 2}, {"overlapping resources", 3, 2}, {"changed total", 3, 2},
		{"premature end", 3, 1}, {"too many pages", maxEncounterPages + 1, maxEncounterPages},
		{"too many resources", maxEncounterResults + 1, 1}, {"too many bytes in page", 2, 1},
		{"aggregate bytes", 7, 6}, {"two next links", 2, 1}, {"malformed second", 2, 2},
		{"redirect on second", 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			var source EncounterInput
			client, in := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) {
				n := int(calls.Add(1))
				if r.Method != http.MethodGet || n > 1 && r.URL.Query().Get("page") != strconv.Itoa(n) {
					t.Error("unexpected page")
				}
				visit := source.arrived()
				visit.ID = fmt.Sprintf("00000000-0011-4011-b222-%012d", n)
				if n > 1 {
					visit.Identifier[0].Value = visit.ID
				}
				if tc.name == "overlapping resources" {
					visit.ID = remoteID
				}
				total := tc.total
				if tc.name == "changed total" && n == 2 {
					total++
				}
				bundle := map[string]any{"resourceType": "Bundle", "type": "searchset", "total": total, "entry": []any{map[string]any{"resource": visit}}}
				if tc.name == "too many bytes in page" {
					bundle["extra"] = strings.Repeat("a", maxEncounterPageBytes)
				}
				if tc.name == "aggregate bytes" {
					bundle["extra"] = strings.Repeat("a", 800<<10)
				}
				pageNo := n + 1
				if tc.name == "same link loop" {
					pageNo = 2
				}
				if n < total && tc.name != "premature end" {
					link := map[string]any{"relation": "next", "url": "?subject=" + testIHS + "&page=" + strconv.Itoa(pageNo)}
					links := []any{link}
					if tc.name == "two next links" {
						links = append(links, link)
					}
					bundle["link"] = links
				}
				if n == 2 && tc.name == "malformed second" {
					fmt.Fprint(w, "{")
					return
				}
				if n == 2 && tc.name == "redirect on second" {
					http.Redirect(w, r, "https://invalid.example/test", 302)
					return
				}
				_ = json.NewEncoder(w).Encode(bundle)
			})
			source = in
			if out := client.ReconcileEncounter(t.Context(), testFacility, in); out != (EncounterOutcome{Status: "needs_review"}) || int(calls.Load()) != tc.requests {
				t.Fatalf("result %+v, requests %d (want %d)", out, calls.Load(), tc.requests)
			}
		})
	}
}
