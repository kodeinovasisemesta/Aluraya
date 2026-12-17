package finance

import (
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/supply"
	"aluraya/backend/internal/platform/worklist"
)

const equipmentEvidence = "Simulasi sintetis pemeriksaan alat"

// Seed only the warehouse. Both the opening and the release of the operational
// asset go through independent users, using the same handlers as the UI.
func newEquipmentFixture(t *testing.T, f stockHTTP, modality string) (stockJSON, stockJSON) {
	t.Helper()
	type obj = stockJSON
	id, call, approve := f.id, f.call, f.approve
	tech, inspector := f.user(f.fac, "ipsrs_technician", true), f.user(f.fac, "ipsrs_reviewer", true)
	poster := f.user(f.fac, "finance_poster", true)
	warehouse, location := id(), id()
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", f.fac, f.fac, tech.uid)
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'WH','Synthetic warehouse',?)", warehouse, f.fac, f.fac, tech.uid)
	f.exec("INSERT INTO supply.locations VALUES(?,?,?,'STORE','Test location','{}',true,1,?,now(),now())", location, f.fac, warehouse, tech.uid)
	today := time.Now().In(time.FixedZone("WIB", 7*3600))
	date := today.Format(time.DateOnly)
	approve("gl-owner", obj{"mode": "native", "reason": equipmentEvidence, "evidence_ref": "SYN-OWNER"})
	approve("accounts", obj{"code": "ACCUM", "name": "Akumulasi penyusutan", "category": "asset", "normal_balance": "credit"})
	period := approve("periods", obj{"code": "MED", "name": "Periode alat", "start_date": today.AddDate(0, 0, -1).Format(time.DateOnly), "end_date": date})["id"]
	asset := call(f.maker, "finance/fixed-assets", obj{
		"request_key": id(), "kind": "asset_opening", "accounting_date": date, "code": "FA01", "name": "Alat sintetis",
		"cost": "1000", "residual": "90", "life_months": 3, "asset_account": "OTHER", "opening_account": "OPEN",
		"expense_account": "USE", "accumulated_account": "ACCUM", "evidence_ref": equipmentEvidence,
	}, 200)["item"].(obj)
	input := func() obj {
		return obj{
			"idempotency_key": id(), "asset_id": asset["id"], "serial_number": "E-001", "modality": modality, "responsible": "Unit uji",
			"location_id": location, "maintenance_due": today.AddDate(0, 0, 14).Format(time.DateOnly),
			"calibration_due": today.AddDate(0, 0, 60).Format(time.DateOnly), "evidence_ref": equipmentEvidence,
		}
	}
	call(tech, "supply/equipment", input(), 409)
	asset = call(f.reviewer, "finance/fixed-assets/"+asset["id"].(string)+"/approve", obj{"version": 1, "request_key": id(), "review_ref": equipmentEvidence}, 200)["item"].(obj)
	j := approve("journals", obj{"source_kind": "settlement", "source_id": asset["settlement_id"], "period_id": period,
		"accounting_date": date, "reason": equipmentEvidence, "evidence_ref": "SYN-FIXED", "idempotency_key": id()})
	call(poster, "finance/journals/"+j["id"].(string)+"/post", obj{"version": j["version"], "request_key": id()}, 200)
	assets := call(tech, "supply/equipment-assets?asset_id="+asset["id"].(string), nil, 200)["items"].([]any)
	if len(assets) != 1 || assets[0].(obj)["cost"] != nil {
		t.Fatalf("invalid equipment candidates %v", assets)
	}
	registration := input()
	row := call(tech, "supply/equipment", registration, 201)["item"].(obj)
	if row["status"] != "review" || row["available"] != false || row["version"] != float64(1) {
		t.Fatalf("registration released before review: %v", row)
	}
	call(tech, "supply/equipment", registration, 200)
	call(tech, "supply/equipment", input(), 409)
	row = call(inspector, "supply/equipment/"+row["id"].(string)+"/review", obj{"idempotency_key": id(), "version": row["version"], "reason": equipmentEvidence, "evidence_ref": equipmentEvidence, "approved": true}, 201)["item"].(obj)
	if row["status"] != "available" || row["available"] != true || row["version"] != float64(2) {
		t.Fatalf("expected available equipment: %v", row)
	}
	return row, asset
}

