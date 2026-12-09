package satusehat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	encounterPath       = "/fhir-r4/v1/Encounter"
	actCodeSystem       = "http://terminology.hl7.org/CodeSystem/v3-ActCode"
	participationSystem = "http://terminology.hl7.org/CodeSystem/v3-ParticipationType"
)

var (
	fhirID            = regexp.MustCompile(`^[A-Za-z0-9.-]{1,64}$`)
	earliestEncounter = time.Date(2014, 6, 3, 0, 0, 0, 0, time.UTC)
)

type EncounterMapping struct {
	OrganizationID string `json:"organization_id"`
	LocationID     string `json:"location_id"`
	PractitionerID string `json:"practitioner_id"`
}

type EncounterInput struct {
	EncounterID  string           `json:"encounter_id"`
	PatientIHS   string           `json:"patient_ihs"`
	UnitID       string           `json:"unit_id"`
	StaffID      string           `json:"staff_id"`
	RegisteredAt time.Time        `json:"registered_at"`
	Mapping      EncounterMapping `json:"mapping"`
}

type EncounterOutcome struct {
	Status          string
	ExternalID      string
	ExternalVersion string
}

type encounterConfig struct {
	unit, staff string
	mapping     EncounterMapping
}

func validUUID(v string) bool {
	return facilityUUID.MatchString(strings.ToLower(v)) && v != "00000000-0000-0000-0000-000000000000"
}

func (m EncounterMapping) valid() bool {
	return fhirID.MatchString(m.OrganizationID) && validUUID(m.LocationID) && fhirID.MatchString(m.PractitionerID)
}

func encounterConfigFromEnv() (encounterConfig, error) {
	get := func(key string) string { return strings.TrimSpace(os.Getenv("SATUSEHAT_SANDBOX_" + key)) }
	cfg := encounterConfig{
		unit:  get("UNIT_ID"),
		staff: get("STAFF_ID"),
		mapping: EncounterMapping{
			OrganizationID: get("ORGANIZATION_ID"),
			LocationID:     strings.ToLower(get("LOCATION_ID")),
			PractitionerID: get("PRACTITIONER_ID"),
		},
	}
	if cfg == (encounterConfig{}) {
		return cfg, nil
	}
	if !cfg.mapping.valid() || !validUUID(cfg.unit) || !validUUID(cfg.staff) {
		return encounterConfig{}, errors.New("SATUSEHAT sandbox Encounter requires a complete organization, unit/location and staff/practitioner mapping")
	}
	return cfg, nil
}

func (c *Client) EncounterConfigured(facilityID string) bool {
	return c.ModeForFacility(facilityID) == "sandbox" && c.encounter.mapping.valid()
}

func (c *Client) EncounterMapping(facilityID, unitID, staffID string) (EncounterMapping, bool) {
	if !c.EncounterConfigured(facilityID) ||
		!strings.EqualFold(c.encounter.unit, unitID) || !strings.EqualFold(c.encounter.staff, staffID) {
		return EncounterMapping{}, false
	}
	return c.encounter.mapping, true
}

// Reconciliation must use the original subject, identifier system and visit facts.
// Changing the current staff or unit mapping does not change past submissions.
func (c *Client) CanReconcileEncounter(facilityID string, in EncounterInput) bool {
	return c.ModeForFacility(facilityID) == "sandbox" && c.encounter.mapping.OrganizationID == in.Mapping.OrganizationID &&
		in.Mapping.valid() && validUUID(in.UnitID) && validUUID(in.StaffID) && validUUID(in.EncounterID) && sandboxPatientIHS.MatchString(in.PatientIHS) &&
		!in.RegisteredAt.Before(earliestEncounter) && in.RegisteredAt.Year() <= 9999
}

type identifier struct {
	System string `json:"system"`
	Value  string `json:"value"`
}
type coding struct {
	System  string `json:"system"`
	Code    string `json:"code"`
	Display string `json:"display,omitempty"`
}
type period struct {
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
}
type reference struct {
	Reference string `json:"reference"`
}
type concept struct {
	Coding []coding `json:"coding"`
}
type participant struct {
	Type       []concept `json:"type"`
	Individual reference `json:"individual"`
}
type statusHistory struct {
	Status string `json:"status"`
	Period period `json:"period"`
}
type classHistory struct {
	Class  coding `json:"class"`
	Period period `json:"period"`
}
type visitLocation struct {
	Location reference `json:"location"`
}
type versionMeta struct {
	VersionID string `json:"versionId"`
}
type encounterResource struct {
	ResourceType    string          `json:"resourceType"`
	ID              string          `json:"id,omitempty"`
	Meta            *versionMeta    `json:"meta,omitempty"`
	Identifier      []identifier    `json:"identifier"`
	Status          string          `json:"status"`
	StatusHistory   []statusHistory `json:"statusHistory"`
	Class           coding          `json:"class"`
	ClassHistory    []classHistory  `json:"classHistory"`
	Subject         reference       `json:"subject"`
	Participant     []participant   `json:"participant"`
	Period          period          `json:"period"`
	Location        []visitLocation `json:"location"`
	ServiceProvider reference       `json:"serviceProvider"`
}

func (in EncounterInput) identifier() identifier {
	return identifier{System: "http://sys-ids.kemkes.go.id/encounter/" + in.Mapping.OrganizationID, Value: in.EncounterID}
}

