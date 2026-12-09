package satusehat

import (
	"bytes"
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// EncounterDepartureCorrectionInput freezes both the last acknowledged partner
// snapshot and the newly attested departure time.
type EncounterDepartureCorrectionInput struct {
	Original        EncounterFinishInput `json:"original"`
	ExternalVersion string               `json:"external_version"`
	CorrectedAt     time.Time            `json:"corrected_at"`
	LengthPresent   *bool                `json:"length_present,omitempty"`
}

var durationNumber = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)

// wholeVisitMinutes uses the same second precision as the FHIR timestamps.
// Values that would require a rounding policy are left to manual review.
func wholeVisitMinutes(start, end time.Time) (int64, bool) {
	seconds := end.UTC().Truncate(time.Second).Unix() - start.UTC().Truncate(time.Second).Unix()
	if seconds < 0 || seconds%60 != 0 {
		return 0, false
	}
	return seconds / 60, true
}

func visitLength(raw map[string]json.RawMessage, start, end time.Time) (bool, bool) {
	value, present := raw["length"]
	if !present || string(value) == "null" {
		return false, true
	}
	// Extensions, comparators and non-minute units need manual review.
	var fields map[string]json.RawMessage
	if json.Unmarshal(value, &fields) != nil || fields == nil {
		return true, false
	}
	for key := range fields {
		if key != "value" && key != "unit" && key != "system" && key != "code" {
			return true, false
		}
	}
	var system, code, unit string
	if json.Unmarshal(fields["system"], &system) != nil || system != "http://unitsofmeasure.org" ||
		json.Unmarshal(fields["code"], &code) != nil || code != "min" {
		return true, false
	}
	if unitRaw, ok := fields["unit"]; ok && (json.Unmarshal(unitRaw, &unit) != nil || strings.TrimSpace(unit) == "") {
		return true, false
	}
	numeric := string(fields["value"])
	if len(numeric) > 32 || !durationNumber.MatchString(numeric) {
		return true, false
	}
	n, ok := new(big.Rat).SetString(numeric)
	if !ok || !n.IsInt() {
		return true, false
	}
	minutes, exact := wholeVisitMinutes(start, end)
	return true, exact && n.Num().IsInt64() && n.Num().Int64() == minutes
}

func (in EncounterDepartureCorrectionInput) lengthMatches(record finishRecord, end time.Time) bool {
	present, valid := visitLength(record.raw, in.Original.Progress.Registration.RegisteredAt, end)
	return valid && present == (in.LengthPresent != nil && *in.LengthPresent)
}

// A class or location end may reflect a different clinical event or depend on
// the departure. Its meaning cannot be inferred from the Encounter alone.
func hasUnresolvedPeriodEnd(raw map[string]json.RawMessage, field string) bool {
	value, exists := raw[field]
	if !exists || string(value) == "null" {
		return false
	}
	var records []map[string]json.RawMessage
	if json.Unmarshal(value, &records) != nil {
		return true
	}
	for _, record := range records {
		periodJSON, present := record["period"]
		if !present || string(periodJSON) == "null" {
			continue
		}
		var periodFields map[string]json.RawMessage
		if json.Unmarshal(periodJSON, &periodFields) != nil || periodFields == nil {
			return true
		}
		if end, present := periodFields["end"]; present && string(end) != "null" && string(end) != `""` {
			return true
		}
	}
	return false
}

func (c *Client) CanReconcileEncounterDepartureCorrection(facility string, in EncounterDepartureCorrectionInput) bool {
	return c.CanReconcileEncounterFinish(facility, in.Original) && fhirID.MatchString(in.ExternalVersion) &&
		!in.CorrectedAt.Before(in.Original.Progress.StartedAt) && in.CorrectedAt.Year() <= 9999 &&
		!in.CorrectedAt.UTC().Truncate(time.Second).Equal(in.Original.CompletedAt.UTC().Truncate(time.Second))
}

