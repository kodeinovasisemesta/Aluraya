package app

import (
	"os"
	"strings"

	"aluraya/backend/internal/platform/satusehat"
)

// ConnectorConfiguration is a local preflight, never pilot evidence. The
// constructors validate syntax; do not issue requests or return raw inputs.
type ConnectorConfiguration struct {
	SATUSEHAT string `json:"satusehat"`
	Gateway   string `json:"payment_gateway"`
}

func InspectConnectorConfiguration(environment string) ConnectorConfiguration {
	var result ConnectorConfiguration
	client, err := satusehat.NewFromEnv(environment)
	if err != nil {
		result.SATUSEHAT = "invalid_configuration"
	} else {
		facility := strings.TrimSpace(os.Getenv("SATUSEHAT_SANDBOX_FACILITY_ID"))
		encounter := client.EncounterConfigured(facility)
		result.SATUSEHAT = pilotConnectorFact("satusehat", encounter).Status
		if client.ModeForFacility(facility) == "sandbox" && !encounter {
			result.SATUSEHAT = "sandbox_patient_only"
		}
	}
	gateway, err := billingGatewayFromEnv(environment)
	if err != nil {
		result.Gateway = "invalid_configuration"
	} else {
		result.Gateway = pilotConnectorFact("payment_gateway", gateway != nil).Status
	}
	return result
}
