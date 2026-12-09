package api

import (
	"time"

	"aluraya/backend/internal/platform/satusehat"
)

// SandboxConditionEncounter is the receipt and original registration scope for
// a diagnosis from an authorized outpatient RME context.
type SandboxConditionEncounter struct {
	Registration satusehat.EncounterInput
	PartnerID    string
	Blockers     []string
}

// SandboxFinishedEncounter supplies the acknowledged physician-start evidence.
type SandboxFinishedEncounter struct {
	Progress        satusehat.EncounterProgressInput
	ProgressVersion string
	PartnerID       string
	DoctorStartedAt time.Time
	Blockers        []string
}
