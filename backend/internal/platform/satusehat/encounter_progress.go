package satusehat

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// EncounterProgressInput binds a doctor queue start to an acknowledged sandbox registration.
type EncounterProgressInput struct {
	Registration    EncounterInput `json:"registration"`
	ExternalID      string         `json:"external_id"`
	ExternalVersion string         `json:"external_version"`
	StartedAt       time.Time      `json:"started_at"`
}

func (c *Client) CanReconcileEncounterProgress(facilityID string, in EncounterProgressInput) bool {
	return c.CanReconcileEncounter(facilityID, in.Registration) && validUUID(in.ExternalID) &&
		(in.ExternalVersion == "" || fhirID.MatchString(in.ExternalVersion)) &&
		!in.StartedAt.Before(in.Registration.RegisteredAt) && in.StartedAt.Year() <= 9999
}

type progressRecord struct {
	encounterResource
	History json.RawMessage `json:"statusHistory"`
	etag    string
}

func readProgressRecord(resp *http.Response) (progressRecord, bool) {
	var r progressRecord
	if !readEncounterJSON(resp.Body, &r) || json.Unmarshal(r.History, &r.StatusHistory) != nil ||
		r.Meta == nil || !fhirID.MatchString(r.Meta.VersionID) {
		return progressRecord{}, false
	}
	tag := `"` + r.Meta.VersionID + `"`
	r.etag = "W/" + tag
	if tags := resp.Header.Values("ETag"); len(tags) > 0 {
		if len(tags) != 1 || (tags[0] != r.etag && tags[0] != tag) {
			return progressRecord{}, false
		}
		r.etag = tags[0]
	}
	return r, true
}

// SATUSEHAT supports replace operations. We only replace an arrival history
// produced by our registration contract. Preserve extensions and other partner
// fields by leaving a nonstandard history for review without echoing its content.
func (r progressRecord) plainArrival() bool {
	var history []map[string]json.RawMessage
	if json.Unmarshal(r.History, &history) != nil || len(history) != 1 ||
		len(history[0]) != 2 || history[0]["status"] == nil {
		return false
	}
	var fields map[string]json.RawMessage
	return json.Unmarshal(history[0]["period"], &fields) == nil && len(fields) == 1 && fields["start"] != nil
}

func (in EncounterProgressInput) inspect(r progressRecord) EncounterOutcome {
	review := EncounterOutcome{Status: "needs_review"}
	receipt := in.Registration.verify(r.encounterResource)
	if receipt.Status != "accepted" || receipt.ExternalID != strings.ToLower(in.ExternalID) {
		return review
	}
	history := r.StatusHistory
	if len(history) == 0 || history[0].Status != "arrived" || !sameStart(history[0].Period.Start, in.Registration.RegisteredAt) {
		return review
	}
	if r.Status == "arrived" {
		if r.Period.End != "" || !r.plainArrival() || (in.ExternalVersion != "" && in.ExternalVersion != receipt.ExternalVersion) {
			return review
		}
		// The resource exists, but the progress milestone has not been observed.
		return EncounterOutcome{Status: "not_found"}
	}
	if len(history) < 2 || !sameStart(history[0].Period.End, in.StartedAt) ||
		history[1].Status != "in-progress" || !sameStart(history[1].Period.Start, in.StartedAt) {
		return review
	}
	switch r.Status {
	case "in-progress":
		if len(history) == 2 && r.Period.End == "" && history[1].Period.End == "" {
			return receipt
		}
	case "finished":
		if len(history) == 3 && history[2].Status == "finished" {
			completed, err := time.Parse(time.RFC3339Nano, r.Period.End)
			if err == nil && !completed.Before(in.StartedAt.Truncate(time.Second)) &&
				sameInstant(history[1].Period.End, completed) && sameInstant(history[2].Period.Start, completed) &&
				(history[2].Period.End == "" || sameInstant(history[2].Period.End, completed)) {
				return receipt
			}
		}
	}
	return review
}

func sameInstant(value string, expected time.Time) bool {
	t, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && t.Equal(expected)
}