// Inspect both states against the frozen encounter and diagnosis references.
// A matching corrected time must have acquired a different partner version.
func (in EncounterDepartureCorrectionInput) inspect(record finishRecord) EncounterOutcome {
	desired := in.Original
	desired.CompletedAt = in.CorrectedAt
	out := desired.inspectFinish(record)
	if out.Status == "accepted" {
		if out.ExternalVersion == in.ExternalVersion || !in.lengthMatches(record, in.CorrectedAt) {
			return EncounterOutcome{Status: "needs_review"}
		}
		return out
	}
	out = in.Original.inspectFinish(record)
	if out.Status == "accepted" && out.ExternalVersion == in.ExternalVersion && in.lengthMatches(record, in.Original.CompletedAt) {
		return EncounterOutcome{Status: "not_found"}
	}
	return EncounterOutcome{Status: "needs_review"}
}

// Preflight performs only reads. The caller must freeze its result in the
// durable attempt before any update and recheck the local review token.
func (c *Client) PreflightEncounterDepartureCorrection(ctx context.Context, facility string, in EncounterDepartureCorrectionInput) (bool, EncounterOutcome) {
	reg := in.Original.Progress.Registration
	mapping, ok := c.EncounterMapping(facility, reg.UnitID, reg.StaffID)
	if !ok || mapping != reg.Mapping || !c.CanReconcileEncounterDepartureCorrection(facility, in) || in.CorrectedAt.After(time.Now()) {
		return false, EncounterOutcome{Status: "rejected"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return false, EncounterOutcome{Status: "rejected"}
	}
	resp, err := c.encounterRequest(ctx, token, in.Original.Progress.ExternalID, http.MethodGet, nil, "")
	if err != nil {
		return false, EncounterOutcome{Status: "rejected"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, EncounterOutcome{Status: "rejected"}
	}
	record, ok := readFinishRecord(resp)
	if !ok {
		return false, EncounterOutcome{Status: "needs_review"}
	}
	out := in.Original.inspectFinish(record)
	if out.Status != "accepted" || out.ExternalVersion != in.ExternalVersion ||
		hasUnresolvedPeriodEnd(record.raw, "classHistory") || hasUnresolvedPeriodEnd(record.raw, "location") {
		return false, EncounterOutcome{Status: "needs_review"}
	}
	present, valid := visitLength(record.raw, reg.RegisteredAt, in.Original.CompletedAt)
	if present {
		_, correctedExact := wholeVisitMinutes(reg.RegisteredAt, in.CorrectedAt)
		if !valid || !correctedExact {
			return false, EncounterOutcome{Status: "needs_review"}
		}
	}
	return present, EncounterOutcome{Status: "ready"}
}

func (c *Client) fetchDepartureCorrection(ctx context.Context, token string, in EncounterDepartureCorrectionInput) (finishRecord, EncounterOutcome) {
	resp, err := c.encounterRequest(ctx, token, in.Original.Progress.ExternalID, http.MethodGet, nil, "")
	if err != nil {
		return finishRecord{}, EncounterOutcome{Status: "unavailable"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return finishRecord{}, EncounterOutcome{Status: "unavailable"}
	}
	record, ok := readFinishRecord(resp)
	if !ok {
		return finishRecord{}, EncounterOutcome{Status: "needs_review"}
	}
	return record, in.inspect(record)
}

func (c *Client) ReconcileEncounterDepartureCorrection(ctx context.Context, facility string, in EncounterDepartureCorrectionInput) EncounterOutcome {
	if !c.CanReconcileEncounterDepartureCorrection(facility, in) {
		return EncounterOutcome{Status: "unavailable"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return EncounterOutcome{Status: "unavailable"}
	}
	_, out := c.fetchDepartureCorrection(ctx, token, in)
	return out
}

func (c *Client) UpdateEncounterDepartureCorrection(ctx context.Context, facility string, in EncounterDepartureCorrectionInput) EncounterOutcome {
	reg := in.Original.Progress.Registration
	mapping, ok := c.EncounterMapping(facility, reg.UnitID, reg.StaffID)
	if !ok || mapping != reg.Mapping || !c.CanReconcileEncounterDepartureCorrection(facility, in) || in.CorrectedAt.After(time.Now()) {
		return EncounterOutcome{Status: "rejected"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	record, out := c.fetchDepartureCorrection(ctx, token, in)
	switch out.Status {
	case "unavailable":
		return EncounterOutcome{Status: "rejected"}
	case "accepted":
		out.Status = "found"
		return out
	case "not_found":
		// The remote version and original finished encounter have been checked.
	default:
		return out
	}
	if hasUnresolvedPeriodEnd(record.raw, "classHistory") || hasUnresolvedPeriodEnd(record.raw, "location") {
		return EncounterOutcome{Status: "needs_review"}
	}
	for _, dx := range in.Original.Diagnoses {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+conditionPath+"/"+dx.ConditionID, nil)
		if err != nil {
			return EncounterOutcome{Status: "rejected"}
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/fhir+json, application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			return EncounterOutcome{Status: "rejected"}
		}
		var condition conditionResource
		valid := resp.StatusCode == http.StatusOK && readEncounterJSON(resp.Body, &condition)
		resp.Body.Close()
		if !valid || dx.Source.verifyCondition(condition).ExternalID != strings.ToLower(dx.ConditionID) {
			return EncounterOutcome{Status: "rejected"}
		}
	}
	var history []map[string]json.RawMessage
	var visitPeriod map[string]json.RawMessage
	if json.Unmarshal(record.raw["statusHistory"], &history) != nil || len(history) != 3 ||
		json.Unmarshal(record.raw["period"], &visitPeriod) != nil || visitPeriod == nil {
		return EncounterOutcome{Status: "needs_review"}
	}
	var workingPeriod, finishedPeriod map[string]json.RawMessage
	if json.Unmarshal(history[1]["period"], &workingPeriod) != nil || workingPeriod == nil ||
		json.Unmarshal(history[2]["period"], &finishedPeriod) != nil || finishedPeriod == nil {
		return EncounterOutcome{Status: "needs_review"}
	}
	encodedTime, _ := json.Marshal(in.CorrectedAt.UTC().Format(time.RFC3339))
	visitPeriod["end"] = encodedTime
	workingPeriod["end"] = encodedTime
	finishedPeriod["start"] = encodedTime
	if _, present := finishedPeriod["end"]; present {
		finishedPeriod["end"] = encodedTime
	}
	history[1]["period"], _ = json.Marshal(workingPeriod)
	history[2]["period"], _ = json.Marshal(finishedPeriod)
	record.raw["statusHistory"], _ = json.Marshal(history)
	record.raw["period"], _ = json.Marshal(visitPeriod)
	if in.LengthPresent != nil && *in.LengthPresent {
		var length map[string]json.RawMessage
		if json.Unmarshal(record.raw["length"], &length) != nil || length == nil {
			return EncounterOutcome{Status: "needs_review"}
		}
		minutes, exact := wholeVisitMinutes(reg.RegisteredAt, in.CorrectedAt)
		if !exact {
			return EncounterOutcome{Status: "needs_review"}
		}
		length["value"], _ = json.Marshal(minutes)
		record.raw["length"], _ = json.Marshal(length)
	}
	body, err := json.Marshal(record.raw)
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.origin+encounterPath+"/"+in.Original.Progress.ExternalID, bytes.NewReader(body))
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/fhir+json, application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", record.etag)
	resp, err := c.http.Do(req)
	if err != nil {
		return EncounterOutcome{Status: "unknown"}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		c.invalidateToken(ctx, token)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		updated, ok := readFinishRecord(resp)
		if !ok {
			return EncounterOutcome{Status: "unknown"}
		}
		ack := in.inspect(updated)
		if ack.Status == "accepted" && ack.ExternalVersion != record.Meta.VersionID {
			return ack
		}
		return EncounterOutcome{Status: "needs_review"}
	case http.StatusMethodNotAllowed, http.StatusUnsupportedMediaType, http.StatusPreconditionRequired:
		return EncounterOutcome{Status: "rejected"}
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity:
		return encounterOperationFailure(resp.Body)
	case http.StatusConflict, http.StatusPreconditionFailed, http.StatusNotFound, http.StatusGone:
		return EncounterOutcome{Status: "needs_review"}
	}
	return EncounterOutcome{Status: "unknown"}
}