// Keep the original receipt, serial and journal as a single source of truth.
// Even an administrator who registers an asset cannot approve their own work.
func checkPurchasedEquipment(t *testing.T, f stockHTTP, assetID, location string, today time.Time) {
	t.Helper()
	candidates := f.call(f.admin, "supply/equipment-assets?asset_id="+assetID, nil, 200)["items"].([]any)
	if len(candidates) != 1 {
		t.Fatalf("expected one equipment candidate, got %v", candidates)
	}
	card := candidates[0].(stockJSON)
	if card["po_number"] != "PO-001" || card["serial_number"] != "S-PO-01" || card["receipt_number"] == "" || card["amount"] != nil {
		t.Fatalf("invalid PO candidate: %v", card)
	}
	request := stockJSON{"idempotency_key": f.id(), "asset_id": assetID, "serial_number": "S-PO-WRONG", "responsible": "Unit uji",
		"location_id": location, "maintenance_due": today.AddDate(0, 0, 30).Format(time.DateOnly), "calibration_due": today.AddDate(0, 0, 90).Format(time.DateOnly), "evidence_ref": equipmentEvidence}
	f.call(f.admin, "supply/equipment", request, 409)
	request["idempotency_key"], request["serial_number"] = f.id(), card["serial_number"]
	row := f.call(f.admin, "supply/equipment", request, 201)["item"].(stockJSON)
	if row["can_review"] != false || row["serial_number"] != card["serial_number"] {
		t.Fatalf("PO release control: %v", row)
	}
	path := "supply/equipment/" + row["id"].(string) + "/review"
	review := stockJSON{"idempotency_key": f.id(), "version": row["version"], "approved": true, "reason": equipmentEvidence, "evidence_ref": equipmentEvidence}
	f.call(f.admin, path, review, 403)
	released := f.call(f.user(f.fac, "ipsrs_reviewer", true), path, review, 201)["item"].(stockJSON)
	if released["available"] != true {
		t.Fatalf("PO equipment unavailable: %v", released)
	}
}