func (c *Client) encounterRequest(ctx context.Context, token, id, method string, body io.Reader, etag string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.origin+encounterPath+"/"+id, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/fhir+json, application/json")
	if method == http.MethodPatch {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", etag)
	}
	resp, err := c.http.Do(req)
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		c.invalidateToken(ctx, token)
	}
	return resp, err
}

func (c *Client) currentProgress(ctx context.Context, token string, in EncounterProgressInput) (progressRecord, EncounterOutcome) {
	resp, err := c.encounterRequest(ctx, token, in.ExternalID, http.MethodGet, nil, "")
	if err != nil {
		return progressRecord{}, EncounterOutcome{Status: "unavailable"}
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		r, ok := readProgressRecord(resp)
		if ok {
			return r, in.inspect(r)
		}
	case http.StatusNotFound, http.StatusGone:
		// The original external receipt must not be attached to a substitute record.
	default:
		if resp.StatusCode < 300 || resp.StatusCode >= 400 {
			return progressRecord{}, EncounterOutcome{Status: "unavailable"}
		}
	}
	return progressRecord{}, EncounterOutcome{Status: "needs_review"}
}

func (c *Client) ReconcileEncounterProgress(ctx context.Context, facilityID string, in EncounterProgressInput) EncounterOutcome {
	if !c.CanReconcileEncounterProgress(facilityID, in) {
		return EncounterOutcome{Status: "unavailable"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return EncounterOutcome{Status: "unavailable"}
	}
	_, outcome := c.currentProgress(ctx, token, in)
	return outcome
}

type progressPatch struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

func (c *Client) UpdateEncounterProgress(ctx context.Context, facilityID string, in EncounterProgressInput) EncounterOutcome {
	reg := in.Registration
	mapping, ok := c.EncounterMapping(facilityID, reg.UnitID, reg.StaffID)
	if !ok || mapping != reg.Mapping || !c.CanReconcileEncounterProgress(facilityID, in) || in.StartedAt.After(time.Now()) {
		return EncounterOutcome{Status: "rejected"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	prior, outcome := c.currentProgress(ctx, token, in)
	if outcome.Status == "unavailable" {
		// The preflight read failed before any write was attempted.
		return EncounterOutcome{Status: "rejected"}
	}
	if outcome.Status == "accepted" {
		// Distinguish a milestone already present at preflight from a successful PATCH.
		outcome.Status = "found"
	}
	if outcome.Status != "not_found" {
		return outcome
	}
	start := in.StartedAt.UTC().Format(time.RFC3339)
	arrival := prior.StatusHistory[0]
	arrival.Period.End = start
	history := []statusHistory{arrival, {Status: "in-progress", Period: period{Start: start}}}
	data, err := json.Marshal([]progressPatch{
		{Op: "replace", Path: "/status", Value: "in-progress"},
		{Op: "replace", Path: "/statusHistory", Value: history},
	})
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	resp, err := c.encounterRequest(ctx, token, in.ExternalID, http.MethodPatch, bytes.NewReader(data), prior.etag)
	if err != nil {
		return EncounterOutcome{Status: "unknown"}
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		updated, ok := readProgressRecord(resp)
		if !ok {
			return EncounterOutcome{Status: "unknown"}
		}
		ack := in.inspect(updated)
		if ack.Status == "accepted" && ack.ExternalVersion != prior.Meta.VersionID {
			return ack
		}
		return EncounterOutcome{Status: "needs_review"}
	case http.StatusMethodNotAllowed, http.StatusUnsupportedMediaType, http.StatusPreconditionRequired:
		// These responses explicitly refuse execution of the submitted operation.
		return EncounterOutcome{Status: "rejected"}
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity:
		return encounterOperationFailure(resp.Body)
	case http.StatusConflict, http.StatusPreconditionFailed, http.StatusNotFound, http.StatusGone:
		return EncounterOutcome{Status: "needs_review"}
	}
	return EncounterOutcome{Status: "unknown"}
}
