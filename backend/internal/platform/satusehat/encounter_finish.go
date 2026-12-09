package satusehat

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

type EncounterFinishDiagnosis struct {
	ConditionID string         `json:"condition_id"`
	Role        string         `json:"role"`
	Source      ConditionInput `json:"source"`
}
type EncounterFinishInput struct {
	Progress    EncounterProgressInput     `json:"progress"`
	CompletedAt time.Time                  `json:"completed_at"`
	Diagnoses   []EncounterFinishDiagnosis `json:"diagnoses"`
}

func (c *Client) CanReconcileEncounterFinish(facility string, in EncounterFinishInput) bool {
	if !c.CanReconcileEncounterProgress(facility, in.Progress) || in.CompletedAt.Before(in.Progress.StartedAt) || in.CompletedAt.Year() > 9999 || len(in.Diagnoses) == 0 || len(in.Diagnoses) > 30 {
		return false
	}
	seen := map[string]bool{}
	primary := 0
	for _, d := range in.Diagnoses {
		id := strings.ToLower(d.ConditionID)
		if !validUUID(id) || seen[id] || (d.Role != "primary" && d.Role != "secondary") || d.Source.Registration != in.Progress.Registration || d.Source.ExternalEncounterID != in.Progress.ExternalID || !c.CanReconcileCondition(facility, d.Source) {
			return false
		}
		seen[id] = true
		if d.Role == "primary" {
			primary++
		}
	}
	return primary == 1
}

type finishDiagnosis struct {
	Condition reference `json:"condition"`
	Use       concept   `json:"use"`
	Rank      int       `json:"rank"`
}

func (in EncounterFinishInput) diagnoses() []finishDiagnosis {
	items := append([]EncounterFinishDiagnosis(nil), in.Diagnoses...)
	sort.Slice(items, func(i, j int) bool {
		if items[i].Role != items[j].Role {
			return items[i].Role == "primary"
		}
		return items[i].ConditionID < items[j].ConditionID
	})
	out := make([]finishDiagnosis, 0, len(items))
	for i, d := range items {
		out = append(out, finishDiagnosis{Condition: reference{Reference: "Condition/" + d.ConditionID}, Use: concept{Coding: []coding{{System: "http://terminology.hl7.org/CodeSystem/diagnosis-role", Code: "DD", Display: "Discharge diagnosis"}}}, Rank: i + 1})
	}
	return out
}

type finishRecord struct {
	progressRecord
	raw map[string]json.RawMessage
}

