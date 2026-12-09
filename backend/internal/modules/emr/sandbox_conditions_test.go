package emr

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
)

type conditionPartner struct {
	send  func(satusehat.ConditionInput) satusehat.EncounterOutcome
	check func(satusehat.ConditionInput) satusehat.EncounterOutcome
}

func (m conditionPartner) ModeForFacility(string) string { return "sandbox" }
func (m conditionPartner) CanReconcileCondition(_ string, in satusehat.ConditionInput) bool {
	return in.ExternalEncounterID != "" && in.SNOMEDCode != ""
}
func (m conditionPartner) CreateCondition(_ context.Context, _ string, in satusehat.ConditionInput) satusehat.EncounterOutcome {
	return m.send(in)
}
func (m conditionPartner) ReconcileCondition(_ context.Context, _ string, in satusehat.ConditionInput) satusehat.EncounterOutcome {
	return m.check(in)
}

func testConditionPublication(t *testing.T, svc *Service, principal identityapi.Principal, ctxIn ContextInput, api func(method, path string, payload any) map[string]any) {
	t.Helper()
	ctx := t.Context()
	encID := ctxIn.EncounterID
	originalResolve := svc.ports.ResolveCatalog
	defer func() { svc.ports.ResolveCatalog = originalResolve }()
	svc.ports.ResolveCatalog = func(_ context.Context, _ *gorm.DB, facility, kind, code string, _ time.Time) (json.RawMessage, error) {
		if facility != principal.FacilityID || kind != "diagnosis" {
			return nil, errors.New("unexpected catalog")
		}
		entry := map[string]any{"id": emrID(), "kind": "diagnosis", "code": strings.ToUpper(code), "name": "Synthetic terminology fixture", "revision": 1, "version": 3, "code_system": "ICD-10", "code_version": "2010"}
		if code != "A02" {
			entry["snomed_code"] = "123456"
			entry["snomed_display"] = "Synthetic mapped term"
		}
		return json.Marshal(entry)
	}
	partner := &conditionPartner{}
	binding := frontdeskapi.SandboxConditionEncounter{PartnerID: emrID(), Registration: satusehat.EncounterInput{EncounterID: encID, PatientIHS: "P02478375538", RegisteredAt: svc.now(), Mapping: satusehat.EncounterMapping{OrganizationID: "10000004"}}}
	err := svc.db.Transaction(func(tx *gorm.DB) error {
		enc, err := svc.ports.Encounters.LookupEncounter(ctx, tx, principal.FacilityID, encID)
		if err != nil {
			return err
		}
		binding.Registration.StaffID, binding.Registration.UnitID = enc.DoctorStaffID, enc.UnitID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	pub := conditionPublication{svc, partner, func(_ context.Context, tx *gorm.DB, f, id string) (frontdeskapi.SandboxConditionEncounter, error) {
		if f != principal.FacilityID || id != encID || !emrTx(tx) {
			return frontdeskapi.SandboxConditionEncounter{}, errors.New("scope")
		}
		return binding, nil
	}}
	read := func() conditionView {
		t.Helper()
		v, err := pub.read(ctx, principal, encID, "test")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := read(); !slices.Contains(v.Blockers, "completion_missing") || len(v.Items) != 0 {
		t.Fatal("unclosed visit disclosed publishable diagnoses")
	}
	other := principal
	other.ID = emrID()
	if _, err := pub.read(ctx, other, encID, "test"); err == nil {
		t.Fatal("unassigned user read clinical diagnosis")
	}
	base := "encounters/" + encID
	in := DocumentInput{ContextInput: ctxIn, IdempotencyKey: emrID(), Kind: "assessment", Title: "Synthetic clinic note", OccurredAt: svc.now(), Content: Content{Assessment: "private clinician narrative", Diagnoses: []Diagnosis{{Code: "A00", Role: "primary"}, {Code: "A01", Role: "secondary"}, {Code: "A02", Role: "secondary"}}}}
	doc := api("POST", base+"/documents", in)["item"].(map[string]any)
	docID := doc["id"].(string)
	api("POST", "documents/"+docID+"/finalize", ActionInput{ContextInput: ctxIn, IdempotencyKey: emrID(), Version: 1})
	parentID := docID
	correction := in
	correction.IdempotencyKey = emrID()
	correction.Content.Diagnoses = []Diagnosis{{Code: "a00", Role: "primary"}, {Code: "A01", Role: "secondary"}, {Code: "A02", Role: "secondary"}}
	docID = api("POST", "documents/"+parentID+"/addenda", struct {
		DocumentInput
		Reason string `json:"reason"`
	}{correction, "Explicit signed correction selected for closure."})["item"].(map[string]any)["id"].(string)
	api("POST", "documents/"+docID+"/finalize", ActionInput{ContextInput: ctxIn, IdempotencyKey: emrID(), Version: 1})
	review := api("GET", base+"/completion", nil)
	api("POST", base+"/completion", completionInput{ContextInput: ctxIn, IdempotencyKey: emrID(), ReviewHash: review["review_hash"].(string), DocumentID: docID, ResponsibleConfirmed: true, FollowupInstructions: "Synthetic pending work followup."})
	start := read()
	if len(start.Blockers) != 0 || len(start.Items) != 3 {
		t.Fatalf("unexpected prerequisites: %v", start.Blockers)
	}
	testDepartureRecording(t, svc, principal, pub, binding, encID)
	first, second, unmapped := start.Items[0], start.Items[1], start.Items[2]
	if first.Code != "A00" || first.DiagnosisKey != conditionKey(docID, "A00") || start.DocumentID != docID || !first.CanSend || !second.CanSend || unmapped.CanSend || !slices.Contains(unmapped.Blockers, "terminology_unmapped") || strings.Contains(string(mustJSON(start)), in.Content.Assessment) {
		t.Fatal("wrong signed terminology or narrative leakage")
	}
	command := func(row conditionItem, action string) conditionCommand {
		return conditionCommand{action, row.DiagnosisKey, row.ReviewToken}
	}
	assertConflict := func(cmd conditionCommand) {
		t.Helper()
		_, err := pub.act(ctx, principal, encID, "test", cmd)
		var problem *problem
		if !errors.As(err, &problem) || problem.Status != 409 {
			t.Fatalf("expected conflict, got %v", err)
		}
	}
	act := func(row conditionItem, action string) conditionView {
		t.Helper()
		v, err := pub.act(ctx, principal, encID, "test", command(row, action))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	writes, checks := 0, 0
	idA := emrID()
	var sourceB satusehat.ConditionInput
	partner.send = func(in satusehat.ConditionInput) satusehat.EncounterOutcome {
		writes++
		if in.SourceID == first.DiagnosisKey && in.ICD10Code == first.Code {
			return satusehat.EncounterOutcome{Status: "accepted", ExternalID: idA, ExternalVersion: "1"}
		}
		if in.SourceID == second.DiagnosisKey && in.ICD10Code == second.Code {
			sourceB = in
			return satusehat.EncounterOutcome{Status: "unknown"}
		}
		t.Fatal("unexpected diagnosis sent")
		return satusehat.EncounterOutcome{}
	}
	assertConflict(command(unmapped, "send"))
	assertConflict(conditionCommand{"send", second.DiagnosisKey, first.ReviewToken})
	accepted := act(first, "send")
	if accepted.Items[0].PartnerID != idA || !accepted.Items[1].CanSend {
		t.Fatal("one diagnosis suppressed the other")
	}
	replay := act(first, "send")
	if replay.Items[0].Status != "accepted" || writes != 1 {
		t.Fatal("duplicate send")
	}
	uncertain := act(second, "send")
	if uncertain.Items[1].Status != "unknown" || uncertain.Items[1].CanSend || !uncertain.Items[1].CanReconcile {
		t.Fatal("uncertain result allowed duplicate")
	}
	assertConflict(command(second, "send"))
	correction.IdempotencyKey = emrID()
	api("POST", "documents/"+parentID+"/addenda", struct {
		DocumentInput
		Reason string `json:"reason"`
	}{correction, "Synthetic separate correction to the original."})
	if next := read(); !slices.Contains(next.Blockers, "addendum_review") || next.Items[1].CanSend || !next.Items[1].CanReconcile {
		t.Fatal("a sibling correction did not block new sends or prevented recovery")
	}
	api("POST", "documents/"+docID+"/addenda", struct {
		DocumentInput
		Reason string `json:"reason"`
	}{DocumentInput{ContextInput: ctxIn, IdempotencyKey: emrID(), Kind: "assessment", Title: "Synthetic change", OccurredAt: svc.now(), Content: Content{Assessment: "Synthetic revised findings"}}, "Synthetic review of the diagnosis."})
	binding.Blockers = []string{"registration_source_changed"}
	r := read()
	if !slices.Contains(r.Blockers, "addendum_review") || r.Items[1].CanSend || !r.Items[1].CanReconcile || r.Items[0].PartnerID != idA {
		t.Fatal("amended document or MPI changed original publication rights")
	}
	idB := emrID()
	partner.check = func(in satusehat.ConditionInput) satusehat.EncounterOutcome {
		if in != sourceB {
			t.Fatal("reconciliation changed evidence")
		}
		checks++
		switch checks {
		case 1:
			return satusehat.EncounterOutcome{Status: "not_found"}
		case 2:
			return satusehat.EncounterOutcome{Status: "accepted", ExternalID: idA}
		default:
			return satusehat.EncounterOutcome{Status: "accepted", ExternalID: idB, ExternalVersion: "2"}
		}
	}
	r = act(r.Items[1], "reconcile")
	if r.Items[1].ResultCode != "not_found" || r.Items[1].CanSend {
		t.Fatal("absent result re-enabled create")
	}
	r = act(r.Items[1], "reconcile")
	if r.Items[1].Status != "needs_review" || r.Items[1].PartnerID != "" {
		t.Fatal("same partner ID was assigned to two diagnoses")
	}
	r = act(r.Items[1], "reconcile")
	if r.Items[1].PartnerID != idB || r.Items[1].ResultCode != "found" || r.Items[0].ResultCode != "created" || r.Items[1].CanSend || writes != 2 || checks != 3 {
		t.Fatal("separate receipts or uncertain recovery lost")
	}
}
