package mpi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMPIRecentPagination(t *testing.T) {
	for _, tc := range []struct {
		raw           string
		limit, offset int
	}{
		{"", 10, 0},
		{"limit=1", 1, 0},
		{"offset=10", 10, 10},
		{"offset=0&limit=10", 10, 0},
		{"limit=20&offset=100000", 20, 100000},
	} {
		limit, offset, err := recentPagination(tc.raw)
		if err != nil || limit != tc.limit || offset != tc.offset {
			t.Errorf("unexpected pagination for %q: %d, %d, %v", tc.raw, limit, offset, err)
		}
	}
	for _, raw := range []string{
		"limit=0", "limit=-1", "limit=21", "limit=1.5", "limit=", "limit=2&limit=3",
		"offset=", "offset=-1", "offset=100001", "offset=1&offset=1", "offset=21474836480",
		"name=test", "facility_id=another", "limit=10&status=merged", "offset=%zz", "offset=1;limit=5",
	} {
		_, _, err := recentPagination(raw)
		if err == nil {
			t.Errorf("accepted invalid query %q", raw)
			continue
		}
		res := httptest.NewRecorder()
		mpiFailure(res, err)
		if res.Code != http.StatusUnprocessableEntity {
			t.Errorf("unexpected HTTP status for %q: %d", raw, res.Code)
		}
	}
}

func TestMPIRecentPreviewFields(t *testing.T) {
	res := httptest.NewRecorder()
	mpiRespond(res, http.StatusOK, recentPatient{})
	var row map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &row); err != nil {
		t.Fatal(err)
	}
	fields := []string{"id", "name", "mrn", "birth_date", "sex", "identity_status", "created_at"}
	if len(row) != len(fields) || row["birth_date"] != nil {
		t.Fatal("preview may only expose the allowed identity fields and must preserve missing dates")
	}
	for _, field := range fields {
		if _, ok := row[field]; !ok {
			t.Errorf("missing preview field %q", field)
		}
	}
}

type recentTestAccess struct{ required string }

func (a *recentTestAccess) Require(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a.required = permission
			next.ServeHTTP(w, r)
		})
	}
}

func TestMPIRecentRouteRequiresRead(t *testing.T) {
	mux := http.NewServeMux()
	access := &recentTestAccess{}
	New(nil).RegisterRoutes(mux, access)
	req := httptest.NewRequest("GET", "/api/v1/mpi/patients/recent", nil)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if req.Pattern != "GET /api/v1/mpi/patients/recent" || access.required != "mpi.read" || res.Code != http.StatusUnauthorized {
		t.Fatalf("unexpected MPI route, permission or status: %s %s %d", req.Pattern, access.required, res.Code)
	}
}