func readFinishRecord(resp *http.Response) (finishRecord, bool) {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return finishRecord{}, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return finishRecord{}, false
	}
	copyResponse := *resp
	copyResponse.Body = io.NopCloser(bytes.NewReader(raw))
	record, ok := readProgressRecord(&copyResponse)
	return finishRecord{progressRecord: record, raw: fields}, ok
}
func (in EncounterFinishInput) inspectFinish(r finishRecord) EncounterOutcome {
	out := in.Progress.inspect(r.progressRecord)
	if out.Status != "accepted" {
		return EncounterOutcome{Status: "needs_review"}
	}
	if r.Status == "in-progress" {
		if in.Progress.ExternalVersion != "" && out.ExternalVersion != in.Progress.ExternalVersion {
			return EncounterOutcome{Status: "needs_review"}
		}
		return EncounterOutcome{Status: "not_found"}
	}
	if r.Status != "finished" || !sameStart(r.Period.End, in.CompletedAt) {
		return EncounterOutcome{Status: "needs_review"}
	}
	var dx []finishDiagnosis
	if json.Unmarshal(r.raw["diagnosis"], &dx) != nil {
		return EncounterOutcome{Status: "needs_review"}
	}
	for _, want := range in.diagnoses() {
		found := 0
		for _, got := range dx {
			if got.Condition.Reference == want.Condition.Reference || got.Rank == want.Rank {
				if got.Condition.Reference != want.Condition.Reference || got.Rank != want.Rank || len(got.Use.Coding) != 1 || got.Use.Coding[0].System != want.Use.Coding[0].System || got.Use.Coding[0].Code != "DD" {
					return EncounterOutcome{Status: "needs_review"}
				}
				found++
			}
		}
		if found != 1 {
			return EncounterOutcome{Status: "needs_review"}
		}
	}
	return out
}
func (c *Client) fetchFinish(ctx context.Context, token string, in EncounterFinishInput) (finishRecord, EncounterOutcome) {
	resp, err := c.encounterRequest(ctx, token, in.Progress.ExternalID, http.MethodGet, nil, "")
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
	return record, in.inspectFinish(record)
}
func (c *Client) ReconcileEncounterFinish(ctx context.Context, facility string, in EncounterFinishInput) EncounterOutcome {
	if !c.CanReconcileEncounterFinish(facility, in) {
		return EncounterOutcome{Status: "unavailable"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return EncounterOutcome{Status: "unavailable"}
	}
	_, out := c.fetchFinish(ctx, token, in)
	return out
}
func (c *Client) UpdateEncounterFinish(ctx context.Context, facility string, in EncounterFinishInput) EncounterOutcome {
	reg := in.Progress.Registration
	mapping, ok := c.EncounterMapping(facility, reg.UnitID, reg.StaffID)
	if !ok || mapping != reg.Mapping || !c.CanReconcileEncounterFinish(facility, in) || in.CompletedAt.After(time.Now()) {
		return EncounterOutcome{Status: "rejected"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	record, out := c.fetchFinish(ctx, token, in)
	if out.Status == "unavailable" {
		return EncounterOutcome{Status: "rejected"}
	}
	if out.Status == "accepted" {
		out.Status = "found"
		return out
	}
	if out.Status != "not_found" {
		return out
	}
	for _, dx := range in.Diagnoses {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+conditionPath+"/"+dx.ConditionID, nil)
		if err != nil {
			return EncounterOutcome{Status: "rejected"}
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/fhir+json, application/json")
		response, err := c.http.Do(req)
		if err != nil {
			return EncounterOutcome{Status: "rejected"}
		}
		var condition conditionResource
		valid := response.StatusCode == http.StatusOK && readEncounterJSON(response.Body, &condition)
		response.Body.Close()
		if !valid || dx.Source.verifyCondition(condition).ExternalID != dx.ConditionID {
			return EncounterOutcome{Status: "rejected"}
		}
	}
	var current []json.RawMessage
	if value, exists := record.raw["diagnosis"]; exists && string(value) != "null" {
		if json.Unmarshal(value, &current) != nil {
			return EncounterOutcome{Status: "needs_review"}
		}
	}
	for _, raw := range current {
		var item finishDiagnosis
		if json.Unmarshal(raw, &item) != nil {
			return EncounterOutcome{Status: "needs_review"}
		}
		for _, expected := range in.diagnoses() {
			if item.Condition.Reference == expected.Condition.Reference || (item.Rank > 0 && item.Rank == expected.Rank) {
				return EncounterOutcome{Status: "needs_review"}
			}
		}
	}
	var history []map[string]json.RawMessage
	var visitPeriod map[string]json.RawMessage
	if json.Unmarshal(record.raw["statusHistory"], &history) != nil || len(history) != 2 || json.Unmarshal(record.raw["period"], &visitPeriod) != nil || visitPeriod == nil {
		return EncounterOutcome{Status: "needs_review"}
	}
	var doctorPeriod map[string]json.RawMessage
	if json.Unmarshal(history[1]["period"], &doctorPeriod) != nil || doctorPeriod == nil {
		return EncounterOutcome{Status: "needs_review"}
	}
	end := in.CompletedAt.UTC().Format(time.RFC3339)
	endJSON, _ := json.Marshal(end)
	doctorPeriod["end"] = endJSON
	history[1]["period"], _ = json.Marshal(doctorPeriod)
	finishedPeriod, _ := json.Marshal(map[string]string{"start": end})
	history = append(history, map[string]json.RawMessage{"status": json.RawMessage(`"finished"`), "period": finishedPeriod})
	visitPeriod["end"] = endJSON
	for _, item := range in.diagnoses() {
		encoded, _ := json.Marshal(item)
		current = append(current, encoded)
	}
	record.raw["status"] = json.RawMessage(`"finished"`)
	record.raw["statusHistory"], _ = json.Marshal(history)
	record.raw["period"], _ = json.Marshal(visitPeriod)
	record.raw["diagnosis"], _ = json.Marshal(current)
	body, err := json.Marshal(record.raw)
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.origin+encounterPath+"/"+in.Progress.ExternalID, bytes.NewReader(body))
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/fhir+json, application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", record.etag)
	response, err := c.http.Do(req)
	if err != nil {
		return EncounterOutcome{Status: "unknown"}
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		updated, ok := readFinishRecord(response)
		if !ok {
			return EncounterOutcome{Status: "unknown"}
		}
		ack := in.inspectFinish(updated)
		if ack.Status == "accepted" && ack.ExternalVersion != record.Meta.VersionID {
			return ack
		}
		return EncounterOutcome{Status: "needs_review"}
	case http.StatusMethodNotAllowed, http.StatusUnsupportedMediaType, http.StatusPreconditionRequired:
		return EncounterOutcome{Status: "rejected"}
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity:
		return encounterOperationFailure(response.Body)
	case http.StatusConflict, http.StatusPreconditionFailed, http.StatusNotFound, http.StatusGone:
		return EncounterOutcome{Status: "needs_review"}
	}
	return EncounterOutcome{Status: "unknown"}
}
