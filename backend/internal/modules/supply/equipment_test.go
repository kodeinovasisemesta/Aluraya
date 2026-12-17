package supply

import (
	"testing"
	"time"
)

func TestEquipmentRegistration(t *testing.T) {
	// Already January 1 WIB although the UTC date is still December 31.
	now := time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC)
	valid := equipmentCommand{AssetID: id(), SerialNumber: " Ab-c ", LocationID: id(), Responsible: " Petugas A ",
		Modality: " ct ", MaintenanceDue: "2027-01-02", CalibrationDue: "2027-12-10", EvidenceRef: " Bukti pemeriksaan "}
	input := valid
	if err := input.validate("register", now); err != nil || input.SerialNumber != "Ab-c" || input.Modality != "CT" || input.Responsible != "Petugas A" || input.Reason == "" {
		t.Fatalf("registration normalization: %+v %v", input, err)
	}
	for name, mutate := range map[string]func(*equipmentCommand){
		"today WIB":          func(v *equipmentCommand) { v.MaintenanceDue = "2027-01-01" },
		"invalid date":       func(v *equipmentCommand) { v.CalibrationDue = "2027-02-29" },
		"missing card":       func(v *equipmentCommand) { v.AssetID = "" },
		"foreign command":    func(v *equipmentCommand) { v.TicketNumber = "DAMAGE" },
		"missing location":   func(v *equipmentCommand) { v.LocationID = "" },
		"blank serial":       func(v *equipmentCommand) { v.SerialNumber = " " },
		"invalid modality":   func(v *equipmentCommand) { v.Modality = "CT scan" },
		"no evidence":        func(v *equipmentCommand) { v.EvidenceRef = "" },
		"submitted approval": func(v *equipmentCommand) { v.Approved = new(bool) },
	} {
		t.Run(name, func(t *testing.T) {
			input := valid
			mutate(&input)
			if input.validate("register", now) == nil {
				t.Fatal("accepted invalid registration")
			}
		})
	}
}

func TestEquipmentCommands(t *testing.T) {
	now := time.Date(2026, 12, 31, 19, 0, 0, 0, time.UTC)
	midnight := now.Add(-2 * time.Hour)
	yesterday := midnight.Add(-time.Nanosecond)
	end := now.Add(time.Hour)
	pass, fail := true, false
	for _, test := range []struct {
		name, action string
		fields       equipmentCommand
		ok           bool
	}{
		{"same day WIB", "plan", equipmentCommand{WorkNumber: "no-1", WorkKind: "repair", Technician: "Petugas", StartsAt: &midnight, EndsAt: &end}, true},
		{"yesterday WIB", "reschedule", equipmentCommand{Technician: "Petugas", StartsAt: &yesterday, EndsAt: &end}, false},
		{"already ended", "reschedule", equipmentCommand{Technician: "Petugas", StartsAt: &midnight, EndsAt: &now}, false},
		{"zero duration", "reschedule", equipmentCommand{Technician: "Petugas", StartsAt: &end, EndsAt: &end}, false},
		{"immutable order", "reschedule", equipmentCommand{Technician: "Petugas", StartsAt: &now, EndsAt: &end, WorkNumber: "NEW"}, false},
		{"missing test", "complete", equipmentCommand{}, false},
		{"renewal after failed test", "complete", equipmentCommand{Passed: &fail, NextDue: "2027-01-02"}, false},
		{"overdue renewal", "complete", equipmentCommand{Passed: &pass, NextDue: "2027-01-01"}, false},
		{"future renewal", "complete", equipmentCommand{Passed: &pass, NextDue: "2027-01-02"}, true},
		{"missing decision", "review", equipmentCommand{}, false},
		{"reject", "review", equipmentCommand{Approved: &fail}, true},
		{"override test", "review", equipmentCommand{Approved: &pass, Passed: &pass}, false},
		{"override deadline", "review", equipmentCommand{Approved: &pass, CalibrationDue: "2029-12-31"}, false},
		{"missing ticket", "damage", equipmentCommand{}, false},
		{"change serial", "reassign", equipmentCommand{SerialNumber: "S-02", LocationID: id(), Responsible: "Petugas"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := test.fields
			input.Version = 1
			input.Reason = "Pemeriksaan rutin"
			input.EvidenceRef = "Surat pemeriksaan"
			if err := input.validate(test.action, now); (err == nil) != test.ok {
				t.Fatalf("expected valid=%v, error=%v", test.ok, err)
			}
		})
	}
}