func (in EncounterInput) arrived() encounterResource {
	start := period{Start: in.RegisteredAt.UTC().Format(time.RFC3339)}
	class := coding{System: actCodeSystem, Code: "AMB", Display: "ambulatory"}
	attending := concept{Coding: []coding{{System: participationSystem, Code: "ATND", Display: "attender"}}}
	return encounterResource{
		ResourceType:    "Encounter",
		Identifier:      []identifier{in.identifier()},
		Status:          "arrived",
		StatusHistory:   []statusHistory{{Status: "arrived", Period: start}},
		Class:           class,
		ClassHistory:    []classHistory{{Class: class, Period: start}},
		Subject:         reference{"Patient/" + in.PatientIHS},
		Participant:     []participant{{Type: []concept{attending}, Individual: reference{"Practitioner/" + in.Mapping.PractitionerID}}},
		Period:          start,
		Location:        []visitLocation{{Location: reference{"Location/" + in.Mapping.LocationID}}},
		ServiceProvider: reference{"Organization/" + in.Mapping.OrganizationID},
	}
}

func (c *Client) CreateEncounter(ctx context.Context, facilityID string, in EncounterInput) EncounterOutcome {
	mapping, ok := c.EncounterMapping(facilityID, in.UnitID, in.StaffID)
	if !ok || mapping != in.Mapping || !c.CanReconcileEncounter(facilityID, in) {
		return EncounterOutcome{Status: "rejected"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		// No clinical write has been attempted when authentication fails.
		return EncounterOutcome{Status: "rejected"}
	}
	return postPublication(ctx, c, token, encounterPath, in.arrived(), in.verify)
}

func postPublication[T any](ctx context.Context, c *Client, token, resourcePath string, resource T, verify func(T) EncounterOutcome) EncounterOutcome {
	body, err := json.Marshal(resource)
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+resourcePath, bytes.NewReader(body))
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	req.Header.Set("Accept", "application/fhir+json, application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.http.Do(req)
	if err != nil {
		return EncounterOutcome{Status: "unknown"}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		c.invalidateToken(ctx, token)
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		var record T
		if !readEncounterJSON(resp.Body, &record) {
			return EncounterOutcome{Status: "unknown"}
		}
		return verify(record)
	case http.StatusMethodNotAllowed, http.StatusUnsupportedMediaType, http.StatusPreconditionRequired:
		return EncounterOutcome{Status: "rejected"}
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity:
		return encounterOperationFailure(resp.Body)
	}
	return EncounterOutcome{Status: "unknown"}
}

func encounterOperationFailure(body io.Reader) EncounterOutcome {
	var outcome struct {
		ResourceType string                            `json:"resourceType"`
		Issue        []struct{ Severity, Code string } `json:"issue"`
	}
	if readEncounterJSON(body, &outcome) && outcome.ResourceType == "OperationOutcome" {
		for _, issue := range outcome.Issue {
			if issue.Code == "duplicate" || issue.Code == "conflict" {
				return EncounterOutcome{Status: "needs_review"}
			}
		}
		for _, issue := range outcome.Issue {
			if (issue.Severity == "error" || issue.Severity == "fatal") && (issue.Code == "invalid" || issue.Code == "required" || issue.Code == "value" || issue.Code == "structure" || issue.Code == "security" || issue.Code == "forbidden" || issue.Code == "login") {
				return EncounterOutcome{Status: "rejected"}
			}
		}
	}
	return EncounterOutcome{Status: "unknown"}
}

func readEncounterJSON(r io.Reader, out any) bool {
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	return err == nil && len(data) <= limit && json.Unmarshal(data, out) == nil
}

func sameStart(encoded string, registered time.Time) bool {
	t, err := time.Parse(time.RFC3339Nano, encoded)
	return err == nil && t.Equal(registered.UTC().Truncate(time.Second))
}

func (in EncounterInput) verify(r encounterResource) EncounterOutcome {
	review := EncounterOutcome{Status: "needs_review"}
	if r.ResourceType != "Encounter" || !validUUID(r.ID) || !hasVisitIdentifier(r.Identifier, in.identifier()) ||
		r.Subject.Reference != "Patient/"+in.PatientIHS || r.ServiceProvider.Reference != "Organization/"+in.Mapping.OrganizationID ||
		r.Class.System != actCodeSystem || r.Class.Code != "AMB" || !sameStart(r.Period.Start, in.RegisteredAt) {
		return review
	}
	if r.Status != "arrived" && r.Status != "in-progress" && r.Status != "finished" {
		return review
	}
	started, location, doctor := false, false, false
	for _, h := range r.StatusHistory {
		if h.Status == "arrived" && sameStart(h.Period.Start, in.RegisteredAt) {
			started = true
		}
	}
	for _, loc := range r.Location {
		if loc.Location.Reference == "Location/"+in.Mapping.LocationID {
			location = true
		}
	}
	for _, p := range r.Participant {
		if p.Individual.Reference != "Practitioner/"+in.Mapping.PractitionerID {
			continue
		}
		for _, role := range p.Type {
			for _, v := range role.Coding {
				if v.System == participationSystem && v.Code == "ATND" {
					doctor = true
				}
			}
		}
	}
	if !started || !location || !doctor {
		return review
	}
	receipt := EncounterOutcome{Status: "accepted", ExternalID: strings.ToLower(r.ID)}
	if r.Meta != nil && r.Meta.VersionID != "" {
		if !fhirID.MatchString(r.Meta.VersionID) {
			return review
		}
		receipt.ExternalVersion = r.Meta.VersionID
	}
	return receipt
}

func hasVisitIdentifier(ids []identifier, expected identifier) bool {
	found := false
	for _, id := range ids {
		if id.System == expected.System {
			if id.Value != expected.Value {
				return false
			}
			found = true
		}
	}
	return found
}
