// Package satusehat exchanges synthetic patient and encounter data with the Kemenkes sandbox.
package satusehat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	sandboxOrigin = "https://api-satusehat-stg.dto.kemkes.go.id"
	tokenPath     = "/oauth2/v1/accesstoken"
	patientPath   = "/fhir-r4/v1/Patient"
	nikSystem     = "https://fhir.kemkes.go.id/id/nik"
	ihsSystem     = "https://fhir.kemkes.go.id/id/ihs-number"
	lookupTimeout = 5 * time.Second
)

var (
	facilityUUID      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	sandboxPatientIHS = regexp.MustCompile(`^P[0-9]{11}$`)
	bearerValue       = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)
	errUnavailable    = errors.New("SATUSEHAT identity lookup unavailable")
)

type Client struct {
	facility, origin, clientID, secret string
	http                               *http.Client
	encounter                          encounterConfig
	// The gate coalesces token refreshes and allows waiting calls to respect cancellation.
	tokenGate  chan struct{}
	token      string
	validUntil time.Time
}

func NewFromEnv(environment string) (*Client, error) {
	mode := strings.TrimSpace(os.Getenv("SATUSEHAT_MODE"))
	if mode == "" || mode == "disabled" {
		return &Client{}, nil
	}
	if mode != "sandbox" || (environment != "development" && environment != "test") {
		return nil, errors.New("SATUSEHAT sandbox requires development or test")
	}
	facility := strings.ToLower(strings.TrimSpace(os.Getenv("SATUSEHAT_SANDBOX_FACILITY_ID")))
	if !facilityUUID.MatchString(facility) || facility == "00000000-0000-0000-0000-000000000000" {
		return nil, errors.New("SATUSEHAT_SANDBOX_FACILITY_ID must be a facility UUID")
	}
	clientID := strings.TrimSpace(os.Getenv("SATUSEHAT_SANDBOX_CLIENT_ID"))
	secret := strings.TrimSpace(os.Getenv("SATUSEHAT_SANDBOX_CLIENT_SECRET"))
	if clientID == "" || secret == "" {
		return nil, errors.New("SATUSEHAT sandbox credentials are required")
	}
	mapping, err := encounterConfigFromEnv()
	if err != nil {
		return nil, err
	}
	return &Client{
		encounter: mapping, facility: facility, origin: sandboxOrigin, clientID: clientID, secret: secret, tokenGate: make(chan struct{}, 1),
		http: &http.Client{Timeout: lookupTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (c *Client) ModeForFacility(facilityID string) string {
	if c != nil && c.facility != "" && strings.EqualFold(c.facility, facilityID) {
		return "sandbox"
	}
	return "disabled"
}

// IsSandboxNIK only permits the published synthetic PatientID/NIK fixtures.
// https://satusehat.kemkes.go.id/platform/docs/id/fhir/resources/patient/
func IsSandboxNIK(nik string) bool {
	switch nik {
	case "9271060312000001", "9204014804000002", "9104224509000003", "9104223107000004",
		"9104224606000005", "9104025209000006", "9201076001000007", "9201394901000008",
		"9201076407000009", "9210060207000010":
		return true
	}
	return false
}

// LookupNIK returns only a review outcome and, on an exact match, the IHS identifier.
// Transport errors may include the full search URL, so callers receive a fixed error instead.
func (c *Client) LookupNIK(ctx context.Context, facilityID, nik string) (status, ihsID string, err error) {
	if c.ModeForFacility(facilityID) != "sandbox" {
		return "", "", errUnavailable
	}
	if !IsSandboxNIK(nik) {
		return "sandbox_patient_only", "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return "", "", errUnavailable
	}
	query := url.Values{"identifier": {nikSystem + "|" + nik}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+patientPath+"?"+query.Encode(), nil)
	if err != nil {
		return "", "", errUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/fhir+json, application/json")
	var bundle searchBundle
	code, err := c.readJSON(req, &bundle, 1<<20)
	if code == http.StatusUnauthorized {
		c.invalidateToken(ctx, token)
	}
	if err != nil {
		return "", "", errUnavailable
	}
	return bundle.match(nik)
}

func (c *Client) readJSON(req *http.Request, payload any, limit int64) (int, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, errUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, errUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit || json.Unmarshal(data, payload) != nil {
		return resp.StatusCode, errUnavailable
	}
	return resp.StatusCode, nil
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	select {
	case c.tokenGate <- struct{}{}:
		defer func() { <-c.tokenGate }()
	case <-ctx.Done():
		return "", errUnavailable
	}
	if c.token != "" && time.Now().Before(c.validUntil) {
		return c.token, nil
	}
	values := url.Values{"client_id": {c.clientID}, "client_secret": {c.secret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+tokenPath+"?grant_type=client_credentials", strings.NewReader(values.Encode()))
	if err != nil {
		return "", errUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var auth struct {
		Token     string      `json:"access_token"`
		Type      string      `json:"token_type"`
		ExpiresIn json.Number `json:"expires_in"`
	}
	started := time.Now()
	if _, err := c.readJSON(req, &auth, 32<<10); err != nil {
		return "", errUnavailable
	}
	ttl, err := auth.ExpiresIn.Int64()
	if err != nil || ttl < 1 || len(auth.Token) > 8192 || !bearerValue.MatchString(auth.Token) ||
		!(strings.EqualFold(auth.Type, "BearerToken") || strings.EqualFold(auth.Type, "Bearer")) {
		return "", errUnavailable
	}
	// Refresh before expiry, bounding cache duration even if the peer reports an excessive value.
	lifetime := time.Duration(min(ttl, 86400)) * time.Second
	c.validUntil = started.Add(lifetime - min(30*time.Second, lifetime/10))
	c.token = auth.Token
	return c.token, nil
}

func (c *Client) invalidateToken(ctx context.Context, rejected string) {
	select {
	case c.tokenGate <- struct{}{}:
		defer func() { <-c.tokenGate }()
		if c.token == rejected {
			c.token = ""
		}
	case <-ctx.Done():
	}
}

type searchBundle struct {
	ResourceType string                      `json:"resourceType"`
	Type         string                      `json:"type"`
	Total        *int                        `json:"total"`
	Link         []struct{ Relation string } `json:"link"`
	Entry        []struct {
		Search   struct{ Mode string } `json:"search"`
		Resource struct {
			ResourceType string                                `json:"resourceType"`
			ID           string                                `json:"id"`
			Active       bool                                  `json:"active"`
			Identifier   []struct{ System, Value, Use string } `json:"identifier"`
		} `json:"resource"`
	} `json:"entry"`
}

func (b searchBundle) match(nik string) (string, string, error) {
	if b.ResourceType != "Bundle" || b.Type != "searchset" || b.Total == nil || *b.Total < 0 {
		return "", "", errUnavailable
	}
	for _, link := range b.Link {
		if link.Relation == "next" || link.Relation == "previous" || link.Relation == "prev" {
			return "needs_review", "", nil
		}
	}
	if *b.Total == 0 && len(b.Entry) == 0 {
		return "not_found", "", nil
	}
	if *b.Total != 1 || len(b.Entry) != 1 {
		return "needs_review", "", nil
	}
	entry := b.Entry[0]
	p := entry.Resource
	if entry.Search.Mode != "" && entry.Search.Mode != "match" || p.ResourceType != "Patient" || !p.Active || !sandboxPatientIHS.MatchString(p.ID) {
		return "needs_review", "", nil
	}
	nikFound, ihsFound := false, false
	for _, id := range p.Identifier {
		switch id.System {
		case nikSystem:
			if id.Value != nik || (id.Use != "" && id.Use != "official") {
				return "needs_review", "", nil
			}
			nikFound = true
		case ihsSystem:
			if id.Value != p.ID || (id.Use != "" && id.Use != "official") {
				return "needs_review", "", nil
			}
			ihsFound = true
		}
	}
	if !nikFound || !ihsFound {
		return "needs_review", "", nil
	}
	return "matched", p.ID, nil
}