func TestEquipmentLifecycle(t *testing.T) {
	f := newStockHTTP(t)
	row, asset := newEquipmentFixture(t, f, "CT")

	type obj = stockJSON
	tech, reviewer := f.user(f.fac, "ipsrs_technician", true), f.user(f.fac, "ipsrs_reviewer", true)
	foreign := f.user(f.id(), "ipsrs_technician", true)
	eid, aid := row["id"].(string), asset["id"].(string)
	path := "supply/equipment/" + eid + "/"
	f.call(f.viewer, "supply/equipment", nil, 403)
	f.call(foreign, path+"history", nil, 404)
	if len(f.call(foreign, "supply/equipment?id="+eid, nil, 200)["items"].([]any)) != 0 || len(f.call(tech, "supply/equipment-assets?asset_id="+aid, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("cross-facility read or duplicate registration candidate")
	}
	checkFinance := func(status string) obj {
		t.Helper()
		card := f.call(f.viewer, "finance/fixed-assets?asset_id="+aid, nil, 200)["items"].([]any)[0].(obj)
		if card["equipment_id"] != eid || card["equipment_status"] != status || card["equipment_available"] != (status == "available") || card["serial_number"] != "E-001" || card["equipment_location"] != "STORE" || card["next_due"] == nil || card["book_value"] == nil {
			t.Fatalf("invalid asset link %v", card)
		}
		return card
	}
	before := checkFinance("available")
	execute := func(who stockActor, action string, args obj, want int) {
		t.Helper()
		args["idempotency_key"] = f.id()
		args["version"] = row["version"]
		args["evidence_ref"] = equipmentEvidence
		args["reason"] = equipmentEvidence
		res := f.call(who, path+action, args, want)
		if want == 201 {
			row = res["item"].(obj)
		}
	}
	assertState := func(status string, available bool) {
		t.Helper()
		if row["status"] != status || row["available"] != available {
			t.Fatalf("expected %s available=%v, got %v", status, available, row)
		}
	}
	issue := func(equipment any, modality string, start, end time.Time, want string) {
		t.Helper()
		var got string
		f.must(f.db.Raw("SELECT diagnostics.equipment_issue(?,?,?,?,?,NULL)", f.fac, equipment, modality, start, end).Scan(&got).Error)
		if got != want {
			t.Fatalf("expected diagnostic issue %q, got %q", want, got)
		}
	}
	wib := time.FixedZone("WIB", 7*3600)
	now := time.Now().In(wib).Truncate(time.Minute)
	due, err := time.ParseInLocation(time.DateOnly, row["maintenance_due"].(string), wib)
	f.must(err)
	issue(eid, "CT", due.Add(-time.Hour), due, "")
	issue(eid, "CT", due.Add(-time.Hour), due.Add(time.Second), "unavailable")
	issue(nil, "CT", now, now.Add(time.Hour), "required")
	issue(eid, "MR", now, now.Add(time.Hour), "unavailable")
	execute(foreign, "damage", obj{"ticket_number": "T1"}, 404)
	execute(reviewer, "damage", obj{"ticket_number": "T1"}, 403)
	execute(tech, "reassign", obj{"location_id": row["location_id"], "responsible": "Tim kedua"}, 201)
	stale := obj{"version": 2, "idempotency_key": f.id(), "ticket_number": "T1", "reason": equipmentEvidence, "evidence_ref": equipmentEvidence}
	f.call(tech, path+"damage", stale, 409)
	plan := func(kind string, start time.Time) obj {
		return obj{"work_kind": kind, "work_number": f.id(), "technician": "Petugas uji", "starts_at": start, "ends_at": start.Add(time.Hour)}
	}
	execute(tech, "plan", plan("repair", now), 409)
	later := now.Add(2 * time.Hour)
	planner := f.user(f.fac, "admin", true)
	initial := plan("maintenance", later)
	execute(planner, "plan", initial, 201)
	assertState("planned", true)
	issue(eid, "CT", now, later, "")
	issue(eid, "CT", later, later.Add(time.Hour), "unavailable")
	execute(tech, "start", obj{}, 409)
	execute(tech, "reschedule", obj{"technician": "Petugas pengganti", "starts_at": now, "ends_at": later}, 201)
	assertState("planned", false)
	execute(tech, "start", obj{}, 201)
	assertState("working", false)
	execute(tech, "complete", obj{"passed": true}, 422)
	next := now.AddDate(0, 0, 90).Format(time.DateOnly)
	execute(f.admin, "complete", obj{"passed": true, "next_due": next}, 201)
	assertState("review", false)
	if row["maintenance_due"] == next || row["can_review"] != false || row["started_at"] == nil || row["completed_at"] == nil {
		t.Fatalf("invalid test result %v", row)
	}
	// Moving work to another technician must not make the original
	// planner an independent reviewer in either the task queue or the API.
	for who, expected := range map[stockActor]bool{planner: false, f.admin: false, reviewer: true} {
		rows := f.call(who, "supply/equipment?id="+eid+"&status=review", nil, 200)["items"].([]any)
		if len(rows) != 1 || rows[0].(obj)["can_review"] != expected {
			t.Fatalf("incorrect review decision %v", rows)
		}
		var list worklist.List
		principal := identityapi.Principal{ID: who.uid, FacilityID: f.fac, Role: "admin"}
		if who == reviewer {
			principal.Role = "ipsrs_reviewer"
		}
		f.must(supply.EquipmentTasks(f.db, principal, &list))
		if (len(list) == 1 && list[0].Key == "equipment_review" && list[0].TargetID == eid) != expected {
			t.Fatalf("unexpected review task %v", list)
		}
	}
	execute(planner, "review", obj{"approved": true}, 403)
	execute(f.admin, "review", obj{"approved": true}, 403)
	execute(tech, "review", obj{"approved": true}, 403)
	execute(reviewer, "review", obj{"approved": true}, 201)
	assertState("available", true)
	if row["maintenance_due"] != next || row["calibration_due"] == next {
		t.Fatal("wrong deadline renewed")
	}

	execute(tech, "plan", initial, 409) // Work order numbers are unique even after closure.
	execute(tech, "plan", plan("calibration", now), 201)
	execute(tech, "start", obj{}, 201)
	execute(tech, "damage", obj{"ticket_number": "T1"}, 201)
	execute(tech, "damage", obj{"ticket_number": "t1"}, 409)
	assertState("damaged", false)
	issue(eid, "CT", now, later, "unavailable")
	after := checkFinance("damaged")
	if before["book_value"] != after["book_value"] || before["next_due"] != after["next_due"] {
		t.Fatal("equipment event changed depreciation")
	}
	execute(tech, "complete", obj{"passed": true, "next_due": next}, 409)
	execute(tech, "plan", plan("maintenance", now), 409)
	for i := 0; i < 3; i++ {
		execute(tech, "plan", plan("repair", now), 201)
		execute(tech, "start", obj{}, 201)
		execute(tech, "complete", obj{"passed": true, "next_due": next}, 422)
		execute(tech, "complete", obj{"passed": i > 0}, 201)
		if i == 0 {
			assertState("damaged", false)
			execute(reviewer, "review", obj{"approved": true}, 409)
			continue
		}
		assertState("review", false)
		execute(reviewer, "review", obj{"approved": i == 2}, 201)
		if i == 1 {
			assertState("damaged", false)
		}
	}
	assertState("available", true)
	issue(eid, "CT", now, later, "")
	if row["ticket_number"] != "" || row["calibration_due"] == next {
		t.Fatal("repair extended calibration or left ticket open")
	}
	calibrationDue := now.AddDate(0, 0, 120).Format(time.DateOnly)
	execute(tech, "plan", plan("calibration", now), 201)
	execute(tech, "start", obj{}, 201)
	execute(tech, "complete", obj{"passed": true, "next_due": calibrationDue}, 201)
	approval := obj{"approved": true}
	execute(reviewer, "review", approval, 201)
	assertState("available", true)
	if row["calibration_due"] != calibrationDue || row["maintenance_due"] != next {
		t.Fatal("calibration changed the wrong deadline")
	}
	replay := f.call(reviewer, path+"review", approval, 200)["item"].(obj)
	if replay["version"] != row["version"] {
		t.Fatal("review replay changed version")
	}
	approval["approved"] = false
	f.call(reviewer, path+"review", approval, 409)
	records := f.call(tech, path+"history?limit=100", nil, 200)["items"].([]any)
	if float64(len(records)) != row["version"] || records[0].(obj)["approved"] != true || records[len(records)-1].(obj)["action"] != "register" {
		t.Fatal("incomplete equipment history")
	}

}
